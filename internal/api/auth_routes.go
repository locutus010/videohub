package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/locutus010/videohub/internal/auth"
)

type passwordBody struct {
	Password string `json:"password"`
}

func registerAuthRoutes(mux *http.ServeMux, a *auth.Service) {
	mux.HandleFunc("GET /api/auth", func(w http.ResponseWriter, r *http.Request) {
		ok, err := a.Valid(r)
		if err == nil {
			var req bool
			if req, err = a.SetupRequired(); err == nil {
				writeJSON(w, http.StatusOK, map[string]bool{"authenticated": ok, "setupRequired": req})
				return
			}
		}
		writeError(w, http.StatusInternalServerError, "Interner Fehler")
	})

	mux.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		var b passwordBody
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil {
			writeError(w, http.StatusBadRequest, "Ungültige Anfrage")
			return
		}
		switch err := a.Setup(b.Password); {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, auth.ErrAlreadySetup):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, auth.ErrTooShort):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "Interner Fehler")
		}
	})

	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var b passwordBody
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil {
			writeError(w, http.StatusBadRequest, "Ungültige Anfrage")
			return
		}
		token, err := a.Login(b.Password)
		switch {
		case errors.Is(err, auth.ErrWrongPassword):
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		case errors.Is(err, auth.ErrBusy):
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusTooManyRequests, err.Error())
			return
		case err != nil:
			writeError(w, http.StatusInternalServerError, "Interner Fehler")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: auth.CookieName, Value: token, Path: "/",
			MaxAge:   int(auth.SessionLifetime.Seconds()),
			HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(auth.CookieName); err == nil {
			if err := a.Logout(c.Value); err != nil {
				writeError(w, http.StatusInternalServerError, "Interner Fehler")
				return
			}
		}
		http.SetCookie(w, &http.Cookie{Name: auth.CookieName, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		w.WriteHeader(http.StatusNoContent)
	})
}
