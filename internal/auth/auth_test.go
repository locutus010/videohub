package auth_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/auth"
	"github.com/locutus010/videohub/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newService(t *testing.T) (*auth.Service, *[]time.Duration) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	var sleeps []time.Duration
	s := &auth.Service{DB: d, Sleep: func(x time.Duration) { sleeps = append(sleeps, x) }}
	return s, &sleeps
}

func TestSetupOnlyOnce(t *testing.T) {
	s, _ := newService(t)
	req, err := s.SetupRequired()
	require.NoError(t, err)
	assert.True(t, req)
	require.NoError(t, s.Setup("geheim1"))
	req, err = s.SetupRequired()
	require.NoError(t, err)
	assert.False(t, req)
	assert.ErrorIs(t, s.Setup("anderes1"), auth.ErrAlreadySetup)
}

func TestSetupTooShort(t *testing.T) {
	s, _ := newService(t)
	assert.ErrorIs(t, s.Setup("abc"), auth.ErrTooShort)
	req, _ := s.SetupRequired()
	assert.True(t, req)
}

func TestEnvPasswordOverrides(t *testing.T) {
	s, _ := newService(t)
	require.NoError(t, s.Setup("alt123"))
	require.NoError(t, s.EnsurePassword("neu456"))
	_, err := s.Login("neu456")
	assert.NoError(t, err)
	_, err = s.Login("alt123")
	assert.ErrorIs(t, err, auth.ErrWrongPassword)
}

func TestEnsurePasswordEmptyKeepsExisting(t *testing.T) {
	s, _ := newService(t)
	require.NoError(t, s.Setup("alt123"))
	require.NoError(t, s.EnsurePassword(""))
	_, err := s.Login("alt123")
	assert.NoError(t, err)
}

func TestLoginDelayGrows(t *testing.T) {
	s, sleeps := newService(t)
	require.NoError(t, s.Setup("geheim1"))
	for i := 0; i < 6; i++ {
		_, err := s.Login("falsch")
		assert.ErrorIs(t, err, auth.ErrWrongPassword)
	}
	sec := time.Second
	assert.Equal(t, []time.Duration{1 * sec, 2 * sec, 3 * sec, 4 * sec, 5 * sec, 5 * sec}, *sleeps)
	_, err := s.Login("geheim1")
	require.NoError(t, err)
	*sleeps = nil
	_, err = s.Login("falsch")
	assert.ErrorIs(t, err, auth.ErrWrongPassword)
	assert.Equal(t, []time.Duration{1 * sec}, *sleeps)
}

func TestLogoutInvalidatesSession(t *testing.T) {
	s, _ := newService(t)
	require.NoError(t, s.Setup("geheim1"))
	tok, err := s.Login("geheim1")
	require.NoError(t, err)
	assert.Len(t, tok, 64)

	h := s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	call := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/x", nil)
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: tok})
		h.ServeHTTP(rec, r)
		return rec
	}
	assert.Equal(t, http.StatusNoContent, call().Code)
	require.NoError(t, s.Logout(tok))
	rec := call()
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.JSONEq(t, `{"error":"Nicht angemeldet"}`, rec.Body.String())
}

func TestLoginSweepsExpiredSessions(t *testing.T) {
	s, _ := newService(t)
	require.NoError(t, s.Setup("geheim1"))
	t0 := time.Unix(1900000000, 0)
	clock := t0
	s.Now = func() time.Time { return clock }
	old, err := s.Login("geheim1")
	require.NoError(t, err)
	clock = t0.Add(auth.SessionLifetime + time.Hour)
	_, err = s.Login("geheim1")
	require.NoError(t, err)
	ok, err := s.DB.SessionValid(old, t0)
	require.NoError(t, err)
	assert.False(t, ok, "abgelaufene Sitzung beim Anmelden entfernt")
}

func TestLoginRejectsWhileCheckRunning(t *testing.T) {
	s, _ := newService(t)
	require.NoError(t, s.Setup("geheim1"))
	sleeping := make(chan struct{})
	release := make(chan struct{})
	s.Sleep = func(time.Duration) { close(sleeping); <-release }

	done := make(chan error)
	go func() { _, err := s.Login("falsch"); done <- err }()
	<-sleeping

	// Während der Strafpause wird kein weiteres Passwort geprüft – auch das richtige nicht.
	_, err := s.Login("falsch2")
	assert.ErrorIs(t, err, auth.ErrBusy)
	_, err = s.Login("geheim1")
	assert.ErrorIs(t, err, auth.ErrBusy)

	close(release)
	assert.ErrorIs(t, <-done, auth.ErrWrongPassword)
	_, err = s.Login("geheim1")
	assert.NoError(t, err)
}
