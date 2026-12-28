package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/api"
	"github.com/locutus010/videohub/internal/auth"
	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/media"
	"github.com/locutus010/videohub/internal/playback"
	"github.com/locutus010/videohub/internal/scan"
	"github.com/locutus010/videohub/internal/trash"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type trashResult struct {
	Done   []int64
	Failed []struct {
		ID          int64
		Name, Error string
	}
}

func newTrashEnv(t *testing.T) *playEnv {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	mediaRoot, cache := t.TempDir(), t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(mediaRoot, "r"), 0o755))
	log := slog.New(slog.DiscardHandler)
	pb := &playback.Manager{FFmpeg: "ffmpeg", FFprobe: "ffprobe", TmpDir: filepath.Join(t.TempDir(), "transcode"), IdleTimeout: time.Minute, Log: log}
	t.Cleanup(pb.StopAll)
	svc := &auth.Service{DB: d, Sleep: func(time.Duration) {}}
	scanner := &scan.Scanner{DB: d}
	h := api.NewRouter(api.Deps{Auth: svc, DB: d, Scanner: scanner, Playback: pb, MediaRoot: mediaRoot, CacheDir: cache,
		Trash: &trash.Bin{DB: d, MediaRoot: mediaRoot, CacheDir: cache, Files: &scanner.Files, Log: log}})
	require.Equal(t, 204, do(h, "POST", "/api/setup", `{"password":"geheim1"}`, nil).Code)
	login := do(h, "POST", "/api/login", `{"password":"geheim1"}`, nil)
	require.Equal(t, 204, login.Code)
	return &playEnv{h: h, db: d, cookie: login.Result().Cookies()[0], media: mediaRoot, pb: pb}
}

func (e *playEnv) addFile(t *testing.T, name string) int64 {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(e.media, "r", name), []byte(name), 0o644))
	v := &db.Video{Root: "r", RelPath: name, Size: 7, Fingerprint: name, MTime: time.Unix(1, 0)}
	require.NoError(t, e.db.InsertVideo(v))
	return v.ID
}

func (e *playEnv) post(t *testing.T, path, body string) (int, trashResult) {
	t.Helper()
	rec := do(e.h, "POST", path, body, e.cookie)
	var r trashResult
	if rec.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &r))
	}
	return rec.Code, r
}

func (e *playEnv) total(t *testing.T, path string) int {
	t.Helper()
	var p struct{ Total int }
	require.NoError(t, json.Unmarshal(e.get(path, nil).Body.Bytes(), &p))
	return p.Total
}

func TestTrashRoundtripOverAPI(t *testing.T) {
	e := newTrashEnv(t)
	a, b := e.addFile(t, "a.mp4"), e.addFile(t, "b.mp4")
	require.NoError(t, os.Remove(filepath.Join(e.media, "r", "b.mp4")))

	code, r := e.post(t, "/api/trash", fmt.Sprintf(`{"ids":[%d,%d,%d,999]}`, a, b, a))
	require.Equal(t, 200, code)
	assert.Equal(t, []int64{a}, r.Done, "doppelte IDs zählen einmal")
	require.Len(t, r.Failed, 2)
	assert.Equal(t, "b.mp4", r.Failed[0].Name)
	assert.Equal(t, "Videodatei nicht gefunden", r.Failed[0].Error)
	assert.Equal(t, int64(999), r.Failed[1].ID)
	assert.Equal(t, 1, e.total(t, "/api/videos"))
	assert.Equal(t, 1, e.total(t, "/api/videos?trash=1"))
	assert.Contains(t, e.get("/api/videos?trash=1", nil).Body.String(), `"trashed":true`)
	assert.Contains(t, e.get("/api/folders?trash=1", nil).Body.String(), `"count":1`)
	assert.JSONEq(t, fmt.Sprintf(`[{"id":%d,"size":7}]`, a), e.get("/api/videos/ids?trash=1&limit=1", nil).Body.String())
	assert.Equal(t, "a.mp4", e.get(fmt.Sprintf("/api/videos/%d/file", a), nil).Body.String(), "abspielbar aus dem Papierkorb")

	_, r = e.post(t, "/api/trash/restore", fmt.Sprintf(`{"ids":[%d]}`, a))
	assert.Equal(t, []int64{a}, r.Done)
	assert.Equal(t, 0, e.total(t, "/api/videos?trash=1"))

	_, r = e.post(t, "/api/trash/delete", fmt.Sprintf(`{"ids":[%d]}`, a))
	assert.Empty(t, r.Done)
	assert.FileExists(t, filepath.Join(e.media, "r", "a.mp4"))
	e.post(t, "/api/trash", fmt.Sprintf(`{"ids":[%d]}`, a))
	_, r = e.post(t, "/api/trash/delete", fmt.Sprintf(`{"ids":[%d]}`, a))
	assert.Equal(t, []int64{a}, r.Done)
	assert.Equal(t, 404, e.get(fmt.Sprintf("/api/videos/%d", a), nil).Code)
}

func TestTrashRejectsBadRequests(t *testing.T) {
	e := newTrashEnv(t)
	for _, body := range []string{`{}`, `{"ids":[]}`, `kaputt`} {
		code, _ := e.post(t, "/api/trash/delete", body)
		assert.Equal(t, 400, code, body)
	}
	assert.Equal(t, 401, do(e.h, "POST", "/api/trash/delete", `{"ids":[1]}`, nil).Code)
	assert.Equal(t, 400, e.get("/api/videos/ids?minRating=x", nil).Code)
}

func TestTrashStopsOnlyOwnPlayback(t *testing.T) {
	e := newTrashEnv(t)
	other := e.addFile(t, "b.mp4")
	id := e.addVideo(t, "a.mkv", media.TestVideoOpts{VideoCodec: "mpeg2video"})
	v, err := e.db.GetVideo(id)
	require.NoError(t, err)
	s, err := e.pb.Start(context.Background(), v, filepath.Join(e.media, "r", "a.mkv"),
		playback.Decision{Mode: playback.ModeTranscode, Encoder: playback.EncoderCPU})
	require.NoError(t, err)
	e.post(t, "/api/trash", fmt.Sprintf(`{"ids":[%d]}`, other))
	_, err = e.pb.Playlist(s.ID)
	require.NoError(t, err)
	e.post(t, "/api/trash", fmt.Sprintf(`{"ids":[%d]}`, id))
	_, err = e.pb.Playlist(s.ID)
	assert.ErrorIs(t, err, playback.ErrNoSession)
}
