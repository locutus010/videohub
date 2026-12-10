// Package db hält die SQLite-Datenbank von Videohub: Videos, Tags,
// Einstellungen und Sitzungen.
package db

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// ErrNotFound wird zurückgegeben, wenn ein gesuchter Datensatz nicht existiert.
var ErrNotFound = errors.New("nicht gefunden")

// DB kapselt die Datenbankverbindung.
type DB struct {
	sql *sql.DB
}

// Open öffnet (und legt bei Bedarf an) die Datenbank und führt Migrationen aus.
func Open(path string) (*DB, error) {
	dsn := "file:" + path +
		"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	sdb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("Datenbank öffnen: %w", err)
	}
	d := &DB{sql: sdb}
	if err := d.migrate(); err != nil {
		sdb.Close()
		return nil, err
	}
	return d, nil
}

// Close schließt die Datenbank.
func (d *DB) Close() error { return d.sql.Close() }

// migrate wendet alle Migrationen an, die über PRAGMA user_version hinausgehen.
// Dateinamen beginnen mit der Versionsnummer, z. B. 0001_init.sql.
func (d *DB) migrate() error {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	var current int
	if err := d.sql.QueryRow("PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("Schemaversion lesen: %w", err)
	}
	for _, name := range names {
		prefix, _, _ := strings.Cut(name, "_")
		version, err := strconv.Atoi(prefix)
		if err != nil {
			return fmt.Errorf("Migration %q: ungültige Versionsnummer", name)
		}
		if version <= current {
			continue
		}
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := d.sql.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("Migration %s: %w", name, err)
		}
		if _, err := tx.Exec("PRAGMA user_version = " + strconv.Itoa(version)); err != nil {
			tx.Rollback()
			return fmt.Errorf("Migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		current = version
	}
	return nil
}

// reindex schreibt die Volltextzeile des Videos neu (Name, Pfad, Tags).
// Muss nach jeder Änderung an Name, Pfad oder Tags in derselben Transaktion laufen.
func reindex(tx *sql.Tx, id int64) error {
	if _, err := tx.Exec("DELETE FROM video_fts WHERE rowid = ?", id); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO video_fts (rowid, name, path, tags)
		SELECT v.id, v.name, v.root || '/' || v.rel_path,
		       COALESCE((SELECT group_concat(t.name, ' ')
		                 FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
		                 WHERE vt.video_id = v.id), '')
		FROM videos v WHERE v.id = ?`, id)
	return err
}

// GetSetting liest eine Einstellung.
func (d *DB) GetSetting(key string) (string, bool, error) {
	var v string
	err := d.sql.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// SetSetting speichert eine Einstellung.
func (d *DB) SetSetting(key, value string) error {
	_, err := d.sql.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
