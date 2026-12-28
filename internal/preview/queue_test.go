package preview

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/media"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeMaker zählt Aufrufe, schlägt für Dateien mit "kaputt" im Namen fehl und
// meldet gleichzeitige Aufrufe für dasselbe Ausgabeverzeichnis.
type fakeMaker struct {
	mu       sync.Mutex
	calls    []string
	active   map[string]int
	overlap  atomic.Bool
	delay    time.Duration
	started  chan string
	failName string
}

func (f *fakeMaker) Generate(ctx context.Context, src string, info media.Info, outDir string) error {
	f.mu.Lock()
	if f.active == nil {
		f.active = map[string]int{}
	}
	f.calls = append(f.calls, src)
	f.active[outDir]++
	if f.active[outDir] > 1 {
		f.overlap.Store(true)
	}
	f.mu.Unlock()
	defer func() { f.mu.Lock(); f.active[outDir]--; f.mu.Unlock() }()
	if f.started != nil {
		f.started <- src
	}
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return ctx.Err()
	}
	if f.failName != "" && filepath.Base(src) == f.failName {
		return errors.New("ffmpeg fehlgeschlagen: kaputt")
	}
	return nil
}

func (f *fakeMaker) callCount() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.calls) }

func newQueueEnv(t *testing.T, names ...string) (*Queue, *fakeMaker, []int64) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "q.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	var ids []int64
	for _, n := range names {
		v := &db.Video{Root: "r", RelPath: n, Fingerprint: n, MTime: time.Unix(1700000000, 0), Info: media.Info{Duration: 30}}
		require.NoError(t, d.InsertVideo(v))
		ids = append(ids, v.ID)
	}
	fm := &fakeMaker{}
	q := &Queue{DB: d, Gen: fm, MediaRoot: "/medien", CacheDir: t.TempDir(), Workers: 2,
		Busy: func() bool { return false }, Log: slog.New(slog.DiscardHandler)}
	return q, fm, ids
}

func startQueue(t *testing.T, q *Queue) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { q.Run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("Queue.Run endet nicht")
		}
	})
}

func counts(t *testing.T, q *Queue) (p, d, f int) {
	t.Helper()
	p, d, f, err := q.DB.PreviewCounts()
	require.NoError(t, err)
	return
}

func TestQueueProcessesAll(t *testing.T) {
	q, fm, ids := newQueueEnv(t, "a.mp4", "b.mp4", "kaputt.mp4", "c.mp4")
	fm.failName = "kaputt.mp4"
	fm.delay = 10 * time.Millisecond
	startQueue(t, q)
	require.Eventually(t, func() bool { p, _, _ := counts(t, q); return p == 0 }, 5*time.Second, 20*time.Millisecond)
	_, d, f := counts(t, q)
	assert.Equal(t, 3, d)
	assert.Equal(t, 1, f)
	bad, err := q.DB.GetVideo(ids[2])
	require.NoError(t, err)
	assert.Equal(t, "failed", bad.PreviewState)
	assert.Contains(t, bad.PreviewError, "kaputt")
	assert.Equal(t, 4, fm.callCount(), "kein Video doppelt, auch das fehlgeschlagene nicht")
	assert.False(t, fm.overlap.Load())
}

func TestQueuePassesPathAndDir(t *testing.T) {
	q, fm, ids := newQueueEnv(t, "Ordner/ä #1.mp4")
	startQueue(t, q)
	require.Eventually(t, func() bool { _, d, _ := counts(t, q); return d == 1 }, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, []string{filepath.Join("/medien", "r", "Ordner", "ä #1.mp4")}, fm.calls)
	assert.Equal(t, filepath.Join(q.CacheDir, "previews", "1"), Dir(q.CacheDir, ids[0]))
}

func TestQueuePausesWhenBusy(t *testing.T) {
	q, fm, _ := newQueueEnv(t, "a.mp4", "b.mp4", "c.mp4")
	var busy atomic.Bool
	busy.Store(true)
	q.Busy = busy.Load
	startQueue(t, q)
	time.Sleep(3 * time.Second)
	_, d, _ := counts(t, q)
	assert.Equal(t, 0, d)
	assert.Equal(t, 0, fm.callCount())
	busy.Store(false)
	require.Eventually(t, func() bool { _, d, _ := counts(t, q); return d == 3 }, 8*time.Second, 50*time.Millisecond)
}

