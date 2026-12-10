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

	"github.com/locutus010/videohub/internal/media"
)

// makeGOPVideo erzeugt ein 30-s-MKV mit Schlüsselbild alle 2 s (H.264 + AAC).
func makeGOPVideo(t *testing.T, dir string, kind string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg nicht verfügbar")
	}
	p := filepath.Join(dir, "a b#1 & 'x'.mkv")
	var extra []string
	if kind == "mpg" { // MPEG-PS mit Startzeit ≠ 0 und Audio-Startversatz zum Video
		p = filepath.Join(dir, "a b#1 & 'x'.mpg")
		args := []string{"-v", "error", "-y",
			"-f", "lavfi", "-i", "testsrc2=s=320x180:r=25:d=30", "-f", "lavfi", "-i", "sine=frequency=440:d=30",
			"-c:v", "mpeg2video", "-g", "12", "-c:a", "mp2", "-shortest", "-output_ts_offset", "1.4", "-f", "mpeg", p}
		if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
			t.Fatalf("Testvideo: %v\n%s", err, out)
		}
		return p
	}
	if kind == "ts" { // MPEG-TS mit Container-Startzeit ≠ 0 (wie Rundfunk-Mitschnitte)
		p = filepath.Join(dir, "a b#1 & 'x'.ts")
		extra = []string{"-output_ts_offset", "1.4", "-f", "mpegts"}
	}
	args := append([]string{"-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=s=320x180:r=25:d=30",
		"-f", "lavfi", "-i", "sine=frequency=440:d=30",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "50", "-keyint_min", "50", "-sc_threshold", "0",
		"-c:a", "aac", "-shortest"}, extra...)
	out, err := exec.Command("ffmpeg", append(args, p)...).CombinedOutput()
	if err != nil {
		t.Fatalf("Testvideo: %v\n%s", err, out)
	}
	return p
}

func videoStart(t *testing.T, path string) float64 {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=pts_time", "-of", "csv=p=0", "-read_intervals", "%+#1", path).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	f := strings.Fields(string(out))
	if len(f) == 0 {
		t.Fatalf("keine Pakete in %s", path)
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(f[0], ","), 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func runSegments(t *testing.T, in CmdInput) {
	t.Helper()
	args := mustArgs(t, in)
	if out, err := exec.Command(in.FFmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s\n%v", err, out, args)
	}
}

func checkSegments(t *testing.T, dir string, starts []float64, from int) {
	t.Helper()
	for i := from; i < len(starts); i++ {
		p := filepath.Join(dir, fmt.Sprintf("%d.ts", i))
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("Segment %d fehlt", i)
		}
		if got := videoStart(t, p); math.Abs(got-starts[i]) > 0.1 {
			t.Errorf("Segment %d beginnt bei %.3f, erwartet %.3f", i, got, starts[i])
		}
	}
	if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("%d.ts", len(starts)))); err == nil {
		t.Errorf("zu viele Segmente")
	}
}

func segmentCase(t *testing.T, d Decision, kind string) {
	t.Helper()
	src := makeGOPVideo(t, t.TempDir(), kind)
	kf, err := Keyframes(context.Background(), "ffprobe", src)
	if err != nil || len(kf) < 10 {
		t.Fatalf("Keyframes: %v %v", kf, err)
	}
	starts := PlanSegments(30, kf, SegmentTarget)
	if len(starts) < 4 {
		t.Fatalf("starts: %v", starts)
	}
	info := media.Info{Duration: 30, Width: 320, Height: 180, VideoCodec: "h264", AudioCodec: "aac"}
	if kind == "mpg" {
		info.VideoCodec, info.AudioCodec = "mpeg2video", "mp2"
	}
	for _, from := range []int{0, 2} {
		dir := t.TempDir()
		runSegments(t, CmdInput{FFmpeg: "ffmpeg", Src: src, OutDir: dir, Info: info, D: d, Starts: starts, From: from})
		checkSegments(t, dir, starts, from)
	}
}

func TestRemuxPlaysBack(t *testing.T) {
	segmentCase(t, Decision{Mode: ModeRemux, CopyAudio: true}, "mkv")
}

func TestCPUTranscodeSegments(t *testing.T) {
	segmentCase(t, Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: true}, "mkv")
}

func TestRemuxStartOffsetSource(t *testing.T) {
	segmentCase(t, Decision{Mode: ModeRemux, CopyAudio: true}, "ts")
}

func TestCPUTranscodeStartOffsetSource(t *testing.T) {
	segmentCase(t, Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: true}, "ts")
}

func TestCPUTranscodeMPGStartOffsetSource(t *testing.T) {
	segmentCase(t, Decision{Mode: ModeTranscode, Encoder: EncoderCPU}, "mpg")
}
