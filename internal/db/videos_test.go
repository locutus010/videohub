package db

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/media"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openTest(t *testing.T) *DB {
	t.Helper()
	d, err := Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	return d
}

func newVideo(root, rel, fp string) *Video {
	return &Video{
		Root: root, RelPath: rel, Size: 1234, MTime: time.Unix(1700000000, 123456789), Fingerprint: fp,
		Info: media.Info{Duration: 12.5, Width: 3840, Height: 2160, VideoCodec: "hevc", AudioCodec: "aac",
			Container: "matroska", Bitrate: 9000000, PixFmt: "yuv420p10le", ColorTransfer: "smpte2084",
			ColorPrimaries: "bt2020", HDR: media.HDR10, Interlaced: true},
	}
}

func TestInsertAndFindByPath(t *testing.T) {
	d := openTest(t)
	v := newVideo("Filme", "Urlaub/a b#1.mkv", "fp1")
	require.NoError(t, d.InsertVideo(v))
	require.NotZero(t, v.ID)

	got, ok, err := d.VideoByPath("Filme", "Urlaub/a b#1.mkv")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, v.ID, got.ID)
	require.Equal(t, "Urlaub", got.Dir)
	require.Equal(t, "a b#1.mkv", got.Name)
	require.Equal(t, "pending", got.PreviewState)
	require.Equal(t, v.Info, got.Info)
	require.Equal(t, int64(1234), got.Size)
	require.True(t, got.MTime.Equal(v.MTime))
	require.Equal(t, "fp1", got.Fingerprint)
	require.Nil(t, got.LastWatched)

	_, ok, err = d.VideoByPath("Filme", "gibt-es-nicht.mkv")
	require.NoError(t, err)
	require.False(t, ok)

	top := newVideo("Filme", "top.mkv", "fp2")
	require.NoError(t, d.InsertVideo(top))
	require.Equal(t, "", top.Dir)
	require.Equal(t, "top.mkv", top.Name)
}

func TestMoveKeepsUserData(t *testing.T) {
	d := openTest(t)
	v := newVideo("Filme", "alt/x.mkv", "fp1")
	require.NoError(t, d.InsertVideo(v))
	_, err := d.sql.Exec("UPDATE videos SET rating = 4, missing = 1 WHERE id = ?", v.ID)
	require.NoError(t, err)

	require.NoError(t, d.MoveVideo(v.ID, "Filme", "neu/y.mkv"))
	got, ok, err := d.VideoByPath("Filme", "neu/y.mkv")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, v.ID, got.ID)
	require.Equal(t, 4, got.Rating)
	require.False(t, got.Missing)
	require.Equal(t, "neu", got.Dir)
	require.Equal(t, "y.mkv", got.Name)

	// Volltextindex folgt dem neuen Pfad.
	var n int
	require.NoError(t, d.sql.QueryRow("SELECT COUNT(*) FROM video_fts WHERE video_fts MATCH '\"y.mkv\"' AND rowid = ?", v.ID).Scan(&n))
	require.Equal(t, 1, n)
	require.NoError(t, d.sql.QueryRow("SELECT COUNT(*) FROM video_fts WHERE video_fts MATCH '\"x.mkv\"'").Scan(&n))
	require.Equal(t, 0, n)

	require.ErrorIs(t, d.MoveVideo(9999, "Filme", "z.mkv"), ErrNotFound)
}

