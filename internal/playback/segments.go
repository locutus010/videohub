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

// Keyframes liefert die Zeitpunkte aller Schlüsselbilder des ersten Videostroms, aufsteigend,
// relativ zur Container-Startzeit.
func Keyframes(ctx context.Context, ffprobe, path string) ([]float64, error) {
	startOut, err := exec.CommandContext(ctx, ffprobe, "-v", "error",
		"-show_entries", "format=start_time", "-of", "csv=p=0", path).Output()
	if err != nil {
		return nil, fmt.Errorf("Startzeit lesen: %w", err)
	}
	// ffmpeg rechnet -ss und Segmentzeiten relativ zur Container-Startzeit.
	// Negative Startzeiten (Audio-Vorlauf) verschiebt ffmpeg nicht, nur positive.
	startTime, _ := strconv.ParseFloat(strings.TrimSpace(string(startOut)), 64)
	startTime = math.Max(startTime, 0)
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", "v:0",
		"-skip_frame", "nokey", "-show_entries", "frame=pts_time", "-of", "csv=p=0", path).Output()
	if err != nil {
		return nil, fmt.Errorf("Schlüsselbilder lesen: %w", err)
	}
	var kf []float64
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.TrimSuffix(strings.TrimSpace(sc.Text()), ",")
		if f == "" || f == "N/A" {
			continue
		}
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			continue
		}
		v -= startTime
		if v < 0 {
			if len(kf) > 0 {
				continue
			}
			v = 0
		}
		kf = append(kf, v)
	}
	sort.Float64s(kf)
	return kf, nil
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
			if k >= last+target && k < duration {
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

// Playlist erzeugt die VOD-Playlist zu den Startzeiten.
func Playlist(starts []float64, duration float64, segURL func(i int) string) string {
	durs := make([]float64, len(starts))
	maxDur := 0.0
	for i := range starts {
		end := duration
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		durs[i] = end - starts[i]
		maxDur = math.Max(maxDur, durs[i])
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-PLAYLIST-TYPE:VOD\n")
	fmt.Fprintf(&b, "#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n", int(math.Ceil(maxDur)))
	for i, d := range durs {
		fmt.Fprintf(&b, "#EXTINF:%.3f,\n%s\n", d, segURL(i))
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return b.String()
}
