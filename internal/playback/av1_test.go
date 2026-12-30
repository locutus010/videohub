package playback

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// makeAV1Video erzeugt ein 40-s-AV1-Video mit Schlüsselbildern alle gop Sekunden; das Bild
// beginnt offset Sekunden nach dem Ton.
func makeAV1Video(t *testing.T, name, audio string, gop int, offset float64) string {
	t.Helper()
	enc, err := exec.Command("ffmpeg", "-hide_banner", "-encoders").Output()
	if err != nil || !strings.Contains(string(enc), "libsvtav1") {
		t.Skip("ffmpeg mit libsvtav1 nicht verfügbar")
	}
	dir := t.TempDir()
	base, out := filepath.Join(dir, "basis"+filepath.Ext(name)), filepath.Join(dir, name)
	for _, args := range [][]string{
		{"-f", "lavfi", "-i", "testsrc2=s=320x180:r=25:d=40", "-f", "lavfi", "-i", "sine=frequency=440:d=40",
			"-c:v", "libsvtav1", "-preset", "12", "-pix_fmt", "yuv420p", "-g", strconv.Itoa(gop * 25), "-c:a", audio, base},
		{"-itsoffset", strconv.FormatFloat(offset, 'f', 3, 64), "-i", base, "-i", base, "-map", "0:v", "-map", "1:a", "-c", "copy", out},
	} {
		if b, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("Testvideo: %v\n%s", err, b)
		}
	}
	return out
}

// firstPTS setzt Kopf und Segment zusammen und liefert den Zeitstempel des ersten Pakets eines Stroms.
func firstPTS(t *testing.T, init, seg, stream string) float64 {
	t.Helper()
	a, err := os.ReadFile(init)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(seg)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "x.mp4")
	if err := os.WriteFile(p, append(a, b...), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", stream, "-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", p).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", seg, err)
	}
	pts, flags, _ := strings.Cut(strings.SplitN(string(out), "\n", 2)[0], ",")
	v, err := strconv.ParseFloat(pts, 64)
	if err != nil {
		t.Fatalf("%s: keine Pakete im Strom %s: %q", seg, stream, out)
	}
	if !strings.Contains(flags, "K") {
		t.Errorf("%s: Strom %s beginnt nicht mit einem Schlüsselbild", seg, stream)
	}
	return v
}

func TestAV1RemuxSegments(t *testing.T) {
	for _, tc := range []struct {
		name, audio string
		copyAudio   bool
		offset      float64
	}{
		{"opus a b#1 & 'x'.mkv", "libopus", false, 0},
		{"aac.mp4", "aac", true, 0}, // Tonspur mit Vorlauf vor 0
		{"spaet.mkv", "aac", true, 0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			src := makeAV1Video(t, tc.name, tc.audio, 3, tc.offset)
			for _, from := range []int{0, 2} {
				m := newManager(t)
				s, err := m.Start(context.Background(), probed(t, src), src, Decision{Mode: ModeRemux, FMP4: true, CopyAudio: tc.copyAudio})
				if err != nil {
					t.Fatal(err)
				}
				if s.D.Mode != ModeRemux || len(s.Starts) < 5 {
					t.Fatalf("Umverpacken erwartet: %+v %v", s.D, s.Starts)
				}
				init, err := m.Init(s.ID)
				if err != nil {
					t.Fatal(err)
				}
				for n := from; n < len(s.Starts); n++ {
					seg := mustSegment(t, m, s.ID, n)
					want := s.Starts[n]
					if n == 0 { // auch der Ton beginnt erst mit dem Bild, wie bei MPEG-TS
						want = tc.offset
					}
					if got := firstPTS(t, init, seg, "v:0"); math.Abs(got-want) > 0.12 {
						t.Errorf("ab %d: Segment %d beginnt bei %.3f, erwartet %.3f", from, n, got, want)
					}
					// Vorzeichenlos gespeichert: ein Wert vor 0 würde im Player zu einer riesigen Zahl.
					if got := firstPTS(t, init, seg, "a:0"); got < 0 || math.Abs(got-want) > 0.12 {
						t.Errorf("ab %d: Ton in Segment %d beginnt bei %.3f, erwartet %.3f", from, n, got, want)
					}
				}
			}
		})
	}
}

func TestAV1RemuxPlaylist(t *testing.T) {
	src := makeAV1Video(t, "a.mkv", "aac", 3, 0)
	m := newManager(t)
	s, err := m.Start(context.Background(), probed(t, src), src, Decision{Mode: ModeRemux, FMP4: true, CopyAudio: true})
	if err != nil {
		t.Fatal(err)
	}
	pl, err := m.Playlist(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/hls/" + s.ID
	for _, want := range []string{"#EXT-X-VERSION:7\n", fmt.Sprintf("#EXT-X-MAP:URI=\"%s/init.mp4\"\n", base), base + "/0.m4s\n"} {
		if !strings.Contains(pl, want) {
			t.Errorf("fehlt %q in:\n%s", want, pl)
		}
	}
	if m.CPUBusy() {
		t.Error("Umverpacken gilt nicht als Umwandlung auf dem Prozessor")
	}
}

// Liegen Schlüsselbilder zu weit auseinander, müsste der Browser riesige Segmente laden.
func TestAV1SparseKeyframesTranscode(t *testing.T) {
	src := makeAV1Video(t, "a.mkv", "aac", 60, 0)
	m := newManager(t)
	s, err := m.Start(context.Background(), probed(t, src), src, Decision{Mode: ModeRemux, FMP4: true, CopyAudio: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: true}); s.D != want {
		t.Fatalf("Entscheidung %+v, erwartet %+v", s.D, want)
	}
	checkTS(t, mustSegment(t, m, s.ID, 1))
	if _, err := m.Init(s.ID); err != ErrNoSegment {
		t.Errorf("Init bei MPEG-TS: %v, erwartet ErrNoSegment", err)
	}
}
