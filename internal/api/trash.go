package api

import (
	"errors"
	"log"
	"net/http"

	"github.com/locutus010/videohub/internal/trash"
)

// inTrash: Die Anfrage gilt dem Papierkorb statt der Bibliothek.
func inTrash(r *http.Request) bool { return r.URL.Query().Get("trash") == "1" }

type trashFailure struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Error string `json:"error"`
}

type trashResponse struct {
	Done   []int64        `json:"done"`
	Failed []trashFailure `json:"failed"`
}

func registerTrashRoutes(protected *http.ServeMux, deps Deps) {
	if deps.Trash == nil {
		return
	}
	protected.HandleFunc("POST /api/trash", trashHandler(deps, deps.Trash.Trash))
	protected.HandleFunc("POST /api/trash/restore", trashHandler(deps, deps.Trash.Restore))
	protected.HandleFunc("POST /api/trash/delete", trashHandler(deps, deps.Trash.Delete))
}

// trashHandler wendet op auf jede ID an. Einzelne Fehlschläge halten die übrigen nicht auf.
func trashHandler(deps Deps, op func(id int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			IDs []int64 `json:"ids"`
		}
		if !decodeBody(w, r, &body) {
			return
		}
		if len(body.IDs) == 0 {
			writeError(w, http.StatusBadRequest, "Keine Videos ausgewählt")
			return
		}
		resp := trashResponse{Done: []int64{}, Failed: []trashFailure{}}
		handled := map[int64]bool{}
		for _, id := range body.IDs {
			if handled[id] {
				continue
			}
			handled[id] = true
			if deps.Playback != nil {
				deps.Playback.StopVideo(id) // die Sitzung kennt nur den alten Pfad
			}
			err := op(id)
			if err == nil {
				resp.Done = append(resp.Done, id)
				continue
			}
			log.Printf("Papierkorb: %s, Video %d: %v", r.URL.Path, id, err)
			f := trashFailure{ID: id, Error: "Interner Fehler"}
			var known *trash.Error
			if errors.As(err, &known) {
				f.Error = known.Msg
				if known.Err != nil {
					log.Printf("Papierkorb: Ursache: %v", known.Err)
				}
			}
			if v, err := deps.DB.GetVideo(id); err == nil {
				f.Name = v.Name
			}
			resp.Failed = append(resp.Failed, f)
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