func TestQueueBusyDoesNotAbortRunningJob(t *testing.T) {
	q, fm, _ := newQueueEnv(t, "a.mp4")
	fm.delay = 300 * time.Millisecond
	fm.started = make(chan string, 1)
	var busy atomic.Bool
	q.Busy = busy.Load
	startQueue(t, q)
	<-fm.started
	busy.Store(true)
	require.Eventually(t, func() bool { _, d, _ := counts(t, q); return d == 1 }, 5*time.Second, 20*time.Millisecond)
}

func TestQueueSkipsMissing(t *testing.T) {
	q, fm, ids := newQueueEnv(t, "weg.mp4", "da.mp4")
	_, err := q.DB.MarkMissingExcept("r", map[int64]bool{ids[1]: true})
	require.NoError(t, err)
	startQueue(t, q)
	require.Eventually(t, func() bool { _, d, _ := counts(t, q); return d == 1 }, 5*time.Second, 20*time.Millisecond)
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, 1, fm.callCount())
	v, err := q.DB.GetVideo(ids[0])
	require.NoError(t, err)
	assert.Equal(t, "pending", v.PreviewState)
}

func TestQueueWakePicksUpNewVideos(t *testing.T) {
	q, _, _ := newQueueEnv(t)
	startQueue(t, q)
	time.Sleep(100 * time.Millisecond)
	v := &db.Video{Root: "r", RelPath: "neu.mp4", Fingerprint: "n", MTime: time.Unix(1, 0), Info: media.Info{Duration: 5}}
	require.NoError(t, q.DB.InsertVideo(v))
	q.Wake()
	require.Eventually(t, func() bool { _, d, _ := counts(t, q); return d == 1 }, 3*time.Second, 20*time.Millisecond,
		"Wake muss die 10-s-Wartezeit abkürzen")
}

func TestQueueNeverRunsSameVideoTwice(t *testing.T) {
	q, fm, _ := newQueueEnv(t, "a.mp4", "b.mp4")
	q.Workers = 4
	fm.delay = 200 * time.Millisecond
	startQueue(t, q)
	require.Eventually(t, func() bool { _, d, _ := counts(t, q); return d == 2 }, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, 2, fm.callCount())
	assert.False(t, fm.overlap.Load())
}

func TestQueueCancelLeavesJobPending(t *testing.T) {
	q, fm, ids := newQueueEnv(t, "a.mp4")
	fm.delay = time.Minute
	fm.started = make(chan string, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { q.Run(ctx); close(done) }()
	<-fm.started
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run endet nicht")
	}
	v, err := q.DB.GetVideo(ids[0])
	require.NoError(t, err)
	assert.Equal(t, "pending", v.PreviewState, "Abbruch beim Beenden ist kein Fehler des Videos")
}

func TestDir(t *testing.T) {
	assert.Equal(t, filepath.Join("/c", "previews", "42"), Dir("/c", 42))
	_ = os.PathSeparator
}

func TestQueueSupersededByScanIsRequeued(t *testing.T) {
	q, fm, ids := newQueueEnv(t, "a.mp4")
	fm.delay = 100 * time.Millisecond
	fm.started = make(chan string, 4)
	startQueue(t, q)
	<-fm.started // erster Lauf läuft
	require.NoError(t, q.DB.UpdateFile(ids[0], 99, time.Unix(1700000999, 0), "neu", media.Info{Duration: 30}, ""))
	q.Wake()
	require.Eventually(t, func() bool { return fm.callCount() == 2 }, 5*time.Second, 20*time.Millisecond,
		"geänderte Datei muss erneut erzeugt werden")
	require.Eventually(t, func() bool { _, d, _ := counts(t, q); return d == 1 }, 5*time.Second, 20*time.Millisecond)
	v, _ := q.DB.GetVideo(ids[0])
	assert.Equal(t, "done", v.PreviewState)
}

// Wird ein Video während der Erzeugung endgültig gelöscht, bleibt kein Vorschauordner zurück.
func TestQueueRemovesPreviewOfDeletedVideo(t *testing.T) {
	q, _, ids := newQueueEnv(t, "a.mp4")
	v, err := q.DB.GetVideo(ids[0])
	require.NoError(t, err)
	dir := Dir(q.CacheDir, v.ID)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "thumb.jpg"), []byte("x"), 0o644))
	require.NoError(t, q.DB.DeleteVideo(v.ID))
	assert.True(t, q.process(context.Background(), v))
	assert.NoDirExists(t, dir)
}
