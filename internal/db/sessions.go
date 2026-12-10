package db

import "time"

// CreateSession legt eine Sitzung mit Ablaufzeit an.
func (d *DB) CreateSession(token string, expires time.Time) error {
	_, err := d.sql.Exec("INSERT INTO sessions (token, expires_at) VALUES (?, ?)", token, expires.Unix())
	return err
}

// SessionValid prüft, ob die Sitzung existiert und zum Zeitpunkt now noch gilt. Sie schreibt
// nicht (sie läuft bei jeder Anfrage); abgelaufene Sitzungen räumt DeleteExpiredSessions auf.
func (d *DB) SessionValid(token string, now time.Time) (bool, error) {
	var n int
	err := d.sql.QueryRow("SELECT COUNT(*) FROM sessions WHERE token = ? AND expires_at > ?", token, now.Unix()).Scan(&n)
	return n > 0, err
}

// DeleteSession beendet eine Sitzung.
func (d *DB) DeleteSession(token string) error {
	_, err := d.sql.Exec("DELETE FROM sessions WHERE token = ?", token)
	return err
}

// DeleteExpiredSessions entfernt alle zum Zeitpunkt now abgelaufenen Sitzungen.
func (d *DB) DeleteExpiredSessions(now time.Time) error {
	_, err := d.sql.Exec("DELETE FROM sessions WHERE expires_at <= ?", now.Unix())
	return err
}
