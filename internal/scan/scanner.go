// Package scan liest die Videoordner ein und gleicht sie mit der Datenbank ab.
// Dateien unter dem Medienordner werden ausschließlich gelesen.
package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/media"
)

var videoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".mkv": true, ".mpg": true, ".mpeg": true, ".avi": true,
	".mov": true, ".wmv": true, ".webm": true, ".ts": true, ".m2ts": true, ".vob": true,
}

// Scanner gleicht MediaRoot mit der Datenbank ab.
type Scanner struct {
	DB                 *db.DB
	MediaRoot, FFprobe string
	Log                *slog.Logger
	// OnDone wird von Loop nach jedem Scanlauf aufgerufen (auch bei Fehler), z. B. um die
	// Vorschau-Warteschlange zu wecken. Optional.
	OnDone func()

	mu       sync.Mutex
	running  bool
	lastTime time.Time
	last     Result
}

// Result fasst einen Lauf zusammen.
type Result struct {
	Added, Updated, Moved, Missing, Errors int
	SkippedRoots                           []string
}

// ErrRunning meldet, dass bereits ein Lauf aktiv ist.
var ErrRunning = errors.New("Scan läuft bereits")

func (s *Scanner) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Scanner) LastRun() (time.Time, Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastTime, s.last
}

func (s *Scanner) logger() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

type newFile struct {
	root, rel, abs string
	size           int64
	mtime          time.Time
	fp, fpErr      string // Fingerabdruck bzw. Fehlertext
}

// Run scannt alle Wurzelordner. Zwei Läufe gleichzeitig sind nicht möglich.
func (s *Scanner) Run(ctx context.Context) (Result, error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return Result{}, ErrRunning
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	res, err := s.run(ctx)
	if err == nil {
		s.mu.Lock()
		s.lastTime, s.last = time.Now(), res
		s.mu.Unlock()
	}
	return res, err
}

func (s *Scanner) run(ctx context.Context) (Result, error) {
	var res Result
	log := s.logger()
	entries, err := os.ReadDir(s.MediaRoot)
	if err != nil {
		return res, fmt.Errorf("Medienordner lesen: %w", err)
	}
	var roots []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") { // Symlinks zeigen IsDir()==false
			roots = append(roots, e.Name())
		}
	}

	seen := map[string]map[int64]bool{}
	found := map[string]int{}
	// unreadable: Pfade (relativ zum Wurzelordner, "" = ganzer Ordner), die nicht gelesen
	// werden konnten; Videos darunter werden nicht als fehlend markiert.
	unreadable := map[string][]string{}
	var fresh []newFile

	// Phase 1: bekannte Dateien abgleichen, neue sammeln.
	for _, root := range roots {
		seen[root] = map[int64]bool{}
		base := filepath.Join(s.MediaRoot, root)
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, werr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if werr != nil {
				log.Warn("Eintrag nicht lesbar", "pfad", p, "fehler", werr)
				res.Errors++
				rel, _ := filepath.Rel(base, p)
				if rel = filepath.ToSlash(rel); rel == "." {
					rel = ""
				}
				unreadable[root] = append(unreadable[root], rel)
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if p == base {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !videoExts[strings.ToLower(filepath.Ext(name))] {
				return nil
			}
			st, err := os.Stat(p) // folgt Dateilinks; Verzeichnislinks werden verworfen
			if err != nil || !st.Mode().IsRegular() {
				return nil
			}
			rel, _ := filepath.Rel(base, p)
			rel = filepath.ToSlash(rel)
			found[root]++
			v, ok, err := s.DB.VideoByPath(root, rel)
			if err != nil {
				return fmt.Errorf("Datenbank: %w", err)
			}
			if !ok {
				fresh = append(fresh, newFile{root: root, rel: rel, abs: p, size: st.Size(), mtime: st.ModTime()})
				return nil
			}
			seen[root][v.ID] = true
			changed := v.Size != st.Size() || !v.MTime.Equal(st.ModTime())
			if changed {
				fp, info, perr := s.inspect(ctx, p)
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if perr != "" {
					res.Errors++
				}
				if err := s.DB.UpdateFile(v.ID, st.Size(), st.ModTime(), fp, info, perr); err != nil {
					return fmt.Errorf("Datenbank: %w", err)
				}
				res.Updated++
			}
			if v.Missing { // am alten Pfad wieder aufgetaucht
				if err := s.DB.MoveVideo(v.ID, root, rel); err != nil {
					return fmt.Errorf("Datenbank: %w", err)
				}
				if !changed {
					res.Updated++
				}
			}
			return nil
		})
		if err != nil {
			return res, err
		}
	}

	// Wurzelordner, die nur noch in der Datenbank stehen (umbenannt oder nicht eingehängt):
	// ihre Videos werden nie als fehlend markiert, dürfen aber per Fingerabdruck umziehen.
	onDisk := map[string]bool{}
	for _, root := range roots {
		onDisk[root] = true
	}
	dbRoots, err := s.DB.Roots()
	if err != nil {
		return res, fmt.Errorf("Datenbank: %w", err)
	}
	var vanished []string
	for _, root := range dbRoots {
		if !onDisk[root] {
			vanished = append(vanished, root)
		}
	}

	// Vor dem Markieren: welche passenden Videos waren schon in einem früheren Lauf fehlend?
	// Sie zählen in diesem Lauf nicht zu den neu fehlenden.
	alreadyMissing := map[int64]bool{}
	for i := range fresh {
		f := &fresh[i]
		f.fp, f.fpErr = s.fingerprint(f.abs)
		if f.fpErr != "" {
			res.Errors++
			continue
		}
		if old, ok, err := s.DB.MissingByFingerprint(f.fp); err != nil {
			return res, fmt.Errorf("Datenbank: %w", err)
		} else if ok {
			alreadyMissing[old.ID] = true
		}
	}

	// Phase 2: Verschwundenes als fehlend markieren (außer bei leerem Wurzelordner).
	marked := 0
	for _, root := range roots {
		if found[root] == 0 {
			n, err := s.DB.CountByRoot(root)
			if err != nil {
				return res, fmt.Errorf("Datenbank: %w", err)
			}
			if n > 0 {
				log.Warn(fmt.Sprintf("Wurzelordner %q ist leer – nicht eingehängt? Videos bleiben erhalten", root), "wurzel", root, "videos", n)
				res.SkippedRoots = append(res.SkippedRoots, root)
				continue
			}
		}
		for _, prefix := range unreadable[root] {
			ids, err := s.DB.IDsUnder(root, prefix)
			if err != nil {
				return res, fmt.Errorf("Datenbank: %w", err)
			}
			for _, id := range ids {
				seen[root][id] = true
			}
		}
		n, err := s.DB.MarkMissingExcept(root, seen[root])
		if err != nil {
			return res, fmt.Errorf("Datenbank: %w", err)
		}
		marked += n
	}

	// Phase 3: neue Pfade; erst jetzt sind verschobene Videos als fehlend bekannt.
	for _, f := range fresh {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if f.fpErr == "" {
			if old, ok, err := s.DB.MissingByFingerprint(f.fp); err != nil {
				return res, fmt.Errorf("Datenbank: %w", err)
			} else if ok {
				if err := s.move(old, f); err != nil {
					return res, err
				}
				res.Moved++
				if !alreadyMissing[old.ID] {
					marked-- // in diesem Lauf als fehlend markiert und gleich wieder gefunden
				}
				continue
			}
			if old, ok, err := s.DB.PresentByFingerprintIn(f.fp, vanished); err != nil {
				return res, fmt.Errorf("Datenbank: %w", err)
			} else if ok {
				if err := s.move(old, f); err != nil {
					return res, err
				}
				res.Moved++
				continue
			}
		}
		v := &db.Video{Root: f.root, RelPath: f.rel, Size: f.size, MTime: f.mtime, Fingerprint: f.fp}
		if f.fpErr != "" {
			v.ProbeError = f.fpErr
		} else {
			info, perr := s.probe(ctx, f.abs)
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			if perr != "" {
				v.ProbeError = perr
				res.Errors++
			} else {
				v.Info = info
			}
		}
		if err := s.DB.InsertVideo(v); err != nil {
			return res, fmt.Errorf("Datenbank: %w", err)
		}
		res.Added++
	}
	for _, root := range vanished {
		n, err := s.DB.CountByRoot(root)
		if err != nil {
			return res, fmt.Errorf("Datenbank: %w", err)
		}
		if n > 0 {
			log.Warn(fmt.Sprintf("Wurzelordner %q fehlt – umbenannt oder nicht eingehängt? Videos bleiben erhalten", root), "wurzel", root, "videos", n)
			res.SkippedRoots = append(res.SkippedRoots, root)
		}
	}
	sort.Strings(res.SkippedRoots)
	res.Missing = marked
	log.Info("Scan abgeschlossen", "neu", res.Added, "geändert", res.Updated, "verschoben", res.Moved,
		"fehlend", res.Missing, "fehler", res.Errors, "übersprungen", res.SkippedRoots)
	return res, nil
}

