package db

import (
	"database/sql"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/locutus010/videohub/internal/media"
)

// Video ist ein Eintrag der Bibliothek samt Nutzerdaten.
type Video struct {
	ID            int64
	Root, RelPath string // RelPath mit '/' getrennt, relativ zum Wurzelordner
	Dir, Name     string // Dir = Elternpfad von RelPath ("" im Wurzelordner), ohne TrashDir
	Trashed       bool   // liegt in einem Papierkorb-Ordner; folgt aus RelPath
	OrigName      string // Name vor dem Verschieben in den Papierkorb, sonst leer
	Size          int64
	MTime         time.Time
	Fingerprint   string
	Info          media.Info
	ProbeError    string
	Missing       bool
	PreviewState  string // "pending" | "done" | "failed"
	PreviewError  string
	Rating        int
	Favorite      bool
	Position      float64
	LastWatched   *time.Time
	Watched       bool
	Tags          []string
}

const videoColumns = `id, root, rel_path, dir, name, size, mtime, fingerprint,
	duration, width, height, video_codec, audio_codec, container, bitrate,
	pix_fmt, color_transfer, color_primaries, hdr, interlaced,
	probe_error, missing, preview_state, preview_error,
	video_duration, rating, favorite, position, last_watched, watched, trashed, orig_name`

type rowScanner interface{ Scan(dest ...any) error }

func scanVideo(r rowScanner) (Video, error) {
	var v Video
	var mtime int64
	var hdr string
	var lastWatched sql.NullInt64
	err := r.Scan(&v.ID, &v.Root, &v.RelPath, &v.Dir, &v.Name, &v.Size, &mtime, &v.Fingerprint,
		&v.Info.Duration, &v.Info.Width, &v.Info.Height, &v.Info.VideoCodec, &v.Info.AudioCodec,
		&v.Info.Container, &v.Info.Bitrate, &v.Info.PixFmt, &v.Info.ColorTransfer,
		&v.Info.ColorPrimaries, &hdr, &v.Info.Interlaced,
		&v.ProbeError, &v.Missing, &v.PreviewState, &v.PreviewError,
		&v.Info.VideoDuration, &v.Rating, &v.Favorite, &v.Position, &lastWatched, &v.Watched,
		&v.Trashed, &v.OrigName)
	if err != nil {
		return Video{}, err
	}
	v.MTime = time.Unix(0, mtime)
	v.Info.HDR = media.HDRKind(hdr)
	if lastWatched.Valid {
		t := time.Unix(lastWatched.Int64, 0)
		v.LastWatched = &t
	}
	return v, nil
}

// loadTags füllt v.Tags (alphabetisch, ohne Beachtung der Groß-/Kleinschreibung).
func (d *DB) loadTags(v *Video) error {
	rows, err := d.sql.Query(`SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
		WHERE vt.video_id = ? ORDER BY t.name`, v.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	v.Tags = nil
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		v.Tags = append(v.Tags, name)
	}
	return rows.Err()
}

func (d *DB) findOne(where string, args ...any) (Video, bool, error) {
	v, err := scanVideo(d.sql.QueryRow("SELECT "+videoColumns+" FROM videos WHERE "+where+" LIMIT 1", args...))
	if errors.Is(err, sql.ErrNoRows) {
		return Video{}, false, nil
	}
	if err != nil {
		return Video{}, false, err
	}
	if err := d.loadTags(&v); err != nil {
		return Video{}, false, err
	}
	return v, true, nil
}

// splitPath leitet Dir, Name und Trashed aus einem '/'-getrennten Pfad ab. Für Videos im
// Papierkorb ist dir der Ordner, in dem der Papierkorb liegt.
func splitPath(rel string) (dir, name string, trashed bool) {
	dir, name = path.Dir(rel), path.Base(rel)
	if path.Base(dir) == TrashDir {
		dir, trashed = path.Dir(dir), true
	}
	if dir == "." {
		dir = ""
	}
	return dir, name, trashed
}

// VideoByPath findet ein Video über Wurzelordner und relativen Pfad.
func (d *DB) VideoByPath(root, rel string) (Video, bool, error) {
	return d.findOne("root = ? AND rel_path = ?", root, rel)
}

// MissingByFingerprint findet ein als fehlend markiertes Video mit gleichem Fingerabdruck.
func (d *DB) MissingByFingerprint(fp string) (Video, bool, error) {
	if fp == "" {
		return Video{}, false, nil
	}
	return d.findOne("missing = 1 AND fingerprint = ? ORDER BY id", fp)
}

