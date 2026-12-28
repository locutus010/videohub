package trash

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/preview"
	"github.com/locutus010/videohub/internal/scan"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type env struct {
	*Bin
	t *testing.T
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	return &env{t: t, Bin: &Bin{DB: d, MediaRoot: t.TempDir(), CacheDir: t.TempDir(),
		Files: &scan.FileGuard{}, Log: slog.New(slog.DiscardHandler)}}
}

func (e *env) path(rel string) string { return filepath.Join(e.MediaRoot, "Filme", rel) }

// write legt nur die Datei an, add auch den Datenbankeintrag.
func (e *env) write(rel, content string) {
	e.t.Helper()
	require.NoError(e.t, os.MkdirAll(filepath.Dir(e.path(rel)), 0o755))
	require.NoError(e.t, os.WriteFile(e.path(rel), []byte(content), 0o644))
}

func (e *env) add(rel, content string) int64 {
	e.t.Helper()
	e.write(rel, content)
	v := &db.Video{Root: "Filme", RelPath: rel, Fingerprint: rel, MTime: time.Unix(1, 0)}
	require.NoError(e.t, e.DB.InsertVideo(v))
	return v.ID
}

func (e *env) get(id int64) db.Video {
	e.t.Helper()
	v, err := e.DB.GetVideo(id)
	require.NoError(e.t, err)
	return v
}

func (e *env) content(rel string) string {
	e.t.Helper()
	b, err := os.ReadFile(e.path(rel))
	require.NoError(e.t, err)
	return string(b)
}

// refused prüft, dass err eine für die Oberfläche gedachte Meldung mit text ist.
func refused(t *testing.T, err error, text string) {
	t.Helper()
	var e *Error
	require.True(t, errors.As(err, &e), "%v", err)
	assert.Contains(t, e.Error(), text)
}

func TestTrashAndRestore(t *testing.T) {
	e := newEnv(t)
	id := e.add("Urlaub/ä #1 'x'.mp4", "inhalt")
	require.NoError(t, e.Trash(id))
	assert.NoFileExists(t, e.path("Urlaub/ä #1 'x'.mp4"))
	assert.Equal(t, "inhalt", e.content("Urlaub/.Trash/ä #1 'x'.mp4"))
	assert.True(t, e.get(id).Trashed)
	require.NoError(t, e.Trash(id), "schon im Papierkorb: nichts zu tun")

	require.NoError(t, e.Restore(id))
	assert.Equal(t, "inhalt", e.content("Urlaub/ä #1 'x'.mp4"))
	v := e.get(id)
	assert.False(t, v.Trashed)
	assert.Equal(t, "Urlaub/ä #1 'x'.mp4", v.RelPath)
	require.NoError(t, e.Restore(id), "schon in der Bibliothek: nichts zu tun")
}

func TestTrashDirTakesParentMode(t *testing.T) {
	e := newEnv(t)
	id := e.add("a.mp4", "x")
	require.NoError(t, os.Chmod(e.path(""), 0o775))
	require.NoError(t, e.Trash(id))
	st, err := os.Stat(e.path(".Trash"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o775), st.Mode().Perm())
}

func TestNamesAreNumberedNeverOverwritten(t *testing.T) {
	e := newEnv(t)
	e.write(".Trash/a.mp4", "fremd")
	first := e.add("a.mp4", "eins")
	require.NoError(t, e.Trash(first))
	assert.Equal(t, "fremd", e.content(".Trash/a.mp4"))
	assert.Equal(t, "eins", e.content(".Trash/a (2).mp4"))
	second := e.add("a.mp4", "zwei")
	require.NoError(t, e.Trash(second))
	assert.Equal(t, "zwei", e.content(".Trash/a (3).mp4"))

	// Zurück unter dem ursprünglichen Namen; der zweite weicht aus.
	require.NoError(t, e.Restore(first))
	assert.Equal(t, "eins", e.content("a.mp4"))
	require.NoError(t, e.Restore(second))
	assert.Equal(t, "eins", e.content("a.mp4"))
	assert.Equal(t, "zwei", e.content("a (2).mp4"))
}

