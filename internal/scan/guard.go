package scan

import "sync"

// FileGuard hält Scan und Papierkorb auseinander: Wer eine Datei verschiebt oder löscht und die
// Datenbank nachzieht, tut beides unter der Sperre und meldet das Video mit Moved. Der Scan
// hält sie nur für kurze Abschnitte, nie während er Dateien untersucht.
type FileGuard struct {
	mu    sync.Mutex
	moved map[int64]bool // seit Beginn des Scans von Videohub selbst bewegt
}

func (g *FileGuard) Lock()   { g.mu.Lock() }
func (g *FileGuard) Unlock() { g.mu.Unlock() }

// Moved vermerkt ein bewegtes Video; nur unter der Sperre aufrufen. Ein laufender Scan kennt
// womöglich noch den alten Pfad und darf es deshalb nicht als fehlend markieren.
func (g *FileGuard) Moved(id int64) {
	if g.moved == nil {
		g.moved = map[int64]bool{}
	}
	g.moved[id] = true
}

func (g *FileGuard) reset() {
	g.mu.Lock()
	g.moved = nil
	g.mu.Unlock()
}
