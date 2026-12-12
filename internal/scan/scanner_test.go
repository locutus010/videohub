package scan

import (
	"context"
	"crypto/rand"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/media"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newScanner(t *testing.T) (*Scanner, string) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	root := t.TempDir()
	return &Scanner{DB: d, MediaRoot: root, FFprobe: "ffprobe", Log: slog.New(slog.DiscardHandler)}, root
}

func mk(t *testing.T, root, rel string, opts media.TestVideoOpts) string {
	t.Helper()
	dir := filepath.Join(root, filepath.Dir(rel))
	require.NoError(t, os.MkdirAll(dir, 0o755))
	return media.MakeTestVideo(t, "ffmpeg", dir, filepath.Base(rel), opts)
}

func run(t *testing.T, s *Scanner) Result {
	t.Helper()
	r, err := s.Run(context.Background())
	require.NoError(t, err)
	return r
}

func TestScanAddsVideos(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/Urlaub/ä ö #1 & 'x'.mkv", media.TestVideoOpts{})
	mk(t, root, "Serien/b.mpg", media.TestVideoOpts{VideoCodec: "mpeg2video"})
	require.NoError(t, os.WriteFile(filepath.Join(root, "Filme", "notiz.txt"), []byte("x"), 0o644))

	r := run(t, s)
	assert.Equal(t, 3, r.Added)
	assert.Equal(t, 0, r.Errors)

	v, ok, err := s.DB.VideoByPath("Filme", "Urlaub/ä ö #1 & 'x'.mkv")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "Urlaub", v.Dir)
	assert.Equal(t, "ä ö #1 & 'x'.mkv", v.Name)
	assert.NotEmpty(t, v.Fingerprint)
	assert.Greater(t, v.Info.Width, 0)

	v, ok, _ = s.DB.VideoByPath("Filme", "a.mp4")
	require.True(t, ok)
	assert.Equal(t, "", v.Dir)
	_, ok, _ = s.DB.VideoByPath("Filme", "notiz.txt")
	assert.False(t, ok)
}

func TestScanIsIdempotent(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Serien/b.mp4", media.TestVideoOpts{})
	run(t, s)
	r := run(t, s)
	assert.Equal(t, Result{}, r)
	last, lr := s.LastRun()
	assert.False(t, last.IsZero())
	assert.Equal(t, r, lr)
	assert.False(t, s.Running())
}

func TestScanUpdatesChangedFile(t *testing.T) {
	s, root := newScanner(t)
	p := mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	run(t, s)
	require.NoError(t, os.Remove(p))
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{Seconds: 3})
	r := run(t, s)
	assert.Equal(t, 1, r.Updated)
	assert.Equal(t, 0, r.Added)
}

func TestScanDetectsMove(t *testing.T) {
	s, root := newScanner(t)
	p := mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	run(t, s)
	before, _, _ := s.DB.VideoByPath("Filme", "a.mp4")

	require.NoError(t, os.MkdirAll(filepath.Join(root, "Serien"), 0o755))
	require.NoError(t, os.Rename(p, filepath.Join(root, "Serien", "neu.mp4")))
	mk(t, root, "Filme/andere.mp4", media.TestVideoOpts{Seconds: 3}) // hält "Filme" nicht leer
	r := run(t, s)
	assert.Equal(t, 1, r.Moved)
	assert.Equal(t, 1, r.Added)
	assert.Equal(t, 0, r.Missing)

	after, ok, err := s.DB.VideoByPath("Serien", "neu.mp4")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, before.ID, after.ID)
	assert.False(t, after.Missing)
	_, ok, _ = s.DB.VideoByPath("Filme", "a.mp4")
	assert.False(t, ok)
}

func TestScanMarksMissing(t *testing.T) {
	s, root := newScanner(t)
	p := mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/b.mp4", media.TestVideoOpts{Seconds: 3})
	run(t, s)
	require.NoError(t, os.Remove(p))
	r := run(t, s)
	assert.Equal(t, 1, r.Missing)
	v, _, _ := s.DB.VideoByPath("Filme", "a.mp4")
	assert.True(t, v.Missing)

	// Wieder auftauchen am selben Pfad hebt "fehlend" auf.
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	run(t, s)
	v, _, _ = s.DB.VideoByPath("Filme", "a.mp4")
	assert.False(t, v.Missing)
}

