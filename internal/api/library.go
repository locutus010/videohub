package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/locutus010/videohub/internal/db"
)

const (
	defaultLimit = 60
	maxLimit     = 200
)

// PreviewStats sind die Zähler der Vorschau-Warteschlange (ab Task 8 befüllt).
type PreviewStats struct {
	Pending int `json:"pending"`
	Done    int `json:"done"`
	Failed  int `json:"failed"`
}

// VideoDTO ist die JSON-Darstellung eines Videos.
type VideoDTO struct {
	ID           int64      `json:"id"`
	Root         string     `json:"root"`
	Dir          string     `json:"dir"`
	Name         string     `json:"name"`
	Size         int64      `json:"size"`
	MTime        time.Time  `json:"mtime"`
	Duration     float64    `json:"duration"`
	Width        int        `json:"width"`
	Height       int        `json:"height"`
	VideoCodec   string     `json:"videoCodec"`
	AudioCodec   string     `json:"audioCodec"`
	Container    string     `json:"container"`
	HDR          string     `json:"hdr"`
	Is4K         bool       `json:"is4k"`
	Rating       int        `json:"rating"`
	Favorite     bool       `json:"favorite"`
	Position     float64    `json:"position"`
	LastWatched  *time.Time `json:"lastWatched"`
	Watched      bool       `json:"watched"`
	Tags         []string   `json:"tags"`
	PreviewState string     `json:"previewState"`
	Trashed      bool       `json:"trashed"`
	ProbeError   string     `json:"probeError"`
}

func toDTO(v db.Video) VideoDTO {
	tags := v.Tags
	if tags == nil {
		tags = []string{}
	}
	return VideoDTO{
		ID: v.ID, Root: v.Root, Dir: v.Dir, Name: v.Name, Size: v.Size, MTime: v.MTime,
		Duration: v.Info.Duration, Width: v.Info.Width, Height: v.Info.Height,
		VideoCodec: v.Info.VideoCodec, AudioCodec: v.Info.AudioCodec, Container: v.Info.Container,
		HDR: string(v.Info.HDR), Is4K: v.Info.Is4K(),
		Rating: v.Rating, Favorite: v.Favorite, Position: v.Position,
		LastWatched: v.LastWatched, Watched: v.Watched, Tags: tags,
		PreviewState: v.PreviewState, Trashed: v.Trashed, ProbeError: v.ProbeError,
	}
}

// FolderNode ist ein Knoten des Ordnerbaums.
type FolderNode struct {
	Name     string        `json:"name"`
	Root     string        `json:"root"`
	Dir      string        `json:"dir"`
	Count    int           `json:"count"`
	Children []*FolderNode `json:"children"`
}

// buildTree baut aus den Ordnerzahlen den Baum; Zwischenordner erscheinen mit count 0.
func buildTree(counts []db.FolderCount) []*FolderNode {
	roots := []*FolderNode{}
	byKey := map[string]*FolderNode{}
	ensure := func(root, dir, name string, parent *FolderNode) *FolderNode {
		key := root + "\x00" + dir
		if n, ok := byKey[key]; ok {
			return n
		}
		n := &FolderNode{Name: name, Root: root, Dir: dir, Children: []*FolderNode{}}
		byKey[key] = n
		if parent == nil {
			roots = append(roots, n)
		} else {
			parent.Children = append(parent.Children, n)
		}
		return n
	}
	for _, c := range counts {
		node := ensure(c.Root, "", c.Root, nil)
		if c.Dir != "" {
			cur := ""
			for _, part := range strings.Split(c.Dir, "/") {
				if cur != "" {
					cur += "/"
				}
				cur += part
				node = ensure(c.Root, cur, part, node)
			}
		}
		node.Count = c.Count
	}
	var sortNodes func(ns []*FolderNode)
	sortNodes = func(ns []*FolderNode) {
		sort.SliceStable(ns, func(i, j int) bool {
			return strings.ToLower(ns[i].Name) < strings.ToLower(ns[j].Name)
		})
		for _, n := range ns {
			sortNodes(n.Children)
		}
	}
	sortNodes(roots)
	return roots
}

type scanResultDTO struct {
	Added        int      `json:"added"`
	Updated      int      `json:"updated"`
	Moved        int      `json:"moved"`
	Missing      int      `json:"missing"`
	Errors       int      `json:"errors"`
	SkippedRoots []string `json:"skippedRoots"`
}

func registerLibraryRoutes(protected *http.ServeMux, deps Deps) {
	h := &libraryHandler{deps: deps}
	protected.HandleFunc("GET /api/folders", h.folders)
	protected.HandleFunc("GET /api/videos", h.list)
	protected.HandleFunc("GET /api/videos/ids", h.ids)
	protected.HandleFunc("GET /api/videos/{id}", h.get)
	protected.HandleFunc("PATCH /api/videos/{id}", h.patch)
	protected.HandleFunc("PUT /api/videos/{id}/tags", h.setTags)
	protected.HandleFunc("POST /api/videos/{id}/progress", h.progress)
	protected.HandleFunc("GET /api/tags", h.tags)
	protected.HandleFunc("GET /api/status", h.status)
	protected.HandleFunc("POST /api/scan", h.scan)
}

type libraryHandler struct{ deps Deps }

func (h *libraryHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Video nicht gefunden")
		return
	}
	log.Printf("Bibliothek: %s %s: %v", r.Method, r.URL.Path, err)
	writeError(w, http.StatusInternalServerError, "Interner Fehler")
}

// videoID liest die ID aus dem Pfad; ungültige IDs gelten als unbekannt (404).
func videoID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "Video nicht gefunden")
		return 0, false
	}
	return id, true
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return false
	}
	return true
}

