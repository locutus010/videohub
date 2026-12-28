package scan

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/media"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScanReadsTrashFolders(t *testing.T) {
	s, root := newScanner(t)
	mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/Urlaub/.Trash/b.mp4", media.TestVideoOpts{Seconds: 3})
	mk(t, root, "Filme/.Trash/unter/c.mp4", media.TestVideoOpts{Seconds: 4})
	assert.Equal(t, 2, run(t, s).Added, "Unterordner des Papierkorbs zählen nicht")
	v, ok, err := s.DB.VideoByPath("Filme", "Urlaub/.Trash/b.mp4")
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, v.Trashed)
	assert.Equal(t, "Urlaub", v.Dir)
	assert.Equal(t, Result{}, run(t, s))
}

func TestScanFollowsManualMoveToTrash(t *testing.T) {
	s, root := newScanner(t)
	p := mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	run(t, s)
	before, _, _ := s.DB.VideoByPath("Filme", "a.mp4")
	require.NoError(t, os.Mkdir(filepath.Join(root, "Filme", ".Trash"), 0o755))
	require.NoError(t, os.Rename(p, filepath.Join(root, "Filme", ".Trash", "a.mp4")))
	r := run(t, s)
	assert.Equal(t, 1, r.Moved)
	assert.Empty(t, r.SkippedRoots, "nur noch Papierkorb ist kein leerer Wurzelordner")
	after, err := s.DB.GetVideo(before.ID)
	require.NoError(t, err)
	assert.True(t, after.Trashed)
	assert.False(t, after.Missing)
}

func TestScanKeepsOrigNameWhenTrashReappears(t *testing.T) {
	s, root := newScanner(t)
	p := mk(t, root, "Filme/.Trash/a (2).mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/b.mp4", media.TestVideoOpts{Seconds: 3})
	run(t, s)
	v, _, _ := s.DB.VideoByPath("Filme", ".Trash/a (2).mp4")
	require.NoError(t, s.DB.TrashVideo(v.ID, v.RelPath, "a.mp4"))
	require.NoError(t, os.Rename(p, p+".weg"))
	assert.Equal(t, 1, run(t, s).Missing)
	require.NoError(t, os.Rename(p+".weg", p))
	run(t, s)
	v, err := s.DB.GetVideo(v.ID)
	require.NoError(t, err)
	assert.False(t, v.Missing)
	assert.Equal(t, "a.mp4", v.OrigName)
}

// Während der Scan an a.mp4 (geändert) arbeitet, wandern a.mp4 und b.mp4 in den Papierkorb.
// Die Verzeichnisliste des Scans ist da schon veraltet.
func TestScanToleratesConcurrentTrash(t *testing.T) {
	s, root := newScanner(t)
	a := mk(t, root, "Filme/a.mp4", media.TestVideoOpts{})
	mk(t, root, "Filme/b.mp4", media.TestVideoOpts{Seconds: 3})
	run(t, s)
	va, _, _ := s.DB.VideoByPath("Filme", "a.mp4")
	vb, _, _ := s.DB.VideoByPath("Filme", "b.mp4")
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(a, later, later))

	real, err := exec.LookPath("ffprobe")
	require.NoError(t, err)
	tmp := t.TempDir()
	started, release, script := filepath.Join(tmp, "started"), filepath.Join(tmp, "go"), filepath.Join(tmp, "ffprobe")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+started+"'\nwhile [ ! -e '"+release+
		"' ]; do sleep 0.02; done\nexec '"+real+"' \"$@\"\n"), 0o755))
	s.FFprobe = script

	done := make(chan Result, 1)
	go func() {
		r, _ := s.Run(context.Background())
		done <- r
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(started); return err == nil }, 5*time.Second, 5*time.Millisecond)
	trash := filepath.Join(root, "Filme", ".Trash")
	require.NoError(t, os.Mkdir(trash, 0o755))
	s.Files.Lock()
	for id, name := range map[int64]string{va.ID: "a.mp4", vb.ID: "b.mp4"} {
		require.NoError(t, os.Rename(filepath.Join(root, "Filme", name), filepath.Join(trash, name)))
		require.NoError(t, s.DB.TrashVideo(id, ".Trash/"+name, name))
		s.Files.Moved(id)
	}
	s.Files.Unlock()
	require.NoError(t, os.WriteFile(release, nil, 0o644))
	r := <-done
	assert.Equal(t, 0, r.Missing)
	assert.Equal(t, 0, r.Added)

	for _, id := range []int64{va.ID, vb.ID} {
		v, err := s.DB.GetVideo(id)
		require.NoError(t, err)
		assert.False(t, v.Missing, v.Name)
		assert.Empty(t, v.ProbeError, v.Name)
	}
	s.FFprobe = "ffprobe"
	r = run(t, s)
	assert.Equal(t, Result{Updated: 1}, r, "die Änderung an a.mp4 holt der nächste Lauf nach")
}
