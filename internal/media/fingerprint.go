package media

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
)

const fingerprintChunk = 64 * 1024

// Fingerprint liefert "<Größe>-<hex>" aus SHA-256 über die ersten und letzten
// 64 KiB der Datei (bei Dateien bis 128 KiB über den ganzen Inhalt).
// Die Datei wird nur gelesen.
func Fingerprint(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("Datei öffnen: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("Datei untersuchen: %w", err)
	}
	size := st.Size()
	h := sha256.New()
	if size <= 2*fingerprintChunk {
		if _, err := io.Copy(h, f); err != nil {
			return "", fmt.Errorf("Datei lesen: %w", err)
		}
	} else {
		if _, err := io.CopyN(h, f, fingerprintChunk); err != nil {
			return "", fmt.Errorf("Dateianfang lesen: %w", err)
		}
		if _, err := f.Seek(size-fingerprintChunk, io.SeekStart); err != nil {
			return "", fmt.Errorf("Dateiende suchen: %w", err)
		}
		if _, err := io.CopyN(h, f, fingerprintChunk); err != nil {
			return "", fmt.Errorf("Dateiende lesen: %w", err)
		}
	}
	sum := h.Sum(nil)
	return fmt.Sprintf("%d-%x", size, sum[:16]), nil
}