// InsertVideo legt ein neues Video an und setzt v.ID; die Vorschau beginnt als "pending",
// bei ProbeError als "failed" (ohne lesbare Videospur gibt es nichts zu rendern).
func (d *DB) InsertVideo(v *Video) error {
	v.Dir, v.Name, v.Trashed = splitPath(v.RelPath)
	v.PreviewState = "pending"
	if v.ProbeError != "" {
		v.PreviewState = "failed"
		v.PreviewError = v.ProbeError
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO videos (root, rel_path, dir, name, size, mtime, fingerprint,
		duration, width, height, video_codec, audio_codec, container, bitrate,
		pix_fmt, color_transfer, color_primaries, hdr, interlaced,
		probe_error, missing, preview_state, preview_error, video_duration, trashed)
		VALUES (?,?,?,?,?,?,?, ?,?,?,?,?,?,?, ?,?,?,?,?, ?,?,?,?,?,?)`,
		v.Root, v.RelPath, v.Dir, v.Name, v.Size, v.MTime.UnixNano(), v.Fingerprint,
		v.Info.Duration, v.Info.Width, v.Info.Height, v.Info.VideoCodec, v.Info.AudioCodec,
		v.Info.Container, v.Info.Bitrate, v.Info.PixFmt, v.Info.ColorTransfer,
		v.Info.ColorPrimaries, string(v.Info.HDR), v.Info.Interlaced,
		v.ProbeError, v.Missing, v.PreviewState, v.PreviewError, v.Info.VideoDuration, v.Trashed)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err := reindex(tx, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	v.ID = id
	return nil
}

// UpdateFile übernimmt geänderte Dateidaten und setzt die Vorschau auf "pending" zurück
// (bei probeErr auf "failed").
func (d *DB) UpdateFile(id int64, size int64, mtime time.Time, fp string, info media.Info, probeErr string) error {
	state := "pending"
	if probeErr != "" {
		state = "failed"
	}
	res, err := d.sql.Exec(`UPDATE videos SET size = ?, mtime = ?, fingerprint = ?,
		duration = ?, width = ?, height = ?, video_codec = ?, audio_codec = ?, container = ?,
		bitrate = ?, pix_fmt = ?, color_transfer = ?, color_primaries = ?, hdr = ?, interlaced = ?,
		probe_error = ?, video_duration = ?,
		preview_state = ?, preview_error = ?
		WHERE id = ?`,
		size, mtime.UnixNano(), fp,
		info.Duration, info.Width, info.Height, info.VideoCodec, info.AudioCodec, info.Container,
		info.Bitrate, info.PixFmt, info.ColorTransfer, info.ColorPrimaries, string(info.HDR), info.Interlaced,
		probeErr, info.VideoDuration, state, probeErr, id)
	return affected(res, err)
}

// MoveVideo setzt einen neuen Pfad, hebt "fehlend" auf und behält alle Nutzerdaten.
func (d *DB) MoveVideo(id int64, root, rel string) error {
	return d.setPath(id, root, rel, "")
}

// setPath setzt alle vom Pfad abhängigen Spalten; ein leerer root bleibt unverändert.
func (d *DB) setPath(id int64, root, rel, origName string) error {
	dir, name, trashed := splitPath(rel)
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE videos SET root = CASE WHEN ? = '' THEN root ELSE ? END,
		rel_path = ?, dir = ?, name = ?, trashed = ?, orig_name = ?, missing = 0
		WHERE id = ?`, root, root, rel, dir, name, trashed, origName, id)
	if err := affected(res, err); err != nil {
		return err
	}
	if err := reindex(tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// MarkPresent hebt "fehlend" auf; das Video liegt wieder an seinem Pfad.
func (d *DB) MarkPresent(id int64) error {
	res, err := d.sql.Exec("UPDATE videos SET missing = 0 WHERE id = ?", id)
	return affected(res, err)
}

// MarkMissingExcept markiert alle Videos des Wurzelordners als fehlend, deren ID nicht
// in seen steht, und liefert die Zahl der neu markierten.
func (d *DB) MarkMissingExcept(root string, seen map[int64]bool) (int, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id FROM videos WHERE root = ? AND missing = 0", root)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		if !seen[id] {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := tx.Exec("UPDATE videos SET missing = 1 WHERE id = ?", id); err != nil {
			return 0, err
		}
	}
	return len(ids), tx.Commit()
}

