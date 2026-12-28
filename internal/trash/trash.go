// Package trash verschiebt Videos in den Papierkorb-Ordner neben ihnen, stellt sie wieder her
// und löscht sie endgültig. Es ist die einzige Stelle, die unter dem Medienordner schreibt.
package trash

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/preview"
)

// Files ist die gemeinsame Sperre mit dem Scanner (scan.FileGuard).
type Files interface {
	sync.Locker
	Moved(id int64)
}

// Bin führt die Papierkorb-Vorgänge aus.
type Bin struct {
	DB                  *db.DB
	MediaRoot, CacheDir string
	Files               Files
	Log                 *slog.Logger
}

// Error ist eine Ablehnung mit einer Meldung für die Oberfläche.
type Error struct {
	Msg string
	Err error // Ursache, darf nil sein
}

func (e *Error) Error() string { return e.Msg }
func (e *Error) Unwrap() error { return e.Err }

func (b *Bin) logger() *slog.Logger {
	if b.Log != nil {
		return b.Log
	}
	return slog.Default()
}

// Trash verschiebt das Video in den Ordner .Trash neben ihm. Liegt es schon dort, passiert nichts.
func (b *Bin) Trash(id int64) error {
	return b.with(id, func(root *os.Root, v db.Video) error {
		if v.Trashed {
			return nil
		}
		dir := path.Join(v.Dir, db.TrashDir)
		created, err := ensureDir(root, v.Dir, dir)
		if err != nil {
			return err
		}
		err = b.move(root, v, dir, v.Name, func(rel string) error { return b.DB.TrashVideo(v.ID, rel, v.Name) })
		if err != nil && created {
			_ = root.Remove(dir) // gelingt nur, wenn leer
		}
		return err
	})
}

// Restore legt das Video zurück in den Ordner über .Trash, möglichst unter dem alten Namen.
func (b *Bin) Restore(id int64) error {
	return b.with(id, func(root *os.Root, v db.Video) error {
		if !v.Trashed {
			return nil
		}
		name := v.OrigName
		if name == "" {
			name = v.Name
		}
		return b.move(root, v, v.Dir, name, func(rel string) error { return b.DB.MoveVideo(v.ID, v.Root, rel) })
	})
}

// Delete löscht ein Video aus dem Papierkorb endgültig: Datei, Nutzerdaten und Vorschau.
func (b *Bin) Delete(id int64) error {
	return b.with(id, func(root *os.Root, v db.Video) error {
		if !v.Trashed {
			return &Error{Msg: "Das Video liegt nicht im Papierkorb"}
		}
		if err := root.Remove(v.RelPath); err != nil {
			return explain(err)
		}
		b.logger().Info("Video endgültig gelöscht", "id", v.ID, "pfad", v.Root+"/"+v.RelPath)
		if err := b.DB.DeleteVideo(v.ID); err != nil {
			return fmt.Errorf("Datenbank: %w", err)
		}
		if err := os.RemoveAll(preview.Dir(b.CacheDir, v.ID)); err != nil {
			b.logger().Warn("Vorschau löschen fehlgeschlagen", "id", v.ID, "fehler", err)
		}
		return nil
	})
}

// with lädt das Video unter der Sperre und öffnet seinen Wurzelordner. Alle Zugriffe laufen
// über os.Root und können den Wurzelordner deshalb nicht verlassen.
func (b *Bin) with(id int64, fn func(*os.Root, db.Video) error) error {
	b.Files.Lock()
	defer b.Files.Unlock()
	v, err := b.DB.GetVideo(id)
	if errors.Is(err, db.ErrNotFound) {
		return &Error{Msg: "Video nicht gefunden", Err: err}
	}
	if err != nil {
		return fmt.Errorf("Datenbank: %w", err)
	}
	root, err := os.OpenRoot(filepath.Join(b.MediaRoot, v.Root))
	if err != nil {
		return &Error{Msg: fmt.Sprintf("Videoordner „%s“ ist nicht erreichbar", v.Root), Err: err}
	}
	defer root.Close()
	st, err := root.Lstat(v.RelPath)
	if err != nil {
		return explain(err)
	}
	if st.IsDir() {
		return &Error{Msg: "Videodatei nicht gefunden"}
	}
	if err := fn(root, v); err != nil {
		return err
	}
	b.Files.Moved(id)
	return nil
}