func TestMarkMissingExcept(t *testing.T) {
	d := openTest(t)
	var ids []int64
	for _, rel := range []string{"a.mkv", "b.mkv", "c.mkv"} {
		v := newVideo("Filme", rel, "fp-"+rel)
		require.NoError(t, d.InsertVideo(v))
		ids = append(ids, v.ID)
	}
	s := newVideo("Serien", "s.mkv", "fp-s")
	require.NoError(t, d.InsertVideo(s))

	n, err := d.MarkMissingExcept("Filme", map[int64]bool{ids[0]: true})
	require.NoError(t, err)
	require.Equal(t, 2, n)

	for i, want := range []bool{false, true, true} {
		v, _, err := d.VideoByPath("Filme", []string{"a.mkv", "b.mkv", "c.mkv"}[i])
		require.NoError(t, err)
		require.Equal(t, want, v.Missing, ids[i])
	}
	got, _, err := d.VideoByPath("Serien", "s.mkv")
	require.NoError(t, err)
	require.False(t, got.Missing)

	c, err := d.CountByRoot("Filme")
	require.NoError(t, err)
	require.Equal(t, 1, c)

	// Erneuter Lauf zählt bereits fehlende nicht noch einmal.
	n, err = d.MarkMissingExcept("Filme", map[int64]bool{ids[0]: true})
	require.NoError(t, err)
	require.Equal(t, 0, n)
}

func TestMissingByFingerprint(t *testing.T) {
	d := openTest(t)
	v := newVideo("Filme", "a.mkv", "same")
	require.NoError(t, d.InsertVideo(v))
	_, ok, err := d.MissingByFingerprint("same")
	require.NoError(t, err)
	require.False(t, ok)

	_, err = d.MarkMissingExcept("Filme", map[int64]bool{})
	require.NoError(t, err)
	got, ok, err := d.MissingByFingerprint("same")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, v.ID, got.ID)
	_, ok, _ = d.MissingByFingerprint("other")
	require.False(t, ok)
}

func TestUpdateFileResetsPreview(t *testing.T) {
	d := openTest(t)
	v := newVideo("Filme", "a.mkv", "fp1")
	require.NoError(t, d.InsertVideo(v))
	_, err := d.sql.Exec("UPDATE videos SET preview_state = 'done' WHERE id = ?", v.ID)
	require.NoError(t, err)

	info := media.Info{Duration: 99, Width: 1920, Height: 1080, VideoCodec: "h264"}
	mt := time.Unix(1800000000, 0)
	require.NoError(t, d.UpdateFile(v.ID, 77, mt, "fp2", info, "kaputt"))
	got, _, err := d.VideoByPath("Filme", "a.mkv")
	require.NoError(t, err)
	require.Equal(t, "failed", got.PreviewState, "Probe-Fehler: Vorschau gilt als fehlgeschlagen")
	require.Equal(t, int64(77), got.Size)
	require.Equal(t, "fp2", got.Fingerprint)
	require.Equal(t, info, got.Info)
	require.Equal(t, "kaputt", got.ProbeError)
	require.True(t, got.MTime.Equal(mt))
	require.NoError(t, d.UpdateFile(v.ID, 78, mt, "fp3", info, ""))
	got, _, err = d.VideoByPath("Filme", "a.mkv")
	require.NoError(t, err)
	require.Equal(t, "pending", got.PreviewState)
	require.Empty(t, got.PreviewError)
	require.ErrorIs(t, d.UpdateFile(9999, 1, mt, "x", info, ""), ErrNotFound)
}

func TestSessions(t *testing.T) {
	d := openTest(t)
	now := time.Unix(1900000000, 0)
	require.NoError(t, d.CreateSession("tok", now.Add(time.Hour)))

	ok, err := d.SessionValid("tok", now)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = d.SessionValid("tok", now.Add(2*time.Hour))
	require.NoError(t, err)
	require.False(t, ok)

	require.NoError(t, d.CreateSession("tok2", now.Add(time.Hour)))
	require.NoError(t, d.DeleteSession("tok2"))
	ok, err = d.SessionValid("tok2", now)
	require.NoError(t, err)
	require.False(t, ok)
	ok, _ = d.SessionValid("unbekannt", now)
	require.False(t, ok)
}

