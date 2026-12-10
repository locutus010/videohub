package api

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/locutus010/videohub/internal/preview"
)

var previewTypes = map[string]string{
	"thumb.jpg":  "image/jpeg",
	"hover.mp4":  "video/mp4",
	"sprite.jpg": "image/jpeg",
	"sprite.vtt": "text/vtt; charset=utf-8",
}

// registerPreviewRoutes liefert die erzeugten Vorschaudateien aus (404, solange sie fehlen).
func registerPreviewRoutes(mux *http.ServeMux, deps Deps) {
	for name := range previewTypes {
		mux.HandleFunc("GET /api/videos/{id}/"+name, func(w http.ResponseWriter, r *http.Request) {
			servePreview(w, r, deps, name)
		})
	}
}

func servePreview(w http.ResponseWriter, r *http.Request, deps Deps, name string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "Vorschau nicht gefunden")
		return
	}
	path := filepath.Join(preview.Dir(deps.CacheDir, id), name)
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		writeError(w, http.StatusNotFound, "Vorschau nicht gefunden")
		return
	}
	w.Header().Set("Content-Type", previewTypes[name])
	// Neu erzeugte Vorschauen behalten ihre Adresse: der Browser fragt jedes Mal nach und
	// bekommt über Last-Modified/If-Modified-Since ein 304, solange sich nichts geändert hat.
	w.Header().Set("Cache-Control", "private, no-cache")
	if name != "sprite.vtt" {
		http.ServeFile(w, r, path)
		return
	}
	// Die Datei verweist relativ auf sprite.jpg; ausgeliefert wird die absolute API-Adresse.
	data, err := os.ReadFile(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "Vorschau nicht gefunden")
		return
	}
	url := "/api/videos/" + strconv.FormatInt(id, 10) + "/sprite.jpg#"
	data = bytes.ReplaceAll(data, []byte("\nsprite.jpg#"), []byte("\n"+url))
	http.ServeContent(w, r, name, st.ModTime(), bytes.NewReader(data))
}