// Ein Name, den nur noch ein fehlendes Video in der Datenbank belegt, ist nicht frei.
func TestNameTakenByMissingVideo(t *testing.T) {
	e := newEnv(t)
	old := e.add(".Trash/a.mp4", "alt")
	require.NoError(t, os.Remove(e.path(".Trash/a.mp4")))
	id := e.add("a.mp4", "neu")
	require.NoError(t, e.Trash(id))
	assert.Equal(t, ".Trash/a (2).mp4", e.get(id).RelPath)
	assert.Equal(t, ".Trash/a.mp4", e.get(old).RelPath)
}

func TestDelete(t *testing.T) {
	e := newEnv(t)
	id := e.add("a.mp4", "x")
	e.write("b.mp4", "bleibt")
	dir := preview.Dir(e.CacheDir, id)
	require.NoError(t, os.MkdirAll(dir, 0o755))

	refused(t, e.Delete(id), "nicht im Papierkorb")
	assert.FileExists(t, e.path("a.mp4"))

	require.NoError(t, e.Trash(id))
	require.NoError(t, e.Delete(id))
	assert.NoFileExists(t, e.path(".Trash/a.mp4"))
	assert.FileExists(t, e.path("b.mp4"))
	assert.NoDirExists(t, dir)
	_, err := e.DB.GetVideo(id)
	assert.ErrorIs(t, err, db.ErrNotFound)
	refused(t, e.Delete(id), "nicht gefunden")
}

func TestReadOnlyFolder(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root darf immer schreiben")
	}
	e := newEnv(t)
	id := e.add("a.mp4", "x")
	gone := e.add(".Trash/b.mp4", "y")
	for _, d := range []string{"", ".Trash"} {
		require.NoError(t, os.Chmod(e.path(d), 0o555))
		t.Cleanup(func() { _ = os.Chmod(e.path(d), 0o755) })
	}
	refused(t, e.Trash(id), "Schreibrecht")
	refused(t, e.Restore(gone), "Schreibrecht")
	refused(t, e.Delete(gone), "Schreibrecht")
	assert.Equal(t, "a.mp4", e.get(id).RelPath)
	assert.Equal(t, ".Trash/b.mp4", e.get(gone).RelPath)
	assert.FileExists(t, e.path("a.mp4"))
	assert.FileExists(t, e.path(".Trash/b.mp4"))
}

func TestMissingFileKeepsUserData(t *testing.T) {
	e := newEnv(t)
	id := e.add("a.mp4", "x")
	gone := e.add(".Trash/b.mp4", "y")
	require.NoError(t, os.RemoveAll(e.path("")))
	refused(t, e.Trash(id), "nicht")
	refused(t, e.Delete(gone), "nicht")
	require.NoError(t, os.MkdirAll(e.path(""), 0o755)) // nicht eingehängt: leerer Ordner
	refused(t, e.Trash(id), "nicht gefunden")
	refused(t, e.Delete(gone), "nicht gefunden")
	e.get(id)
	e.get(gone)
	assert.NoDirExists(t, e.path(".Trash"), "kein leerer Papierkorb als Überbleibsel")
}

func TestLinksAreRefused(t *testing.T) {
	e := newEnv(t)
	id := e.add("a.mp4", "x")
	require.NoError(t, os.Rename(e.path("a.mp4"), e.path("ziel.bin")))
	require.NoError(t, os.Symlink("ziel.bin", e.path("a.mp4")))
	refused(t, e.Trash(id), "Verknüpfung")

	other := t.TempDir()
	b := e.add("Sub/b.mp4", "y")
	require.NoError(t, os.Symlink(other, e.path("Sub/.Trash")))
	refused(t, e.Trash(b), ".Trash")
	assert.FileExists(t, e.path("Sub/b.mp4"))
}
