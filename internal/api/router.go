// Package api stellt die HTTP-Schnittstelle bereit.
package api

import (
	"encoding/json"
	"io/fs"
	"net/http"

	"github.com/locutus010/videohub/internal/auth"
	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/playback"
	"github.com/locutus010/videohub/internal/scan"
	"github.com/locutus010/videohub/internal/trash"
	"github.com/locutus010/videohub/web"
)

// Deps bündelt die Abhängigkeiten der Handler; spätere Aufgaben ergänzen Felder.
type Deps struct {
	Auth        *auth.Service
	DB          *db.DB
	Scanner     *scan.Scanner
	ScanTrigger chan<- struct{}
	CacheDir    string // Wurzel der Vorschaudateien (VH_DATA_DIR)
	MediaRoot   string // Wurzel der Videoordner (VH_MEDIA_ROOT)
	Playback    *playback.Manager
	Trash       *trash.Bin

	// Optional; spätere Aufgaben (Vorschau, GPU) setzen sie. nil = 0 bzw. false.
	PreviewStats func() PreviewStats
	GPU          func() bool
}

// NewRouter baut den HTTP-Handler der Anwendung.
func NewRouter(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	// Oberfläche: alles außerhalb von /api/. Das spezifischere "/api/" unten hat Vorrang.
	if dist, err := fs.Sub(web.Dist, "dist"); err == nil {
		mux.Handle("/", newSPAHandler(dist))
	}
	if deps.Auth == nil {
		return mux
	}
	registerAuthRoutes(mux, deps.Auth)

	// Geschützter Bereich: alles unter /api/, das nicht oben öffentlich ist,
	// verlangt eine Sitzung (auch unbekannte Pfade). Spätere Aufgaben
	// registrieren ihre Routen hier an `protected`.
	protected := http.NewServeMux()
	if deps.DB != nil {
		registerLibraryRoutes(protected, deps)
		registerPreviewRoutes(protected, deps)
		registerPlaybackRoutes(protected, deps)
		registerTrashRoutes(protected, deps)
	}
	mux.Handle("/api/", deps.Auth.Middleware(protected))
	mux.Handle("/api", deps.Auth.Middleware(protected)) // sonst leitet ServeMux mit HTML-Text auf /api/ um
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
