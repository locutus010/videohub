package api_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/api"
	"github.com/locutus010/videohub/internal/auth"
	"github.com/locutus010/videohub/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newAuthRouter(t *testing.T) http.Handler {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	svc := &auth.Service{DB: d, Sleep: func(time.Duration) {}}
	return api.NewRouter(api.Deps{Auth: svc})
}

func do(h http.Handler, method, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if c != nil {
		r.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestProtectedRouteNeedsSession(t *testing.T) {
	h := newAuthRouter(t)
	assert.Equal(t, 200, do(h, "GET", "/api/health", "", nil).Code)

	rec := do(h, "GET", "/api/folders", "", nil)
	assert.Equal(t, 401, rec.Code)
	assert.JSONEq(t, `{"error":"Nicht angemeldet"}`, rec.Body.String())

	assert.JSONEq(t, `{"authenticated":false,"setupRequired":true}`, do(h, "GET", "/api/auth", "", nil).Body.String())
	assert.Equal(t, 204, do(h, "POST", "/api/setup", `{"password":"geheim1"}`, nil).Code)
	assert.Equal(t, 409, do(h, "POST", "/api/setup", `{"password":"geheim2"}`, nil).Code)

	assert.Equal(t, 401, do(h, "POST", "/api/login", `{"password":"falsch"}`, nil).Code)
	login := do(h, "POST", "/api/login", `{"password":"geheim1"}`, nil)
	require.Equal(t, 204, login.Code)
	cs := login.Result().Cookies()
	require.Len(t, cs, 1)
	c := cs[0]
	assert.Equal(t, "vh_session", c.Name)
	assert.True(t, c.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, c.SameSite)
	assert.Equal(t, "/", c.Path)
	assert.Equal(t, 180*24*3600, c.MaxAge)

	assert.NotEqual(t, 401, do(h, "GET", "/api/folders", "", c).Code)
	assert.JSONEq(t, `{"authenticated":true,"setupRequired":false}`, do(h, "GET", "/api/auth", "", c).Body.String())

	assert.Equal(t, 204, do(h, "POST", "/api/logout", "", c).Code)
	assert.Equal(t, 401, do(h, "GET", "/api/folders", "", c).Code)
}

// Die Oberfläche unter "/" darf nichts unter /api/ verdecken.
func TestUnknownAPIPathsStayProtectedNotHTML(t *testing.T) {
	h := newAuthRouter(t)
	rec := do(h, "GET", "/api/zzz", "", nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.NotContains(t, rec.Header().Get("Content-Type"), "text/html")
	rec = do(h, "GET", "/api", "", nil)
	assert.NotContains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.NotContains(t, rec.Body.String(), "<html")
}

func TestLoginBusyIs429(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	sleeping := make(chan struct{})
	release := make(chan struct{})
	svc := &auth.Service{DB: d, Sleep: func(time.Duration) { close(sleeping); <-release }}
	require.NoError(t, svc.Setup("geheim1"))
	h := api.NewRouter(api.Deps{Auth: svc})

	done := make(chan int)
	go func() { done <- do(h, "POST", "/api/login", `{"password":"falsch"}`, nil).Code }()
	<-sleeping
	rec := do(h, "POST", "/api/login", `{"password":"geheim1"}`, nil)
	assert.Equal(t, 429, rec.Code)
	assert.Contains(t, rec.Body.String(), "warten")
	close(release)
	assert.Equal(t, 401, <-done)
}
