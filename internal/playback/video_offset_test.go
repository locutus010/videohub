package playback

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// makeOffsetVideo erzeugt ein 40-s-MKV mit unregelmäßigen Schlüsselbildern, dessen Bild
// offset Sekunden nach dem Ton (und damit nach der Container-Startzeit) beginnt.
func makeOffsetVideo(t *testing.T, offset float64) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg nicht verfügbar")
	}
	dir := t.TempDir()
	base, out := filepath.Join(dir, "basis.mkv"), filepath.Join(dir, "versatz.mkv")
	for _, args := range [][]string{
		{"-f", "lavfi", "-i", "testsrc2=s=320x180:r=25:d=40", "-f", "lavfi", "-i", "sine=frequency=440:d=40",
			"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-bf", "3", "-g", "250", "-sc_threshold", "0",
			// 6.4/7 und 19.6/20: dicht beieinander, damit ein zu früher Schnitt auffällt.
			"-force_key_frames", "2,6.4,7,13,15,19.6,20,26,28,33", "-c:a", "aac", base},
		{"-itsoffset", strconv.FormatFloat(offset, 'f', 3, 64), "-i", base, "-i", base,
			"-map", "0:v", "-map", "1:a", "-c", "copy", out},
	} {
		if b, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("Testvideo: %v\n%s", err, b)
		}
	}
	return out
}

// TestSegmentsMatchPlanWhenVideoStartsLate: Segment n muss auch dann an der Stelle aus der
// Playlist beginnen, wenn das Bild später als der Ton einsetzt.
func TestSegmentsMatchPlanWhenVideoStartsLate(t *testing.T) {
	remux := Decision{Mode: ModeRemux, CopyAudio: true}
	for _, offset := range []float64{0, 0.05, 0.15, 0.25, 0.5, 7} {
		for _, d := range []Decision{remux, cpuTranscode} {
			t.Run(fmt.Sprintf("%s/%.2f", d.Mode, offset), func(t *testing.T) {
				t.Parallel()
				src := makeOffsetVideo(t, offset)
				for _, from := range []int{0, 2} {
					m := newManager(t) // eigene Sitzung: ffmpeg startet mit der ersten Anfrage ab from
					s, err := m.Start(context.Background(), probed(t, src), src, d)
					if err != nil {
						t.Fatal(err)
					}
					if len(s.Starts) < 5 {
						t.Fatalf("zu wenige Segmente geplant: %v", s.Starts)
					}
					for n := from; n < len(s.Starts); n++ {
						want := s.Starts[n]
						if n == 0 && d.Mode == ModeRemux { // beim Umwandeln füllt ffmpeg den Anfang mit Bildern auf
							want = offset
						}
						if got := videoStart(t, mustSegment(t, m, s.ID, n)); math.Abs(got-want) > 0.12 {
							t.Errorf("ab %d: Segment %d beginnt bei %.3f, erwartet %.3f", from, n, got, want)
						}
					}
				}
			})
		}
	}
}
