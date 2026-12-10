// Package api stellt die HTTP-Schnittstelle bereit.
package api

import (
	"encoding/json"
	"net/http"
)

// Deps bündelt die Abhängigkeiten der Handler; spätere Aufgaben ergänzen Felder.
type Deps struct{}

// NewRouter baut den HTTP-Handler der Anwendung.
func NewRouter(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})
	return mux
}