func TestSessionValidIsReadOnly(t *testing.T) {
	d := openTest(t)
	now := time.Unix(1900000000, 0)
	require.NoError(t, d.CreateSession("alt", now.Add(time.Hour)))
	ok, err := d.SessionValid("alt", now.Add(2*time.Hour))
	require.NoError(t, err)
	require.False(t, ok, "abgelaufen")
	// Die Prüfung löscht nichts: zu einem früheren Zeitpunkt gilt die Sitzung noch.
	ok, _ = d.SessionValid("alt", now)
	require.True(t, ok)

	require.NoError(t, d.CreateSession("neu", now.Add(5*time.Hour)))
	require.NoError(t, d.DeleteExpiredSessions(now.Add(2*time.Hour)))
	ok, _ = d.SessionValid("alt", now)
	require.False(t, ok, "abgelaufene Sitzung aufgeräumt")
	ok, _ = d.SessionValid("neu", now.Add(2*time.Hour))
	require.True(t, ok, "gültige Sitzung bleibt")
}

func TestSettings(t *testing.T) {
	d := openTest(t)
	_, ok, err := d.GetSetting("k")
	require.NoError(t, err)
	require.False(t, ok)
	require.NoError(t, d.SetSetting("k", "1"))
	require.NoError(t, d.SetSetting("k", "2"))
	v, ok, err := d.GetSetting("k")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "2", v)
}

func TestFTSTrigramAndReindex(t *testing.T) {
	d := openTest(t)
	v := newVideo("Filme", "Urlaub/Strandtag.mkv", "fp1")
	require.NoError(t, d.InsertVideo(v))
	var n int
	require.NoError(t, d.sql.QueryRow(`SELECT COUNT(*) FROM video_fts WHERE video_fts MATCH 'randta'`).Scan(&n))
	require.Equal(t, 1, n)

	// reindex übernimmt Tags aus video_tags.
	_, err := d.sql.Exec("INSERT INTO tags (name) VALUES ('Familie')")
	require.NoError(t, err)
	_, err = d.sql.Exec("INSERT INTO video_tags (video_id, tag_id) VALUES (?, 1)", v.ID)
	require.NoError(t, err)
	tx, err := d.sql.Begin()
	require.NoError(t, err)
	require.NoError(t, reindex(tx, v.ID))
	require.NoError(t, tx.Commit())
	require.NoError(t, d.sql.QueryRow(`SELECT COUNT(*) FROM video_fts WHERE tags MATCH 'amili'`).Scan(&n))
	require.Equal(t, 1, n)

	got, _, err := d.VideoByPath("Filme", "Urlaub/Strandtag.mkv")
	require.NoError(t, err)
	require.Equal(t, []string{"Familie"}, got.Tags)
}

func TestReopenKeepsData(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.db")
	d, err := Open(p)
	require.NoError(t, err)
	require.NoError(t, d.InsertVideo(newVideo("Filme", "a.mkv", "fp")))
	require.NoError(t, d.Close())

	d, err = Open(p)
	require.NoError(t, err)
	defer d.Close()
	_, ok, err := d.VideoByPath("Filme", "a.mkv")
	require.NoError(t, err)
	require.True(t, ok)
	var ver int
	require.NoError(t, d.sql.QueryRow("PRAGMA user_version").Scan(&ver))
	require.Equal(t, 2, ver)
	var fk, bt int
	require.NoError(t, d.sql.QueryRow("PRAGMA foreign_keys").Scan(&fk))
	require.NoError(t, d.sql.QueryRow("PRAGMA busy_timeout").Scan(&bt))
	require.Equal(t, 1, fk)
	require.Equal(t, 5000, bt)
}

