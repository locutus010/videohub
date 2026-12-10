package api_test

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/api"
	"github.com/locutus010/videohub/internal/auth"
	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/media"
	"github.com/locutus010/videohub/internal/preview"
	"github.com/locutus010/videohub/internal/scan"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreviewRoutes(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	cache := t.TempDir()
	svc := &auth.Service{DB: d, Sleep: func(time.Duration) {}}
	h := api.NewRouter(api.Deps{Auth: svc, DB: d, Scanner: &scan.Scanner{DB: d}, CacheDir: cache,
		PreviewStats: func() api.PreviewStats {
			p, dn, f, _ := d.PreviewCounts()
			return api.PreviewStats{Pending: p, Done: dn, Failed: f}
		}})
	require.Equal(t, 204, do(h, "POST", "/api/setup", `{"password":"geheim1"}`, nil).Code)
	cookie := do(h, "POST", "/api/login", `{"password":"geheim1"}`, nil).Result().Cookies()[0]

	v := &db.Video{Root: "r", RelPath: "a.mp4", Fingerprint: "a", MTime: time.Unix(1, 0), Info: media.Info{Duration: 30}}
	require.NoError(t, d.InsertVideo(v))
	dir := preview.Dir(cache, v.ID)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "thumb.jpg"), []byte("JPG"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "hover.mp4"), []byte("MP4"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sprite.jpg"), []byte("SPR"), 0o644))
	vtt := "WEBVTT\n\n00:00:00.000 --> 00:00:10.000\nsprite.jpg#xywh=0,0,160,90\n\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sprite.vtt"), []byte(vtt), 0o644))
	base := "/api/videos/" + strconv.FormatInt(v.ID, 10) + "/"

	for name, ct := range map[string]string{"thumb.jpg": "image/jpeg", "hover.mp4": "video/mp4",
		"sprite.jpg": "image/jpeg", "sprite.vtt": "text/vtt"} {
		rec := do(h, "GET", base+name, "", cookie)
		assert.Equal(t, 200, rec.Code, name)
		assert.Contains(t, rec.Header().Get("Content-Type"), ct, name)
		// Neu erzeugte Vorschauen behalten ihre Adresse: immer nachfragen, Last-Modified erlaubt 304.
		assert.Equal(t, "private, no-cache", rec.Header().Get("Cache-Control"), name)
		lm := rec.Header().Get("Last-Modified")
		require.NotEmpty(t, lm, name)
		req := httptest.NewRequest("GET", base+name, nil)
		req.AddCookie(cookie)
		req.Header.Set("If-Modified-Since", lm)
		cond := httptest.NewRecorder()
		h.ServeHTTP(cond, req)
		assert.Equal(t, 304, cond.Code, name)
	}
	assert.Equal(t, "JPG", do(h, "GET", base+"thumb.jpg", "", cookie).Body.String())
	// Neu erzeugt (jüngere Änderungszeit): wieder vollständig ausgeliefert.
	old := do(h, "GET", base+"thumb.jpg", "", cookie).Header().Get("Last-Modified")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "thumb.jpg"), []byte("NEU"), 0o644))
	require.NoError(t, os.Chtimes(filepath.Join(dir, "thumb.jpg"), time.Now().Add(time.Hour), time.Now().Add(time.Hour)))
	req := httptest.NewRequest("GET", base+"thumb.jpg", nil)
	req.AddCookie(cookie)
	req.Header.Set("If-Modified-Since", old)
	fresh := httptest.NewRecorder()
	h.ServeHTTP(fresh, req)
	assert.Equal(t, 200, fresh.Code)
	assert.Equal(t, "NEU", fresh.Body.String())
	assert.Contains(t, do(h, "GET", base+"sprite.vtt", "", cookie).Body.String(),
		"\n"+base+"sprite.jpg#xywh=0,0,160,90")

	require.NoError(t, os.Remove(filepath.Join(dir, "hover.mp4")))
	assert.Equal(t, 404, do(h, "GET", base+"hover.mp4", "", cookie).Code)
	assert.Equal(t, 404, do(h, "GET", "/api/videos/9999/thumb.jpg", "", cookie).Code)
	assert.Equal(t, 404, do(h, "GET", "/api/videos/abc/thumb.jpg", "", cookie).Code)
	assert.Equal(t, 401, do(h, "GET", base+"thumb.jpg", "", nil).Code, "ohne Sitzung kein Zugriff")

	rec := do(h, "GET", "/api/status", "", cookie)
	assert.Contains(t, rec.Body.String(), `"pending":1`)
}