func TestScanEmptyRootBrake(t *testing.T) {
	s, root := newScanner(t)
	a := mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	b := mk(t, root, "Filme/b.mp4", media.TestVideoOpts{Seconds: 3})
	mk(t, root, "Serien/c.mp4", media.TestVideoOpts{})
	run(t, s)
	require.NoError(t, os.Remove(a))
	require.NoError(t, os.Remove(b))
	r := run(t, s)
	assert.Equal(t, 0, r.Missing)
	assert.Equal(t, []string{"Filme"}, r.SkippedRoots)
	v, _, _ := s.DB.VideoByPath("Filme", "a.mp4")
	assert.False(t, v.Missing)
}

func TestScanCorruptFile(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/gut.mp4", media.TestVideoOpts{})
	junk := make([]byte, 5000)
	_, _ = rand.Read(junk)
	require.NoError(t, os.WriteFile(filepath.Join(root, "Filme", "kaputt.mp4"), junk, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "Filme", "leer.mkv"), nil, 0o644))

	r := run(t, s)
	assert.Equal(t, 3, r.Added)
	assert.Equal(t, 2, r.Errors)
	v, ok, _ := s.DB.VideoByPath("Filme", "kaputt.mp4")
	require.True(t, ok)
	assert.NotEmpty(t, v.ProbeError)
	assert.Equal(t, "failed", v.PreviewState)
	g, _, _ := s.DB.VideoByPath("Filme", "gut.mp4")
	assert.Empty(t, g.ProbeError)
	assert.Equal(t, "pending", g.PreviewState)
}

func TestScanSkipsHiddenAndSymlinkedDirs(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/.versteckt/b.mp4", media.TestVideoOpts{})
	mk(t, root, ".Papierkorb/c.mp4", media.TestVideoOpts{})
	other := t.TempDir()
	mk(t, other, "d.mp4", media.TestVideoOpts{})
	require.NoError(t, os.Symlink(other, filepath.Join(root, "Filme", "link")))
	require.NoError(t, os.Symlink(other, filepath.Join(root, "Verlinkt")))
	assert.Equal(t, 1, run(t, s).Added)
}

func TestScanDoesNotWriteMedia(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Serien/x/b.mkv", media.TestVideoOpts{})
	snap := func() map[string]string {
		m := map[string]string{}
		require.NoError(t, filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			require.NoError(t, err)
			info, err := d.Info()
			require.NoError(t, err)
			m[p] = info.ModTime().String() + "|" + info.Mode().String() + "|" + time.Duration(info.Size()).String()
			return nil
		}))
		return m
	}
	before := snap()
	run(t, s)
	run(t, s)
	assert.Equal(t, before, snap())
}

func TestRunWithCancelledContextFails(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.Run(ctx)
	assert.Error(t, err)
	assert.False(t, s.Running())
}

func TestLoopRunsOnStartAndTrigger(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	ctx, cancel := context.WithCancel(context.Background())
	trigger := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() { Loop(ctx, s, time.Hour, trigger); close(done) }()

	require.Eventually(t, func() bool { t, _ := s.LastRun(); return !t.IsZero() }, 10*time.Second, 20*time.Millisecond)
	first, _ := s.LastRun()
	mk(t, root, "Filme/b.mp4", media.TestVideoOpts{Seconds: 3})
	trigger <- struct{}{}
	require.Eventually(t, func() bool { t, r := s.LastRun(); return t.After(first) && r.Added == 1 }, 10*time.Second, 20*time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Loop endet nicht")
	}
}

func TestScanMoveAfterEarlierMissing(t *testing.T) {
	s, root := newScanner(t)
	p := mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/b.mp4", media.TestVideoOpts{Seconds: 3})
	run(t, s)
	before, _, _ := s.DB.VideoByPath("Filme", "a.mp4")

	require.NoError(t, os.Rename(p, filepath.Join(root, "Filme", "versteckt.tmp")))
	assert.Equal(t, 1, run(t, s).Missing)

	require.NoError(t, os.Rename(filepath.Join(root, "Filme", "versteckt.tmp"), filepath.Join(root, "Filme", "c.mp4")))
	r := run(t, s)
	assert.Equal(t, 1, r.Moved)
	assert.Equal(t, 0, r.Missing, "darf nicht negativ werden")
	after, ok, _ := s.DB.VideoByPath("Filme", "c.mp4")
	require.True(t, ok)
	assert.Equal(t, before.ID, after.ID)
}