// ensureDir legt den Papierkorb-Ordner bei Bedarf mit den Rechten seines Elternordners an,
// damit andere Programme und Nutzer ihn genauso behandeln können wie den Rest.
func ensureDir(root *os.Root, parent, dir string) (created bool, err error) {
	st, err := root.Lstat(dir)
	if err == nil {
		if !st.IsDir() {
			return false, &Error{Msg: "„" + dir + "“ ist kein Ordner"}
		}
		return false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return false, explain(err)
	}
	if err := root.Mkdir(dir, 0o755); err != nil {
		return false, explain(err)
	}
	if parent == "" {
		parent = "."
	}
	if st, err := root.Stat(parent); err == nil {
		// Scheitert das (manche Netzlaufwerke), bleibt es bei 0755.
		_ = root.Chmod(dir, st.Mode()&(fs.ModePerm|fs.ModeSetgid))
	}
	return true, nil
}

// move benennt die Datei nach dir um und zieht die Datenbank mit save nach.
func (b *Bin) move(root *os.Root, v db.Video, dir, name string, save func(rel string) error) error {
	st, err := root.Lstat(v.RelPath)
	if err != nil {
		return explain(err)
	}
	if !st.Mode().IsRegular() {
		return &Error{Msg: "Die Datei ist eine Verknüpfung und wird nicht verschoben"}
	}
	rel, err := b.freeName(root, v.Root, dir, name)
	if err != nil {
		return err
	}
	if err := root.Rename(v.RelPath, rel); err != nil {
		return explain(err)
	}
	if err := save(rel); err != nil {
		if back := root.Rename(rel, v.RelPath); back != nil {
			b.logger().Error("Zurückverschieben fehlgeschlagen", "id", v.ID, "pfad", v.Root+"/"+rel, "fehler", back)
		}
		return fmt.Errorf("Datenbank: %w", err)
	}
	b.logger().Info("Video verschoben", "id", v.ID, "von", v.Root+"/"+v.RelPath, "nach", v.Root+"/"+rel)
	return nil
}

// freeName sucht in dir einen freien Namen: „Film.mkv“, „Film (2).mkv“, „Film (3).mkv“ …
// Belegt ist ein Name auch, wenn ihn nur noch ein fehlendes Video in der Datenbank trägt.
func (b *Bin) freeName(root *os.Root, rootName, dir, name string) (string, error) {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; ; n++ {
		if n > 1 {
			name = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		rel := path.Join(dir, name)
		if _, err := root.Lstat(rel); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", explain(err)
		}
		_, taken, err := b.DB.VideoByPath(rootName, rel)
		if err != nil {
			return "", fmt.Errorf("Datenbank: %w", err)
		}
		if !taken {
			return rel, nil
		}
	}
}

// explain übersetzt Dateisystemfehler in Meldungen für die Oberfläche.
func explain(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Msg: "Videodatei nicht gefunden", Err: err}
	case errors.Is(err, syscall.EROFS):
		return &Error{Msg: "Der Videoordner ist nur zum Lesen eingebunden (:ro), siehe README, Abschnitt „Papierkorb“", Err: err}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Msg: fmt.Sprintf("Videohub (UID %d) hat im Videoordner kein Schreibrecht, siehe README, Abschnitt „Papierkorb“", os.Getuid()), Err: err}
	}
	return &Error{Msg: "Dateivorgang fehlgeschlagen: " + err.Error(), Err: err}
}