// move setzt ein bekanntes Video auf den Pfad der neu gefundenen Datei.
func (s *Scanner) move(old db.Video, f newFile) error {
	if err := s.DB.MoveVideo(old.ID, f.root, f.rel); err != nil {
		return fmt.Errorf("Datenbank: %w", err)
	}
	s.logger().Info("Video verschoben", "von", old.Root+"/"+old.RelPath, "nach", f.root+"/"+f.rel)
	return nil
}

// fingerprint bildet den Fingerabdruck; bei Fehler ist er leer und der Text gesetzt.
func (s *Scanner) fingerprint(p string) (string, string) {
	fp, err := media.Fingerprint(p)
	if err != nil {
		s.logger().Warn("Fingerabdruck fehlgeschlagen", "pfad", p, "fehler", err)
		return "", err.Error()
	}
	return fp, ""
}

// probe liest die Medieninfos; Fehler kommen als Text zurück.
func (s *Scanner) probe(ctx context.Context, p string) (media.Info, string) {
	info, err := media.Probe(ctx, s.FFprobe, p)
	if err != nil {
		s.logger().Warn("Probe fehlgeschlagen", "pfad", p, "fehler", err)
		return media.Info{}, err.Error()
	}
	return info, ""
}

// inspect bildet Fingerabdruck und Probe für eine geänderte Datei.
func (s *Scanner) inspect(ctx context.Context, p string) (string, media.Info, string) {
	fp, ferr := s.fingerprint(p)
	if ferr != "" {
		return "", media.Info{}, ferr
	}
	info, perr := s.probe(ctx, p)
	return fp, info, perr
}

// Loop scannt beim Start, dann alle interval oder auf trigger, bis ctx endet.
// Die Läufe erfolgen nacheinander, nie gleichzeitig.
func Loop(ctx context.Context, s *Scanner, interval time.Duration, trigger <-chan struct{}) {
	var tick <-chan time.Time
	if interval > 0 {
		t := time.NewTicker(interval)
		defer t.Stop()
		tick = t.C
	}
	for {
		if _, err := s.Run(ctx); err != nil && ctx.Err() == nil {
			s.logger().Error("Scan fehlgeschlagen", "fehler", err)
		}
		if s.OnDone != nil {
			s.OnDone()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		case <-trigger:
		}
	}
}