func (h *libraryHandler) folders(w http.ResponseWriter, r *http.Request) {
	counts, err := h.deps.DB.FolderCounts(inTrash(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, buildTree(counts))
}

// videoQuery liest Filter, Sortierung und Seite aus der Adresse.
func videoQuery(w http.ResponseWriter, r *http.Request) (db.Query, bool) {
	p := r.URL.Query()
	q := db.Query{
		Root: p.Get("root"), Dir: p.Get("dir"), Text: p.Get("q"), Tag: p.Get("tag"),
		Favorite: p.Get("favorite") == "1", Recent: p.Get("recent") == "1", Trashed: inTrash(r),
		Sort: p.Get("sort"), Limit: defaultLimit,
	}
	ints := []struct {
		key string
		dst *int
	}{{"minRating", &q.MinRating}, {"offset", &q.Offset}, {"limit", &q.Limit}}
	for _, f := range ints {
		if s := p.Get(f.key); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "Ungültiger Parameter "+f.key)
				return q, false
			}
			*f.dst = n
		}
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	if q.Recent && q.Sort == "" {
		q.Sort = "watched" // „Zuletzt angesehen“: neueste zuerst
	}
	if q.Limit <= 0 {
		q.Limit = defaultLimit
	}
	if q.Limit > maxLimit {
		q.Limit = maxLimit
	}
	switch p.Get("order") {
	case "desc":
		q.Desc = true
	case "asc":
	default:
		q.Desc = q.Sort == "watched" // zuletzt gesehen zuerst
	}
	return q, true
}

func (h *libraryHandler) list(w http.ResponseWriter, r *http.Request) {
	q, ok := videoQuery(w, r)
	if !ok {
		return
	}
	vs, total, err := h.deps.DB.ListVideos(q)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items := make([]VideoDTO, len(vs))
	for i, v := range vs {
		items[i] = toDTO(v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// ids liefert ID und Größe aller Treffer ohne Seitengrenzen („Alle auswählen“).
func (h *libraryHandler) ids(w http.ResponseWriter, r *http.Request) {
	q, ok := videoQuery(w, r)
	if !ok {
		return
	}
	vs, err := h.deps.DB.ListSizes(q)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]map[string]int64, len(vs))
	for i, v := range vs {
		out[i] = map[string]int64{"id": v.ID, "size": v.Size}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *libraryHandler) respondVideo(w http.ResponseWriter, r *http.Request, id int64) {
	v, err := h.deps.DB.GetVideo(id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDTO(v))
}

func (h *libraryHandler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := videoID(w, r); ok {
		h.respondVideo(w, r, id)
	}
}

func (h *libraryHandler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := videoID(w, r)
	if !ok {
		return
	}
	var body struct {
		Rating   *int  `json:"rating"`
		Favorite *bool `json:"favorite"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Rating != nil && (*body.Rating < 0 || *body.Rating > 5) {
		writeError(w, http.StatusBadRequest, "Bewertung muss zwischen 0 und 5 liegen")
		return
	}
	if _, err := h.deps.DB.GetVideo(id); err != nil {
		h.fail(w, r, err)
		return
	}
	if body.Rating != nil {
		if err := h.deps.DB.SetRating(id, *body.Rating); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	if body.Favorite != nil {
		if err := h.deps.DB.SetFavorite(id, *body.Favorite); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	h.respondVideo(w, r, id)
}

func (h *libraryHandler) setTags(w http.ResponseWriter, r *http.Request) {
	id, ok := videoID(w, r)
	if !ok {
		return
	}
	var body struct {
		Tags []string `json:"tags"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := h.deps.DB.SetTags(id, body.Tags); err != nil {
		h.fail(w, r, err)
		return
	}
	h.respondVideo(w, r, id)
}

func (h *libraryHandler) progress(w http.ResponseWriter, r *http.Request) {
	id, ok := videoID(w, r)
	if !ok {
		return
	}
	var body struct {
		Position float64 `json:"position"`
		Duration float64 `json:"duration"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Position < 0 || body.Duration < 0 {
		writeError(w, http.StatusBadRequest, "Ungültige Position")
		return
	}
	if err := h.deps.DB.SaveProgress(id, body.Position, body.Duration, time.Now()); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *libraryHandler) tags(w http.ResponseWriter, r *http.Request) {
	tags, err := h.deps.DB.ListTags(inTrash(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(tags))
	for i, t := range tags {
		out[i] = map[string]any{"name": t.Name, "count": t.Count}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *libraryHandler) status(w http.ResponseWriter, r *http.Request) {
	scanInfo := map[string]any{"running": false, "lastRun": nil, "result": nil}
	if s := h.deps.Scanner; s != nil {
		scanInfo["running"] = s.Running()
		if at, res := s.LastRun(); !at.IsZero() {
			scanInfo["lastRun"] = at
			skipped := res.SkippedRoots
			if skipped == nil {
				skipped = []string{}
			}
			scanInfo["result"] = scanResultDTO{res.Added, res.Updated, res.Moved, res.Missing, res.Errors, skipped}
		}
	}
	var previews PreviewStats
	if h.deps.PreviewStats != nil {
		previews = h.deps.PreviewStats()
	}
	gpu := h.deps.GPU != nil && h.deps.GPU()
	writeJSON(w, http.StatusOK, map[string]any{"scan": scanInfo, "previews": previews, "gpu": gpu})
}

func (h *libraryHandler) scan(w http.ResponseWriter, r *http.Request) {
	if h.deps.ScanTrigger != nil {
		select {
		case h.deps.ScanTrigger <- struct{}{}:
		default: // ein Auslöser wartet bereits
		}
	}
	w.WriteHeader(http.StatusAccepted)
}
