package preview

import (
	"context"
	"errors"
	"github.com/locutus010/videohub/internal/db"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

const (
	busyPoll = 2 * time.Second
	idleWait = 10 * time.Second
)

// Queue arbeitet im Hintergrund alle Videos mit ausstehender Vorschau ab.
type Queue struct {
	DB        *db.DB
	Gen       Maker
	MediaRoot string
	CacheDir  string
	Workers   int
	// Busy liefert wahr, solange eine CPU-Umwandlung zum Abspielen läuft; dann
	// nimmt kein Worker einen neuen Auftrag an. nil = nie beschäftigt.
	Busy func() bool
	Log  *slog.Logger

	mu       sync.Mutex
	inflight map[int64]bool

	wakeMu sync.Mutex
	wake   chan struct{} // wird bei Wake geschlossen und ersetzt (Rundruf an alle Worker)
}

// Dir ist der Ordner der Vorschaudateien eines Videos.
func Dir(cacheDir string, id int64) string {
	return filepath.Join(cacheDir, "previews", strconv.FormatInt(id, 10))
}

func (q *Queue) wakeCh() chan struct{} {
	q.wakeMu.Lock()
	defer q.wakeMu.Unlock()
	if q.wake == nil {
		q.wake = make(chan struct{})
	}
	return q.wake
}

// Wake weckt alle wartenden Worker (nach einem Scan aufrufen).
func (q *Queue) Wake() {
	q.wakeMu.Lock()
	defer q.wakeMu.Unlock()
	if q.wake != nil {
		close(q.wake)
	}
	q.wake = make(chan struct{})
}

func (q *Queue) logger() *slog.Logger {
	if q.Log != nil {
		return q.Log
	}
	return slog.Default()
}

// Run startet die Worker und kehrt erst zurück, wenn ctx endet und alle fertig sind.
func (q *Queue) Run(ctx context.Context) {
	n := max(q.Workers, 1)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); q.worker(ctx) }()
	}
	wg.Wait()
}

// wait schläft d lang; true, wenn ctx endete. Ein Wake kürzt die Wartezeit ab.
func (q *Queue) wait(ctx context.Context, d time.Duration, wake <-chan struct{}) (stop bool) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return true
	case <-t.C:
	case <-wake:
	}
	return false
}

// claim holt das nächste ausstehende Video und merkt es als in Arbeit vor.
func (q *Queue) claim() (db.Video, bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	vs, err := q.DB.NextPendingPreviews(1, q.inflight)
	if err != nil || len(vs) == 0 {
		return db.Video{}, false, err
	}
	if q.inflight == nil {
		q.inflight = map[int64]bool{}
	}
	q.inflight[vs[0].ID] = true
	return vs[0], true, nil
}

func (q *Queue) release(id int64) {
	q.mu.Lock()
	delete(q.inflight, id)
	q.mu.Unlock()
}

func (q *Queue) worker(ctx context.Context) {
	for ctx.Err() == nil {
		if q.Busy != nil && q.Busy() {
			if q.wait(ctx, busyPoll, nil) {
				return
			}
			continue
		}
		wake := q.wakeCh() // vor der Abfrage holen: ein Wake währenddessen geht nicht verloren
		v, ok, err := q.claim()
		if err != nil {
			q.logger().Error("Vorschau-Warteschlange: Datenbankfehler", "fehler", err)
		}
		if err != nil || !ok {
			if q.wait(ctx, idleWait, wake) {
				return
			}
			continue
		}
		healthy := q.process(ctx, v)
		q.release(v.ID)
		if !healthy && q.wait(ctx, idleWait, nil) {
			return
		}
	}
}

// process erzeugt die Vorschau; false heißt: Datenbank-Schreibfehler, der Worker soll pausieren.
func (q *Queue) process(ctx context.Context, v db.Video) bool {
	src := filepath.Join(q.MediaRoot, v.Root, filepath.FromSlash(v.RelPath))
	err := q.Gen.Generate(ctx, src, v.Info, Dir(q.CacheDir, v.ID))
	state, msg := "done", ""
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return true // Beenden des Programms: Auftrag bleibt ausstehend
	default:
		q.logger().Warn("Vorschau fehlgeschlagen", "id", v.ID, "datei", v.RelPath, "fehler", err)
		state, msg = "failed", err.Error()
	}
	ok, e := q.DB.FinishPreview(v, state, msg)
	if e != nil {
		q.logger().Error("Vorschau-Zustand speichern fehlgeschlagen", "id", v.ID, "fehler", e)
		return false
	}
	if !ok {
		q.logger().Info("Vorschau überholt, Datei wurde inzwischen geändert, verschoben oder gelöscht", "id", v.ID)
		if _, e := q.DB.GetVideo(v.ID); errors.Is(e, db.ErrNotFound) {
			_ = os.RemoveAll(Dir(q.CacheDir, v.ID)) // endgültig gelöscht: keine Reste
		}
	}
	return true
}
