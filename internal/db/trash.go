package db

import "database/sql"

// TrashDir ist der Name des Papierkorb-Ordners neben den Videos.
const TrashDir = ".Trash"

// TrashVideo setzt das Video auf den Pfad rel in einem Papierkorb-Ordner desselben
// Wurzelordners und merkt sich den ursprünglichen Namen. Zurück geht es mit MoveVideo.
func (d *DB) TrashVideo(id int64, rel, origName string) error {
	return d.setPath(id, "", rel, origName)
}

// DeleteVideo entfernt das Video samt Tags und Suchindex endgültig.
func (d *DB) DeleteVideo(id int64) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("DELETE FROM videos WHERE id = ?", id) // video_tags folgt per CASCADE
	if err := affected(res, err); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM video_fts WHERE rowid = ?", id); err != nil {
		return err
	}
	if err := dropUnusedTags(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func dropUnusedTags(tx *sql.Tx) error {
	_, err := tx.Exec("DELETE FROM tags WHERE id NOT IN (SELECT tag_id FROM video_tags)")
	return err
}

// VideoSize ist ID und Dateigröße eines Videos.
type VideoSize struct{ ID, Size int64 }

// ListSizes liefert alle Treffer der Abfrage ohne Seitengrenzen (Offset, Limit und
// Sortierung zählen nicht).
func (d *DB) ListSizes(q Query) ([]VideoSize, error) {
	cond, args := q.where()
	rows, err := d.sql.Query("SELECT id, size FROM videos WHERE "+cond, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VideoSize{}
	for rows.Next() {
		var v VideoSize
		if err := rows.Scan(&v.ID, &v.Size); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