func TestScanUnreadableFileIsNotMatchedAsMove(t *testing.T) {
	s, root := newScanner(t)
	p := mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/b.mp4", media.TestVideoOpts{Seconds: 3})
	run(t, s)
	require.NoError(t, os.Remove(p))
	run(t, s) // a.mp4 ist jetzt fehlend

	bad := filepath.Join(root, "Filme", "gesperrt.mp4")
	require.NoError(t, os.WriteFile(bad, []byte("x"), 0o000))
	if f, err := os.Open(bad); err == nil {
		f.Close()
		t.Skip("Datei trotz Modus 000 lesbar (root?)")
	}
	r := run(t, s)
	assert.Equal(t, 0, r.Moved)
	assert.Equal(t, 1, r.Added)
	v, _, _ := s.DB.VideoByPath("Filme", "gesperrt.mp4")
	assert.Empty(t, v.Fingerprint)
	assert.NotEmpty(t, v.ProbeError)
	a, _, _ := s.DB.VideoByPath("Filme", "a.mp4")
	assert.True(t, a.Missing)
}

func TestLoopCallsOnDoneAfterEachRun(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "a/a.mp4", media.TestVideoOpts{})
	var n atomic.Int32
	s.OnDone = func() { n.Add(1) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	trigger := make(chan struct{}, 1)
	go Loop(ctx, s, time.Hour, trigger)
	require.Eventually(t, func() bool { return n.Load() == 1 }, 10*time.Second, 20*time.Millisecond)
	trigger <- struct{}{}
	require.Eventually(t, func() bool { return n.Load() == 2 }, 10*time.Second, 20*time.Millisecond)
}

func TestScanUnreadableSubdirKeepsVideos(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/Sub/b.mp4", media.TestVideoOpts{Seconds: 3})
	mk(t, root, "Filme/Sub/tief/c.mp4", media.TestVideoOpts{Seconds: 4})
	mk(t, root, "Filme/Subway/d.mp4", media.TestVideoOpts{Seconds: 5}) // gleicher Präfix, lesbar
	run(t, s)

	sub := filepath.Join(root, "Filme", "Sub")
	require.NoError(t, os.Chmod(sub, 0o000))
	t.Cleanup(func() { os.Chmod(sub, 0o755) })
	if _, err := os.ReadDir(sub); err == nil {
		t.Skip("Ordner trotz Modus 000 lesbar (root?)")
	}
	require.NoError(t, os.Remove(filepath.Join(root, "Filme", "Subway", "d.mp4")))

	r := run(t, s)
	assert.Equal(t, 1, r.Errors)
	assert.Equal(t, 1, r.Missing, "nur das wirklich gelöschte d.mp4")
	for _, rel := range []string{"Sub/b.mp4", "Sub/tief/c.mp4"} {
		v, ok, _ := s.DB.VideoByPath("Filme", rel)
		require.True(t, ok)
		assert.False(t, v.Missing, rel)
	}
	d, _, _ := s.DB.VideoByPath("Filme", "Subway/d.mp4")
	assert.True(t, d.Missing)
}

func TestScanRenamedRootMovesVideos(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/x/b.mp4", media.TestVideoOpts{Seconds: 3})
	run(t, s)
	before, _, _ := s.DB.VideoByPath("Filme", "x/b.mp4")

	require.NoError(t, os.Rename(filepath.Join(root, "Filme"), filepath.Join(root, "Movies")))
	r := run(t, s)
	assert.Equal(t, 2, r.Moved)
	assert.Equal(t, 0, r.Added)
	assert.Equal(t, 0, r.Missing)
	assert.Empty(t, r.SkippedRoots)
	after, ok, _ := s.DB.VideoByPath("Movies", "x/b.mp4")
	require.True(t, ok)
	assert.Equal(t, before.ID, after.ID)
	n, err := s.DB.CountByRoot("Filme")
	require.NoError(t, err)
	assert.Equal(t, 0, n)
}

func TestScanVanishedRootBrake(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Serien/c.mp4", media.TestVideoOpts{Seconds: 3})
	run(t, s)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "Serien")))

	r := run(t, s)
	assert.Equal(t, 0, r.Missing)
	assert.Equal(t, []string{"Serien"}, r.SkippedRoots)
	v, ok, _ := s.DB.VideoByPath("Serien", "c.mp4")
	require.True(t, ok)
	assert.False(t, v.Missing)
}
