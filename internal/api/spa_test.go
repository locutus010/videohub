package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func spaFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":      {Data: []byte("<html>app</html>")},
		"assets/app-1.js": {Data: []byte("console.log(1)")},
	}
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

func TestSPAServesIndexAndFallback(t *testing.T) {
	h := newSPAHandler(spaFS())
	for _, p := range []string{"/", "/folder/Filme", "/folder/Filme/Urlaub%202024", "/favorites"} {
		rec := get(h, p)
		if rec.Code != 200 || rec.Body.String() != "<html>app</html>" {
			t.Errorf("%s: %d %q", p, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: Cache-Control %q", p, rec.Header().Get("Cache-Control"))
		}
	}
}

func TestSPAAssets(t *testing.T) {
	h := newSPAHandler(spaFS())
	rec := get(h, "/assets/app-1.js")
	if rec.Code != 200 || rec.Body.String() != "console.log(1)" {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control %q", cc)
	}
	if rec := get(h, "/assets/missing.js"); rec.Code != 404 {
		t.Errorf("fehlendes Asset: %d", rec.Code)
	}
}

func TestSPADoesNotShadowAPI(t *testing.T) {
	if rec := get(newSPAHandler(spaFS()), "/api/unknown"); rec.Code != 404 {
		t.Errorf("/api/ im SPA-Handler: %d", rec.Code)
	}
}

func TestSPAWithoutBuild(t *testing.T) {
	rec := get(newSPAHandler(fstest.MapFS{".gitkeep": {}}), "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("ohne Build: %d", rec.Code)
	}
}

func TestRouterServesAppButKeepsAPIProtected(t *testing.T) {
	h := NewRouter(Deps{})
	if rec := get(h, "/folder/Filme"); rec.Code == 401 || rec.Code == 404 {
		t.Errorf("SPA-Pfad: %d", rec.Code)
	}
	if rec := get(h, "/api/health"); rec.Code != 200 {
		t.Errorf("health: %d", rec.Code)
	}
}
