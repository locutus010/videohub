// Package preview erzeugt Vorschaubild, Hover-Vorschau und Spul-Leiste
// (ausschließlich auf dem Prozessor).
package preview

import (
	"fmt"
	"math"
	"strings"
)

// Clip ist ein Ausschnitt der Hover-Vorschau (Sekunden).
type Clip struct{ Start, Length float64 }

// HoverClips verteilt bis zu 20 Ausschnitte à 0,75 s gleichmäßig über die Laufzeit.
func HoverClips(duration float64) []Clip {
	if duration <= 0 {
		return nil
	}
	n := int(math.Floor(duration / 3))
	if n < 1 {
		n = 1
	}
	if n > 20 {
		n = 20
	}
	length := math.Min(0.75, duration/float64(n))
	clips := make([]Clip, n)
	for i := range clips {
		start := (float64(i)+0.5)*duration/float64(n) - length/2
		start = math.Max(0, math.Min(start, duration-length))
		clips[i] = Clip{Start: start, Length: length}
	}
	return clips
}

// SpritePlan beschreibt das Kachelraster der Spul-Leiste.
type SpritePlan struct {
	Interval                           float64
	Count, Columns, Rows, TileW, TileH int
}

// PlanSprite berechnet Intervall und Raster für die Spul-Leiste.
func PlanSprite(duration float64, width, height int) SpritePlan {
	p := SpritePlan{Columns: 10, TileW: 160, TileH: 90}
	p.Interval = math.Max(10, duration/200)
	p.Count = int(math.Ceil(duration / p.Interval))
	if p.Count < 1 {
		p.Count = 1
	}
	p.Rows = (p.Count + p.Columns - 1) / p.Columns
	if width > 0 && height > 0 {
		h := int(math.Round(float64(p.TileW) * float64(height) / float64(width)))
		h -= h % 2
		if h >= 2 {
			p.TileH = h
		}
	}
	return p
}

func vttTime(s float64) string {
	ms := int64(math.Round(s * 1000))
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// SpriteVTT erzeugt die WebVTT-Datei, die jede Zeitspanne einer Kachel zuordnet.
func SpriteVTT(p SpritePlan, duration float64, imageURL string) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for i := 0; i < p.Count; i++ {
		start := float64(i) * p.Interval
		end := math.Min(start+p.Interval, duration)
		if i == p.Count-1 {
			end = duration
		}
		x, y := (i%p.Columns)*p.TileW, (i/p.Columns)*p.TileH
		fmt.Fprintf(&b, "%s --> %s\n%s#xywh=%d,%d,%d,%d\n\n", vttTime(start), vttTime(end), imageURL, x, y, p.TileW, p.TileH)
	}
	return b.String()
}