func TestConcurrentWriters(t *testing.T) {
	d := openTest(t)
	var ids []int64
	for i := 0; i < 50; i++ {
		v := newVideo("Filme", fmt.Sprintf("v%d.mkv", i), fmt.Sprintf("fp%d", i))
		require.NoError(t, d.InsertVideo(v))
		ids = append(ids, v.ID)
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	errs := make(chan error, 3)
	run := func(f func(i int) error) {
		go func() {
			for i := 0; time.Now().Before(deadline); i++ {
				if err := f(i); err != nil {
					errs <- err
					return
				}
			}
			errs <- nil
		}()
	}
	run(func(int) error { _, err := d.MarkMissingExcept("Filme", map[int64]bool{ids[0]: true}); return err })
	run(func(i int) error { return d.SetSetting("k", fmt.Sprint(i)) })
	run(func(i int) error {
		return d.UpdateFile(ids[1], int64(i), time.Unix(int64(i), 0), "x", media.Info{}, "")
	})
	for i := 0; i < 3; i++ {
		require.NoError(t, <-errs)
	}
}

func TestMissingByFingerprintEmpty(t *testing.T) {
	d := openTest(t)
	v := newVideo("Filme", "a.mkv", "")
	require.NoError(t, d.InsertVideo(v))
	_, err := d.MarkMissingExcept("Filme", map[int64]bool{})
	require.NoError(t, err)
	_, ok, err := d.MissingByFingerprint("")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestNextPendingPreviews(t *testing.T) {
	d := openTest(t)
	var ids []int64
	for _, n := range []string{"a", "b", "c", "d"} {
		v := &Video{Root: "r", RelPath: n + ".mp4", Fingerprint: n, MTime: time.Unix(1, 0)}
		require.NoError(t, d.InsertVideo(v))
		ids = append(ids, v.ID)
	}
	_, err := d.MarkMissingExcept("r", map[int64]bool{ids[0]: true, ids[2]: true, ids[3]: true})
	require.NoError(t, err) // b fehlt
	require.NoError(t, d.SetPreviewState(ids[3], "done", ""))

	got, err := d.NextPendingPreviews(10, nil)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, []int64{ids[0], ids[2]}, []int64{got[0].ID, got[1].ID})

	got, err = d.NextPendingPreviews(1, map[int64]bool{ids[0]: true})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, ids[2], got[0].ID)

	got, err = d.NextPendingPreviews(1, map[int64]bool{ids[0]: true, ids[2]: true})
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestSetPreviewStateAndCounts(t *testing.T) {
	d := openTest(t)
	var ids []int64
	for _, n := range []string{"a", "b", "c", "d"} {
		v := &Video{Root: "r", RelPath: n + ".mp4", Fingerprint: n, MTime: time.Unix(1, 0)}
		require.NoError(t, d.InsertVideo(v))
		ids = append(ids, v.ID)
	}
	require.NoError(t, d.SetPreviewState(ids[0], "done", ""))
	require.NoError(t, d.SetPreviewState(ids[1], "failed", "kaputt"))
	_, err := d.MarkMissingExcept("r", map[int64]bool{ids[0]: true, ids[1]: true, ids[2]: true})
	require.NoError(t, err) // d fehlt und zählt nicht
	p, dn, f, err := d.PreviewCounts()
	require.NoError(t, err)
	assert.Equal(t, []int{1, 1, 1}, []int{p, dn, f})
	v, err := d.GetVideo(ids[1])
	require.NoError(t, err)
	assert.Equal(t, "kaputt", v.PreviewError)
	assert.ErrorIs(t, d.SetPreviewState(9999, "done", ""), ErrNotFound)
}

func TestFinishPreviewIsConditional(t *testing.T) {
	d := openTest(t)
	v := &Video{Root: "r", RelPath: "a.mp4", Fingerprint: "fp1", MTime: time.Unix(5, 0)}
	require.NoError(t, d.InsertVideo(v))
	claimed, err := d.GetVideo(v.ID)
	require.NoError(t, err)

	// Datei ändert sich, während die Vorschau entsteht.
	require.NoError(t, d.UpdateFile(v.ID, 10, time.Unix(6, 0), "fp2", media.Info{Duration: 9}, ""))
	ok, err := d.FinishPreview(claimed, "done", "")
	require.NoError(t, err)
	assert.False(t, ok)
	got, _ := d.GetVideo(v.ID)
	assert.Equal(t, "pending", got.PreviewState)

	ok, err = d.FinishPreview(got, "done", "")
	require.NoError(t, err)
	assert.True(t, ok)
	got, _ = d.GetVideo(v.ID)
	assert.Equal(t, "done", got.PreviewState)
}
