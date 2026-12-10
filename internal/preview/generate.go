package preview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/locutus010/videohub/internal/media"
)

// Maker erzeugt alle Vorschaudateien eines Videos in outDir.
type Maker interface {
	Generate(ctx context.Context, src string, info media.Info, outDir string) error
}

// Generator erzeugt Vorschauen mit ffmpeg (nur Prozessor, keine Shell).
type Generator struct {
	FFmpeg string
	// FFprobe prüft erzeugte Ausschnitte; leer = "ffprobe" neben FFmpeg bzw. im PATH.
	FFprobe string
	Threads int
	// Nice > 0 startet ffmpeg über `nice -n <Nice>` (niedrige Priorität, damit das
	// Abspielen nicht ausgebremst wird). Weiterhin Argumentliste, keine Shell.
	Nice int
}

var _ Maker = Generator{}

// buildArgs setzt die Threads als Eingabe-Option (Decoder), als Ausgabe-Option
// (Encoder) und per -filter_threads (Filtergraph). Das letzte Argument ist
// immer der Ausgabepfad.
func (g Generator) buildArgs(args ...string) []string {
	n := strconv.Itoa(max(g.Threads, 1))
	full := []string{"-nostdin", "-hide_banner", "-v", "error", "-y", "-filter_threads", n, "-threads", n}
	full = append(full, args[:len(args)-1]...)
	return append(full, "-threads", n, args[len(args)-1])
}

// command baut den ffmpeg-Aufruf, bei Nice > 0 mit `nice -n` davor.
func (g Generator) command(ctx context.Context, args ...string) *exec.Cmd {
	full := g.buildArgs(args...)
	if _, err := exec.LookPath("nice"); g.Nice > 0 && err == nil {
		return exec.CommandContext(ctx, "nice", append([]string{"-n", strconv.Itoa(g.Nice), g.FFmpeg}, full...)...)
	}
	return exec.CommandContext(ctx, g.FFmpeg, full...)
}

func (g Generator) ffprobe() string {
	if g.FFprobe != "" {
		return g.FFprobe
	}
	if dir := filepath.Dir(g.FFmpeg); dir != "." {
		return filepath.Join(dir, "ffprobe")
	}
	return "ffprobe"
}

func (g Generator) run(ctx context.Context, args ...string) error {
	cmd := g.command(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("ffmpeg fehlgeschlagen: %s", msg)
	}
	return nil
}

// chain baut die Filterkette: ggf. entflechten, verkleinern, bei HDR danach tonemappen.
func chain(info media.Info, scale string) string {
	var f []string
	if info.Interlaced {
		f = append(f, "bwdif")
	}
	f = append(f, scale)
	if info.HDR != media.HDRNone {
		f = append(f, media.CPUTonemapFilter)
	}
	return strings.Join(f, ",")
}

func sec(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

// Generate schreibt thumb.jpg, hover.mp4, sprite.jpg und sprite.vtt nach outDir.
// Alles entsteht zuerst in outDir/.tmp-*, erst am Ende wird umbenannt.
func (g Generator) Generate(ctx context.Context, src string, info media.Info, outDir string) (err error) {
	if info.Duration <= 0 {
		return errors.New("Laufzeit unbekannt, keine Vorschau möglich")
	}
	// Bilder und Ausschnitte nur aus dem Bereich der Videospur wählen.
	info.Duration = info.PreviewDuration()
	if stale, _ := filepath.Glob(filepath.Join(outDir, ".tmp-*")); len(stale) > 0 {
		for _, d := range stale {
			os.RemoveAll(d) // Reste eines abgebrochenen Laufs
		}
	}
	_, statErr := os.Stat(outDir)
	created := os.IsNotExist(statErr)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("Vorschauordner anlegen: %w", err)
	}
	tmp, err := os.MkdirTemp(outDir, ".tmp-")
	if err != nil {
		return fmt.Errorf("Zwischenordner anlegen: %w", err)
	}
	defer func() {
		os.RemoveAll(tmp)
		if err != nil && created {
			os.Remove(outDir) // gelingt nur, wenn leer
		}
	}()

	if err = g.thumb(ctx, src, info, filepath.Join(tmp, "thumb.jpg")); err != nil {
		return fmt.Errorf("Vorschaubild: %w", err)
	}
	if err = g.hover(ctx, src, info, tmp); err != nil {
		return fmt.Errorf("Hover-Vorschau: %w", err)
	}
	if err = g.sprite(ctx, src, info, tmp); err != nil {
		return fmt.Errorf("Spul-Leiste: %w", err)
	}
	for _, n := range []string{"hover.mp4", "sprite.jpg", "sprite.vtt", "thumb.jpg"} {
		if err = os.Rename(filepath.Join(tmp, n), filepath.Join(outDir, n)); err != nil {
			return fmt.Errorf("Datei %s übernehmen: %w", n, err)
		}
	}
	return nil
}

