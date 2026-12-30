package playback

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

// SegmentTarget ist die Ziellänge eines HLS-Segments in Sekunden.
const SegmentTarget = 6.0

// Keyframes liefert Zeitpunkte von Schlüsselbildern des ersten Videostroms, aufsteigend,
// relativ zur Container-Startzeit. Wo der Container einen Index hat (MKV, MP4), springt
// ffprobe etwa alle SegmentTarget/2 Sekunden über den Index und liest nur je ein Paket:
// das liefert nicht alle, aber genügend Schlüsselbilder, ohne die Datei ganz zu lesen.
// Ohne verlässlichen Index (TS, MPG, …) werden alle Pakete durchgegangen.
func Keyframes(ctx context.Context, ffprobe, path string) ([]float64, error) {
	formatOut, err := exec.CommandContext(ctx, ffprobe, "-v", "error",
		"-show_entries", "format=start_time,duration", "-of", "default=nw=1", path).Output()
	if err != nil {
		return nil, fmt.Errorf("Startzeit lesen: %w", err)
	}
	var startTime, duration float64
	for _, line := range strings.Split(string(formatOut), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		f, _ := strconv.ParseFloat(v, 64)
		switch k {
		case "start_time":
			startTime = f
		case "duration":
			duration = f
		}
	}
	// ffmpeg rechnet -ss und Segmentzeiten relativ zur Container-Startzeit.
	// Negative Startzeiten (Audio-Vorlauf) verschiebt ffmpeg nicht, nur positive.
	startTime = math.Max(startTime, 0)
	if kf, ok := sampledKeyframes(ctx, ffprobe, path, startTime, duration); ok {
		return kf, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", path).Output()
	if err != nil {
		return nil, fmt.Errorf("Schlüsselbilder lesen: %w", err)
	}
	return parseKeyframePackets(out, startTime), nil
}

// sampledKeyframes springt über den Container-Index an Punkte im Abstand SegmentTarget/2
// und liest dort je ein Videopaket. ok ist false, wenn ein Sprung nicht auf einem
// Schlüsselbild landete (kein verlässlicher Index) oder ffprobe scheiterte.
func sampledKeyframes(ctx context.Context, ffprobe, path string, startTime, duration float64) ([]float64, bool) {
	if duration <= 0 {
		return nil, false
	}
	var iv strings.Builder
	for t := 0.0; t < duration; t += SegmentTarget / 2 {
		if iv.Len() > 0 {
			iv.WriteByte(',')
		}
		// Positionen sind absolute Zeitstempel; "%+#1" liest ab dort ein Paket.
		iv.WriteString(strconv.FormatFloat(startTime+t, 'f', 3, 64) + "%+#1")
	}
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", "v:0",
		"-read_intervals", iv.String(), "-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", path).Output()
	if err != nil {
		return nil, false
	}
	lines := 0
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" {
			continue
		}
		_, flags, _ := strings.Cut(l, ",")
		if !strings.Contains(flags, "K") {
			return nil, false
		}
		lines++
	}
	if lines == 0 {
		return nil, false
	}
	return parseKeyframePackets(out, startTime), true
}

// parseKeyframePackets liest Zeilen "pts_time,flags" (Dekodierreihenfolge) und liefert die
// Zeitpunkte der Schlüsselbild-Pakete aufsteigend und ohne Doppelte, relativ zu startTime. Liegt ein
// Schlüsselbild vor startTime, zählt das erste davon als 0, die übrigen davor entfallen.
func parseKeyframePackets(out []byte, startTime float64) []float64 {
	var pts []float64
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		ptsField, flags, ok := strings.Cut(strings.TrimSpace(sc.Text()), ",")
		if !ok || !strings.Contains(flags, "K") || ptsField == "N/A" {
			continue
		}
		v, err := strconv.ParseFloat(ptsField, 64)
		if err != nil {
			continue
		}
		pts = append(pts, v)
	}
	sort.Float64s(pts)
	var kf []float64
	for _, v := range pts {
		v -= startTime
		if v < 0 {
			if len(kf) > 0 {
				continue
			}
			v = 0
		}
		if len(kf) > 0 && v <= kf[len(kf)-1] {
			continue
		}
		kf = append(kf, v)
	}
	return kf
}

// PlanSegments liefert die Startzeiten der Segmente. Ohne Schlüsselbilder im festen
// Raster, sonst jeweils am ersten Schlüsselbild ab letztem Start + target. Ein Rest
// unter target/2 am Ende wird dem vorletzten Segment zugeschlagen.
func PlanSegments(duration float64, keyframes []float64, target float64) []float64 {
	starts := []float64{0}
	if keyframes == nil {
		for t := target; t < duration; t += target {
			starts = append(starts, t)
		}
	} else {
		last := 0.0
		for _, k := range keyframes {
			// Vor dem ersten Schlüsselbild gibt es kein Bild: dort lässt sich nicht schneiden.
			if k > keyframes[0] && k >= last+target && k < duration {
				starts = append(starts, k)
				last = k
			}
		}
	}
	if n := len(starts); n > 1 && duration-starts[n-1] < target/2 {
		starts = starts[:n-1]
	}
	return starts
}

// longestSegment ist die Länge des längsten geplanten Segments.
func longestSegment(starts []float64, duration float64) float64 {
	longest := 0.0
	for i, s := range starts {
		end := duration
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		longest = math.Max(longest, end-s)
	}
	return longest
}

// Playlist erzeugt die VOD-Playlist zu den Startzeiten. initURL ist der gemeinsame Kopf
// von fMP4-Segmenten, bei MPEG-TS leer.
func Playlist(starts []float64, duration float64, initURL string, segURL func(i int) string) string {
	durs := make([]float64, len(starts))
	maxDur := longestSegment(starts, duration)
	for i := range starts {
		end := duration
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		durs[i] = end - starts[i]
	}
	var b strings.Builder
	version := 3
	if initURL != "" {
		version = 7
	}
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:%d\n#EXT-X-PLAYLIST-TYPE:VOD\n", version)
	fmt.Fprintf(&b, "#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n", int(math.Ceil(maxDur)))
	if initURL != "" {
		fmt.Fprintf(&b, "#EXT-X-MAP:URI=\"%s\"\n", initURL)
	}
	for i, d := range durs {
		fmt.Fprintf(&b, "#EXTINF:%.3f,\n%s\n", d, segURL(i))
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return b.String()
}
