package api_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/api"
	"github.com/locutus010/videohub/internal/auth"
	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/media"
	"github.com/locutus010/videohub/internal/playback"
	"github.com/locutus010/videohub/internal/scan"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type playEnv struct {
	h      http.Handler
	db     *db.DB
	cookie *http.Cookie
	media  string
	pb     *playback.Manager
}

func newPlayEnv(t *testing.T) *playEnv {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	mediaRoot := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(mediaRoot, "r"), 0o755))
	pb := &playback.Manager{FFmpeg: "ffmpeg", FFprobe: "ffprobe", TmpDir: filepath.Join(t.TempDir(), "transcode"), IdleTimeout: time.Minute,
		Log: slog.New(slog.DiscardHandler)}
	t.Cleanup(pb.StopAll)
	svc := &auth.Service{DB: d, Sleep: func(time.Duration) {}}
	h := api.NewRouter(api.Deps{Auth: svc, DB: d, Scanner: &scan.Scanner{DB: d}, Playback: pb, MediaRoot: mediaRoot})
	require.Equal(t, 204, do(h, "POST", "/api/setup", `{"password":"geheim1"}`, nil).Code)
	login := do(h, "POST", "/api/login", `{"password":"geheim1"}`, nil)
	require.Equal(t, 204, login.Code)
	return &playEnv{h: h, db: d, cookie: login.Result().Cookies()[0], media: mediaRoot, pb: pb}
}

// addVideo erzeugt ein Testvideo unter <media>/r/ und trägt es mit echten Medieninfos ein.
func (e *playEnv) addVideo(t *testing.T, name string, opts media.TestVideoOpts) int64 {
	t.Helper()
	p := media.MakeTestVideo(t, "ffmpeg", filepath.Join(e.media, "r"), name, opts)
	info, err := media.Probe(context.Background(), "ffprobe", p)
	require.NoError(t, err)
	v := &db.Video{Root: "r", RelPath: name, Fingerprint: name, MTime: time.Unix(1, 0), Info: info}
	require.NoError(t, e.db.InsertVideo(v))
	return v.ID
}

func (e *playEnv) get(path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	req.AddCookie(e.cookie)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func TestDirectFileRange(t *testing.T) {
	e := newPlayEnv(t)
	id := e.addVideo(t, "a b #1 ?x %20 & 'y'.mp4", media.TestVideoOpts{Audio: true})
	url := "/api/videos/" + strconv.FormatInt(id, 10) + "/file"

	rec := e.get(url, map[string]string{"Range": "bytes=0-99"})
	assert.Equal(t, http.StatusPartialContent, rec.Code)
	assert.Equal(t, 100, rec.Body.Len())
	assert.Equal(t, "video/mp4", rec.Header().Get("Content-Type"))

	full := e.get(url, nil)
	assert.Equal(t, http.StatusOK, full.Code)
	st, err := os.Stat(filepath.Join(e.media, "r", "a b #1 ?x %20 & 'y'.mp4"))
	require.NoError(t, err)
	assert.Equal(t, int(st.Size()), full.Body.Len())

	assert.Equal(t, 404, e.get("/api/videos/9999/file", nil).Code)
	assert.Equal(t, 404, e.get("/api/videos/abc/file", nil).Code)
	assert.Equal(t, 401, do(e.h, "GET", url, "", nil).Code)

	// Ein Eintrag, dessen Pfad aus dem Medienordner hinausführt, wird nicht ausgeliefert.
	outside := filepath.Join(filepath.Dir(e.media), "draussen.mp4")
	require.NoError(t, os.WriteFile(outside, []byte("geheim"), 0o644))
	t.Cleanup(func() { os.Remove(outside) })
	v := &db.Video{Root: "r", RelPath: "../../draussen.mp4", Fingerprint: "x", MTime: time.Unix(1, 0),
		Info: media.Info{Container: "mp4"}}
	require.NoError(t, e.db.InsertVideo(v))
	assert.Equal(t, 404, e.get("/api/videos/"+strconv.FormatInt(v.ID, 10)+"/file", nil).Code)
}

type playResp struct {
	Mode, URL, Session string
	Tonemap, HDR       bool
}

func (e *playEnv) play(t *testing.T, id int64, body string) playResp {
	t.Helper()
	rec := do(e.h, "POST", "/api/play/"+strconv.FormatInt(id, 10), body, e.cookie)
	require.Equal(t, 200, rec.Code, rec.Body.String())
	var raw map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	for _, k := range []string{"mode", "url", "session", "tonemap", "hdr"} {
		require.Contains(t, raw, k)
	}
	var r playResp
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &r))
	return r
}

