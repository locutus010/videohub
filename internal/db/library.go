package db

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Query beschreibt eine Bibliotheksabfrage.
type Query struct {
	Root, Dir        string // beide leer = alle Ordner; Dir "" mit Root gesetzt = Wurzelebene. Nicht rekursiv.
	Text, Tag        string
	MinRating        int
	Favorite, Recent bool
	Trashed          bool   // true = nur Papierkorb, false = nur Bibliothek
	Sort             string // "name" | "date" | "duration" | "rating" | "watched"
	Desc             bool
	Offset, Limit    int // Limit <= 0 = ohne Begrenzung
}

var sortColumns = map[string]string{
	"name":     "name COLLATE NOCASE",
	"date":     "mtime",
	"duration": "duration",
	"rating":   "rating",
	"watched":  "last_watched",
}

// likeEscaper maskiert die LIKE-Sonderzeichen (Escape-Zeichen ist '\').
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// where baut die Bedingung der Abfrage. Fehlende Videos fehlen immer.
func (q Query) where() (string, []any) {
	where := []string{"missing = 0", "trashed = ?"}
	args := []any{q.Trashed}
	if q.Root != "" || q.Dir != "" {
		where = append(where, "root = ? AND dir = ?")
		args = append(args, q.Root, q.Dir)
	}
	for _, w := range strings.Fields(q.Text) {
		if utf8.RuneCountInString(w) >= 3 {
			where = append(where, "id IN (SELECT rowid FROM video_fts WHERE video_fts MATCH ?)")
			args = append(args, `"`+strings.ReplaceAll(w, `"`, `""`)+`"`)
		} else {
			where = append(where, `name LIKE ? ESCAPE '\'`)
			args = append(args, "%"+likeEscaper.Replace(w)+"%")
		}
	}
	if q.Tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
			WHERE vt.video_id = videos.id AND t.name = ?)`)
		args = append(args, q.Tag)
	}
	if q.MinRating > 0 {
		where = append(where, "rating >= ?")
		args = append(args, q.MinRating)
	}
	if q.Favorite {
		where = append(where, "favorite = 1")
	}
	if q.Recent {
		where = append(where, "last_watched IS NOT NULL")
	}
	return strings.Join(where, " AND "), args
}

// ListVideos liefert die Treffer der Seite und die Gesamtzahl. Fehlende Videos fehlen immer.
func (d *DB) ListVideos(q Query) ([]Video, int, error) {
	cond, args := q.where()
	var total int
	if err := d.sql.QueryRow("SELECT COUNT(*) FROM videos WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	col, ok := sortColumns[q.Sort]
	if !ok {
		col = sortColumns["name"]
	}
	dir := "ASC"
	if q.Desc {
		dir = "DESC"
	}
	query := "SELECT " + videoColumns + " FROM videos WHERE " + cond +
		" ORDER BY " + col + " " + dir + ", name COLLATE NOCASE ASC, id ASC"
	limit := q.Limit
	if limit <= 0 {
		limit = -1
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	query += " LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := d.sql.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	var out []Video
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		if err := d.loadTags(&out[i]); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

// GetVideo liefert ein Video samt Tags oder ErrNotFound.
func (d *DB) GetVideo(id int64) (Video, error) {
	v, ok, err := d.findOne("id = ?", id)
	if err != nil {
		return Video{}, err
	}
	if !ok {
		return Video{}, ErrNotFound
	}
	return v, nil
}

// SetRating setzt die Bewertung (0..5).
func (d *DB) SetRating(id int64, rating int) error {
	if rating < 0 || rating > 5 {
		return fmt.Errorf("Bewertung %d außerhalb von 0 bis 5", rating)
	}
	res, err := d.sql.Exec("UPDATE videos SET rating = ? WHERE id = ?", rating, id)
	return affected(res, err)
}

// SetFavorite setzt oder löscht die Favoritenmarke.
func (d *DB) SetFavorite(id int64, fav bool) error {
	res, err := d.sql.Exec("UPDATE videos SET favorite = ? WHERE id = ?", fav, id)
	return affected(res, err)
}

// normalizeTags trimmt, verwirft leere und fasst Duplikate ohne Rücksicht auf Groß-/Kleinschreibung zusammen.
func normalizeTags(tags []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range tags {
		t = strings.TrimSpace(t)
		key := strings.ToLower(t)
		if t == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out
}

// SetTags ersetzt die Tags des Videos, löscht ungenutzte Tags und aktualisiert den Suchindex.
func (d *DB) SetTags(id int64, tags []string) error {
	tags = normalizeTags(tags)
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM videos WHERE id = ?", id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec("DELETE FROM video_tags WHERE video_id = ?", id); err != nil {
		return err
	}
	for _, t := range tags {
		if _, err := tx.Exec("INSERT OR IGNORE INTO tags (name) VALUES (?)", t); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO video_tags (video_id, tag_id)
			SELECT ?, id FROM tags WHERE name = ?`, id, t); err != nil {
			return err
		}
	}
	if err := dropUnusedTags(tx); err != nil {
		return err
	}
	if err := reindex(tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveProgress speichert Position und Zeitpunkt; ab 90 % gilt das Video als gesehen
// (Position dann 0). Ein einmal gesehenes Video bleibt gesehen.
func (d *DB) SaveProgress(id int64, pos, duration float64, now time.Time) error {
	watched := duration > 0 && pos/duration >= 0.9
	if watched {
		pos = 0
	}
	res, err := d.sql.Exec(`UPDATE videos SET position = ?, last_watched = ?,
		watched = CASE WHEN ? THEN 1 ELSE watched END WHERE id = ?`, pos, now.Unix(), watched, id)
	return affected(res, err)
}

// TagCount ist ein Tag mit der Zahl der (nicht fehlenden) Videos.
type TagCount struct {
	Name  string
	Count int
}

// ListTags liefert alle in der Bibliothek bzw. im Papierkorb genutzten Tags alphabetisch.
func (d *DB) ListTags(trashed bool) ([]TagCount, error) {
	rows, err := d.sql.Query(`SELECT t.name, COUNT(v.id) FROM tags t
		JOIN video_tags vt ON vt.tag_id = t.id
		JOIN videos v ON v.id = vt.video_id AND v.missing = 0 AND v.trashed = ?
		GROUP BY t.id ORDER BY t.name COLLATE NOCASE`, trashed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Name, &tc.Count); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// FolderCount ist die Zahl der Videos direkt in einem Ordner.
type FolderCount struct {
	Root, Dir string
	Count     int
}

// FolderCounts zählt die nicht fehlenden Videos der Bibliothek bzw. des Papierkorbs je
// Ordner (nicht rekursiv).
func (d *DB) FolderCounts(trashed bool) ([]FolderCount, error) {
	rows, err := d.sql.Query(`SELECT root, dir, COUNT(*) FROM videos WHERE missing = 0 AND trashed = ?
		GROUP BY root, dir ORDER BY root, dir`, trashed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FolderCount
	for rows.Next() {
		var fc FolderCount
		if err := rows.Scan(&fc.Root, &fc.Dir, &fc.Count); err != nil {
			return nil, err
		}
		out = append(out, fc)
	}
	return out, rows.Err()
}