func (g Generator) thumb(ctx context.Context, src string, info media.Info, dst string) error {
	return g.frame(ctx, src, info, info.Duration*0.2, chain(info, "scale=480:-2"), "3", dst)
}

// frame schreibt das Einzelbild bei t (Sekunden). Ein Suchen hinter das letzte
// Bild lässt ffmpeg mit Exitcode 0 und ohne Ausgabe enden (bei kurzen Videos
// oder Zeitstempeln knapp vor dem Ende). Deshalb wird t vom Ende ferngehalten
// und bei fehlender Ausgabedatei früher (zuletzt am Anfang) erneut versucht.
func (g Generator) frame(ctx context.Context, src string, info media.Info, t float64, vf, quality, dst string) error {
	latest := math.Max(0, info.Duration-math.Min(0.5, info.Duration/2))
	t = math.Max(0, math.Min(t, latest))
	// Die 0 ist die letzte Rückfalloption: ein ungenaues Bild vom Anfang ist besser als keine Kachel.
	// Neuere ffmpeg-Versionen (Jellyfin-ffmpeg 8) melden den Fall "hinter dem Ende" als
	// Fehler statt mit leerer Ausgabe; auch dann wird früher erneut versucht.
	var lastErr error
	tries := []float64{t, math.Max(0, t-1), 0}
	for i, at := range tries {
		if i > 0 && at >= tries[i-1] {
			continue
		}
		os.Remove(dst)
		err := g.run(ctx, "-ss", sec(at), "-i", src, "-an", "-sn", "-frames:v", "1", "-vf", vf, "-q:v", quality, dst)
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			lastErr = err
			continue
		}
		if st, statErr := os.Stat(dst); statErr == nil && st.Size() > 0 {
			return nil
		}
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("ffmpeg lieferte kein Bild (Laufzeit %.3f s)", info.Duration)
}

func (g Generator) hover(ctx context.Context, src string, info media.Info, tmp string) error {
	var list strings.Builder
	var lastErr error
	for i, c := range HoverClips(info.Duration) {
		name := fmt.Sprintf("clip%02d.mp4", i)
		dst := filepath.Join(tmp, name)
		ok := false
		// Liefert ein Ausschnitt nichts (Start hinter dem Ende der Videospur),
		// wird er weiter vorn erneut versucht und sonst ausgelassen.
		for _, start := range []float64{c.Start, math.Max(0, c.Start-1)} {
			os.Remove(dst)
			err := g.run(ctx, "-ss", sec(start), "-i", src, "-t", sec(c.Length), "-an", "-sn",
				"-vf", chain(info, "scale=320:-2")+",format=yuv420p",
				"-c:v", "libx264", "-preset", "veryfast", "-crf", "28", dst)
			if err != nil {
				if ctx.Err() != nil {
					return err
				}
				lastErr = err
				continue
			}
			// ffmpeg schreibt bei Start hinter dem Ende eine Datei ohne Spur und endet mit Exitcode 0.
			if _, perr := media.Probe(ctx, g.ffprobe(), dst); perr == nil {
				ok = true
				break
			}
			lastErr = errors.New("ffmpeg lieferte keinen Ausschnitt")
		}
		if ok {
			list.WriteString("file '" + name + "'\n")
		}
	}
	if list.Len() == 0 {
		if lastErr == nil {
			lastErr = errors.New("keine Ausschnitte")
		}
		return lastErr
	}
	listPath := filepath.Join(tmp, "clips.txt")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o644); err != nil {
		return err
	}
	return g.run(ctx, "-f", "concat", "-safe", "0", "-i", listPath, "-c", "copy",
		"-movflags", "+faststart", filepath.Join(tmp, "hover.mp4"))
}

func (g Generator) sprite(ctx context.Context, src string, info media.Info, tmp string) error {
	p := PlanSprite(info.Duration, info.Width, info.Height)
	scale := fmt.Sprintf("scale=%d:%d", p.TileW, p.TileH)
	for i := 0; i < p.Count; i++ {
		t := float64(i)*p.Interval + p.Interval/2
		err := g.frame(ctx, src, info, t, chain(info, scale), "5", filepath.Join(tmp, fmt.Sprintf("tile%04d.jpg", i)))
		if err != nil {
			return err
		}
	}
	err := g.run(ctx, "-framerate", "1", "-start_number", "0", "-i", filepath.Join(tmp, "tile%04d.jpg"),
		"-vf", fmt.Sprintf("tile=%dx%d", p.Columns, p.Rows), "-frames:v", "1", "-q:v", "5", filepath.Join(tmp, "sprite.jpg"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tmp, "sprite.vtt"), []byte(SpriteVTT(p, info.Duration, "sprite.jpg")), 0o644)
}
