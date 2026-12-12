// Package auth kümmert sich um die Anmeldung mit einem einzigen Passwort.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/locutus010/videohub/internal/db"
	"golang.org/x/crypto/bcrypt"
)

const (
	// CookieName ist der Name des Sitzungs-Cookies.
	CookieName = "vh_session"
	// SessionLifetime ist die Gültigkeit einer Sitzung.
	SessionLifetime = 180 * 24 * time.Hour

	settingKey  = "password_hash"
	minLength   = 6
	maxDelaySec = 5
)

var (
	ErrAlreadySetup  = errors.New("Passwort ist bereits eingerichtet")
	ErrTooShort      = errors.New("Passwort ist zu kurz (mindestens 6 Zeichen)")
	ErrWrongPassword = errors.New("Falsches Passwort")
	ErrBusy          = errors.New("Anmeldung wird gerade geprüft – bitte kurz warten")
)

// Service prüft Passwort und verwaltet Sitzungen.
type Service struct {
	DB    *db.DB
	Now   func() time.Time
	Sleep func(time.Duration)

	checkMu  sync.Mutex // hält eine Passwortprüfung samt Strafpause; nie zwei gleichzeitig
	mu       sync.Mutex
	failures int
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) sleep(d time.Duration) {
	if s.Sleep != nil {
		s.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (s *Service) storeHash(password string) error {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.DB.SetSetting(settingKey, string(h))
}

// EnsurePassword übernimmt ein per Umgebung vorgegebenes Passwort (überschreibt das gespeicherte).
func (s *Service) EnsurePassword(fromEnv string) error {
	if fromEnv == "" {
		return nil
	}
	return s.storeHash(fromEnv)
}

// SetupRequired meldet, ob noch kein Passwort existiert.
func (s *Service) SetupRequired() (bool, error) {
	_, ok, err := s.DB.GetSetting(settingKey)
	return !ok, err
}

// Setup legt das Passwort fest, solange noch keines existiert.
func (s *Service) Setup(password string) error {
	required, err := s.SetupRequired()
	if err != nil {
		return err
	}
	if !required {
		return ErrAlreadySetup
	}
	if len(password) < minLength {
		return ErrTooShort
	}
	return s.storeHash(password)
}

// Login prüft das Passwort und legt eine Sitzung an. Bei einem Fehlversuch wird
// die Antwort um min(Fehlversuche in Folge, 5) Sekunden verzögert. Es läuft immer nur
// eine Prüfung samt Verzögerung; weitere Anfragen währenddessen erhalten ErrBusy, damit
// parallele Anfragen die Verzögerung nicht umgehen.
func (s *Service) Login(password string) (string, error) {
	if !s.checkMu.TryLock() {
		return "", ErrBusy
	}
	defer s.checkMu.Unlock()
	hash, ok, err := s.DB.GetSetting(settingKey)
	if err != nil {
		return "", err
	}
	if !ok || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		s.mu.Lock()
		s.failures++
		n := min(s.failures, maxDelaySec)
		s.mu.Unlock()
		s.sleep(time.Duration(n) * time.Second)
		return "", ErrWrongPassword
	}
	s.mu.Lock()
	s.failures = 0
	s.mu.Unlock()

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	// Bei jeder Anmeldung abgelaufene Sitzungen aufräumen; die Prüfung je Anfrage schreibt nicht.
	if err := s.DB.DeleteExpiredSessions(s.now()); err != nil {
		return "", err
	}
	if err := s.DB.CreateSession(token, s.now().Add(SessionLifetime)); err != nil {
		return "", err
	}
	return token, nil
}

// Logout beendet die Sitzung.
func (s *Service) Logout(token string) error { return s.DB.DeleteSession(token) }

// Valid prüft, ob die Anfrage eine gültige Sitzung mitbringt.
func (s *Service) Valid(r *http.Request) (bool, error) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return false, nil
	}
	return s.DB.SessionValid(c.Value, s.now())
}

// Middleware lässt nur Anfragen mit gültiger Sitzung durch.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, err := s.Valid(r)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Interner Fehler"})
			return
		}
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Nicht angemeldet"})
			return
		}
		w.Header().Del("Content-Type")
		next.ServeHTTP(w, r)
	})
}
