package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/playback"
)

var containerTypes = map[string]string{
	"mp4":  "video/mp4",
	"mov":  "video/quicktime",
	"webm": "video/webm",
	"mkv":  "video/x-matroska",
	"ts":   "video/mp2t",
	"avi":  "video/x-msvideo",
	"mpeg": "video/mpeg",
	"wmv":  "video/x-ms-wmv",
}

// registerPlaybackRoutes: Direkt-Auslieferung und HLS-Sitzungen.
func registerPlaybackRoutes(protected *http.ServeMux, deps Deps) {
	h := &playbackHandler{deps: deps}
	protected.HandleFunc("GET /api/videos/{id}/file", h.file)
	if deps.Playback == nil {
		return
	}
	protected.HandleFunc("POST /api/play/{id}", h.play)
	protected.HandleFunc("DELETE /api/play/{session}", h.stop)
	protected.HandleFunc("GET /api/hls/{session}/index.m3u8", h.playlist)
	protected.HandleFunc("GET /api/hls/{session}/{segment}", h.segment)
}

type playbackHandler struct{ deps Deps }

// source lädt das Video und bestimmt seinen Pfad allein aus der Datenbank.
// Fehlende Videos und Pfade außerhalb von MediaRoot gelten als nicht vorhanden.
func (h *playbackHandler) source(w http.ResponseWriter, r *http.Request) (db.Video, string, bool) {
	id, ok := videoID(w, r)
	if !ok {
		return db.Video{}, "", false
	}
	v, err := h.deps.DB.GetVideo(id)
	if err == nil && v.Missing {
		err = db.ErrNotFound
	}
	if err != nil {
		(&libraryHandler{deps: h.deps}).fail(w, r, err)
		return db.Video{}, "", false
	}
	root := filepath.Clean(h.deps.MediaRoot)
	path := filepath.Join(root, v.Root, filepath.FromSlash(v.RelPath))
	if rel, err := filepath.Rel(root, path); h.deps.MediaRoot == "" || err != nil || rel == "." ||
		rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		log.Printf("Abspielen: Pfad von Video %d liegt außerhalb des Medienordners", v.ID)
		writeError(w, http.StatusNotFound, "Video nicht gefunden")
		return db.Video{}, "", false
	}
	return v, path, true
}

func (h *playbackHandler) file(w http.ResponseWriter, r *http.Request) {
	v, path, ok := h.source(w, r)
	if !ok {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "Videodatei nicht lesbar")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		writeError(w, http.StatusNotFound, "Videodatei nicht lesbar")
		return
	}
	ct := containerTypes[v.Info.Container]
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (h *playbackHandler) play(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Caps  playback.Caps `json:"caps"`
		Force string        `json:"force"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Force != "" && body.Force != "original" && body.Force != "sdr" {
		writeError(w, http.StatusBadRequest, "Ungültiger Wert für force")
		return
	}
	v, path, ok := h.source(w, r)
	if !ok {
		return
	}
	pb := h.deps.Playback
	d := playback.Decide(v.Info, body.Caps, body.Force, pb.GPU)
	resp := map[string]any{"mode": d.Mode, "session": "", "tonemap": d.Tonemap, "hdr": v.Info.HDR != ""}
	if d.Mode == playback.ModeDirect {
		pb.StopAll() // ein Nutzer, eine Wiedergabe
		resp["url"] = "/api/videos/" + strconv.FormatInt(v.ID, 10) + "/file"
		writeJSON(w, http.StatusOK, resp)
		return
	}
	// Die Sitzung überdauert die Anfrage; nur die Schlüsselbild-Suche hängt an ihr.
	s, err := pb.Start(r.Context(), v, path, d)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		log.Printf("Abspielen von Video %d: %v", v.ID, err)
		writeError(w, http.StatusInternalServerError, "Abspielen nicht möglich")
		return
	}
	resp["mode"], resp["tonemap"], resp["session"] = s.D.Mode, s.D.Tonemap, s.ID
	resp["url"] = "/api/hls/" + s.ID + "/index.m3u8"
	writeJSON(w, http.StatusOK, resp)
}

func (h *playbackHandler) stop(w http.ResponseWriter, r *http.Request) {
	h.deps.Playback.Stop(r.PathValue("session"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *playbackHandler) playlist(w http.ResponseWriter, r *http.Request) {
	pl, err := h.deps.Playback.Playlist(r.PathValue("session"))
	if err != nil {
		writeError(w, http.StatusNotFound, "Abspielsitzung nicht gefunden")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(pl))
}

func (h *playbackHandler) segment(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("segment")
	if name == "init.mp4" {
		path, err := h.deps.Playback.Init(r.PathValue("session"))
		if err != nil {
			writeError(w, http.StatusNotFound, "Segment nicht gefunden")
			return
		}
		serveSegment(w, r, path)
		return
	}
	ext := filepath.Ext(name)
	num := strings.TrimSuffix(name, ext)
	n, err := strconv.Atoi(num)
	if segmentTypes[ext] == "" || err != nil || n < 0 || strconv.Itoa(n) != num {
		writeError(w, http.StatusNotFound, "Segment nicht gefunden")
		return
	}
	path, err := h.deps.Playback.Segment(r.Context(), r.PathValue("session"), n)
	switch {
	case err == nil && filepath.Ext(path) != ext: // die Sitzung liefert ein anderes Format
		writeError(w, http.StatusNotFound, "Segment nicht gefunden")
		return
	case errors.Is(err, playback.ErrNoSession), errors.Is(err, playback.ErrNoSegment):
		writeError(w, http.StatusNotFound, "Segment nicht gefunden")
		return
	case err != nil && errors.Is(r.Context().Err(), context.Canceled):
		return // Player hat die Anfrage abgebrochen
	case err != nil:
		log.Printf("HLS-Segment %d: %v", n, err)
		writeError(w, http.StatusInternalServerError, "Segment konnte nicht erzeugt werden")
		return
	}
	serveSegment(w, r, path)
}

// segmentTypes: Endung der Segmentdateien → Content-Type.
var segmentTypes = map[string]string{".ts": "video/mp2t", ".m4s": "video/mp4", ".mp4": "video/mp4"}

func serveSegment(w http.ResponseWriter, r *http.Request, path string) {
	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "Segment nicht gefunden")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, "Segment nicht gefunden")
		return
	}
	w.Header().Set("Content-Type", segmentTypes[filepath.Ext(path)])
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", st.ModTime(), f)
}
