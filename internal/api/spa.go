package api

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// newSPAHandler liefert die gebaute Oberfläche: vorhandene Dateien direkt,
// alle anderen Pfade (Ansichten der App) als index.html. Unter /api/ antwortet
// er nie mit der App.
func newSPAHandler(dist fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
			return
		}
		p := path.Clean("/" + r.URL.Path)
		if p == "/api" || strings.HasPrefix(p, "/api/") {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(p, "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(dist, name); err == nil && st.Mode().IsRegular() {
				if strings.HasPrefix(name, "assets/") {
					// Dateinamen enthalten den Inhalts-Hash.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				http.ServeFileFS(w, r, dist, name)
				return
			}
			if strings.HasPrefix(name, "assets/") {
				http.NotFound(w, r) // fehlendes Asset nicht mit HTML beantworten
				return
			}
		}
		index, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.Error(w, "Oberfläche nicht gebaut (npm --prefix web run build)", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
	})
}