// IDsUnder liefert die IDs der nicht fehlenden Videos eines Wurzelordners, deren relativer
// Pfad gleich prefix ist oder darunter liegt; ein leerer prefix umfasst den ganzen Ordner.
func (d *DB) IDsUnder(root, prefix string) ([]int64, error) {
	rows, err := d.sql.Query(`SELECT id FROM videos WHERE root = ? AND missing = 0
		AND (? = '' OR rel_path = ? OR substr(rel_path, 1, length(?) + 1) = ? || '/')`,
		root, prefix, prefix, prefix, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Roots liefert alle Wurzelordner mit nicht fehlenden Videos, sortiert.
func (d *DB) Roots() ([]string, error) {
	rows, err := d.sql.Query("SELECT DISTINCT root FROM videos WHERE missing = 0 ORDER BY root")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roots []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return nil, err
		}
		roots = append(roots, r)
	}
	return roots, rows.Err()
}

// PresentByFingerprintIn findet ein nicht fehlendes Video mit gleichem Fingerabdruck in
// einem der angegebenen Wurzelordner.
func (d *DB) PresentByFingerprintIn(fp string, roots []string) (Video, bool, error) {
	if fp == "" || len(roots) == 0 {
		return Video{}, false, nil
	}
	args := []any{fp}
	for _, r := range roots {
		args = append(args, r)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(roots)), ",")
	return d.findOne("missing = 0 AND fingerprint = ? AND root IN ("+marks+") ORDER BY id", args...)
}

// CountByRoot zählt die nicht fehlenden Videos eines Wurzelordners.
func (d *DB) CountByRoot(root string) (int, error) {
	var n int
	err := d.sql.QueryRow("SELECT COUNT(*) FROM videos WHERE root = ? AND missing = 0", root).Scan(&n)
	return n, err
}

// affected wandelt "keine Zeile betroffen" in ErrNotFound um.
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// NextPendingPreviews liefert bis zu limit nicht fehlende Videos mit ausstehender Vorschau,
// aufsteigend nach ID, ohne die IDs in exclude (gerade in Arbeit).
func (d *DB) NextPendingPreviews(limit int, exclude map[int64]bool) ([]Video, error) {
	if limit <= 0 {
		return nil, nil
	}
	// Die Ausschlussliste ist klein (höchstens Zahl der Worker); Überschuss wird mitgeholt.
	rows, err := d.sql.Query("SELECT "+videoColumns+` FROM videos
		WHERE preview_state = 'pending' AND missing = 0 ORDER BY id LIMIT ?`, limit+len(exclude))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Video
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			return nil, err
		}
		if !exclude[v.ID] && len(out) < limit {
			out = append(out, v)
		}
	}
	return out, rows.Err()
}

// SetPreviewState setzt Zustand ("pending" | "done" | "failed") und Fehlertext der Vorschau.
func (d *DB) SetPreviewState(id int64, state, errMsg string) error {
	res, err := d.sql.Exec("UPDATE videos SET preview_state = ?, preview_error = ? WHERE id = ?", state, errMsg, id)
	return affected(res, err)
}

// PreviewCounts zählt die nicht fehlenden Videos je Vorschau-Zustand.
func (d *DB) PreviewCounts() (pending, done, failed int, err error) {
	rows, err := d.sql.Query(`SELECT preview_state, COUNT(*) FROM videos WHERE missing = 0 GROUP BY preview_state`)
	if err != nil {
		return 0, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return 0, 0, 0, err
		}
		switch state {
		case "pending":
			pending = n
		case "done":
			done = n
		case "failed":
			failed = n
		}
	}
	return pending, done, failed, rows.Err()
}

// FinishPreview setzt das Ergebnis einer Vorschau nur, wenn das Video noch "pending" ist und
// Pfad, Fingerabdruck und Änderungszeit denen des beanspruchten v entsprechen. false heißt: die
// Datei wurde inzwischen verändert, verschoben oder gelöscht, das Ergebnis ist überholt.
func (d *DB) FinishPreview(v Video, state, errMsg string) (bool, error) {
	res, err := d.sql.Exec(`UPDATE videos SET preview_state = ?, preview_error = ?
		WHERE id = ? AND preview_state = 'pending' AND fingerprint = ? AND mtime = ?
		AND root = ? AND rel_path = ?`,
		state, errMsg, v.ID, v.Fingerprint, v.MTime.UnixNano(), v.Root, v.RelPath)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