func TestPlayEndpointModes(t *testing.T) {
	e := newPlayEnv(t)
	chrome := `{"caps":{"H264":true,"AV1":true,"VP9":true,"AAC":true,"MP3":true,"Opus":true,"FLAC":true},"force":""}`

	mp4 := e.addVideo(t, "direkt #1.mp4", media.TestVideoOpts{Audio: true})
	r := e.play(t, mp4, chrome)
	assert.Equal(t, playResp{Mode: "direct", URL: "/api/videos/" + strconv.FormatInt(mp4, 10) + "/file"}, r)

	mpg := e.addVideo(t, "alt ?x %20.mpg", media.TestVideoOpts{Seconds: 15, VideoCodec: "mpeg2video", Audio: true})
	r = e.play(t, mpg, chrome)
	assert.Equal(t, "transcode", r.Mode)
	assert.False(t, r.HDR)
	assert.False(t, r.Tonemap)
	require.NotEmpty(t, r.Session)
	assert.Equal(t, "/api/hls/"+r.Session+"/index.m3u8", r.URL)
	assert.True(t, e.pb.CPUBusy())

	rec := e.get(r.URL, nil)
	require.Equal(t, 200, rec.Code)
	assert.Equal(t, "application/vnd.apple.mpegurl", rec.Header().Get("Content-Type"))
	seg := "/api/hls/" + r.Session + "/0.ts"
	assert.True(t, strings.Contains(rec.Body.String(), seg+"\n"), rec.Body.String())

	rec = e.get(seg, nil)
	require.Equal(t, 200, rec.Code, rec.Body.String())
	assert.Equal(t, "video/mp2t", rec.Header().Get("Content-Type"))
	assert.Greater(t, rec.Body.Len(), 1000)
	assert.Equal(t, 404, e.get("/api/hls/"+r.Session+"/99.ts", nil).Code)
	assert.Equal(t, 404, e.get("/api/hls/"+r.Session+"/x.ts", nil).Code)
	assert.Equal(t, 404, e.get("/api/hls/unbekannt/index.m3u8", nil).Code)
	assert.Equal(t, 401, do(e.h, "GET", r.URL, "", nil).Code)

	assert.Equal(t, 400, do(e.h, "POST", "/api/play/"+strconv.FormatInt(mpg, 10), `{"force":"bunt"}`, e.cookie).Code)
	assert.Equal(t, 404, do(e.h, "POST", "/api/play/9999", chrome, e.cookie).Code)

	assert.Equal(t, 204, do(e.h, "DELETE", "/api/play/"+r.Session, "", e.cookie).Code)
	assert.Equal(t, 404, e.get(r.URL, nil).Code)
	assert.False(t, e.pb.CPUBusy())
}

// AV1 aus MKV wird nur umverpackt: fMP4-Segmente mit gemeinsamem Kopf.
func TestPlayAV1Remux(t *testing.T) {
	enc, err := exec.Command("ffmpeg", "-hide_banner", "-encoders").Output()
	if err != nil || !strings.Contains(string(enc), "libsvtav1") {
		t.Skip("ffmpeg mit libsvtav1 nicht verfügbar")
	}
	e := newPlayEnv(t)
	id := e.addVideo(t, "av1.mkv", media.TestVideoOpts{Seconds: 5, VideoCodec: "libsvtav1", Audio: true})
	r := e.play(t, id, `{"caps":{"H264":true,"AV1":true,"AAC":true},"force":""}`)
	assert.Equal(t, "remux", r.Mode)
	for _, name := range []string{"init.mp4", "0.m4s"} {
		rec := e.get("/api/hls/"+r.Session+"/"+name, nil)
		require.Equal(t, 200, rec.Code, name)
		assert.Equal(t, "video/mp4", rec.Header().Get("Content-Type"), name)
		assert.Greater(t, rec.Body.Len(), 500, name)
	}
	for _, name := range []string{"0.ts", "99.m4s", "x.m4s", "lauf.mp4"} {
		assert.Equal(t, 404, e.get("/api/hls/"+r.Session+"/"+name, nil).Code, name)
	}
	assert.Equal(t, 404, e.get("/api/hls/unbekannt/init.mp4", nil).Code)
}
