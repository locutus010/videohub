package playback

import (
	"strings"
	"testing"

	"github.com/locutus010/videohub/internal/media"
)

func idx(args []string, s string) int {
	for i, a := range args {
		if a == s {
			return i
		}
	}
	return -1
}

func hasPair(args []string, k, v string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == k && args[i+1] == v {
			return true
		}
	}
	return false
}

func argAfter(t *testing.T, args []string, k string) string {
	t.Helper()
	i := idx(args, k)
	if i < 0 || i+1 >= len(args) {
		t.Fatalf("%s fehlt in %v", k, args)
	}
	return args[i+1]
}

func baseIn(d Decision) CmdInput {
	return CmdInput{FFmpeg: "ffmpeg", Src: "/m/a.mkv", OutDir: "/tmp/o",
		Info: media.Info{Width: 1920, Height: 1080, VideoCodec: "h264", AudioCodec: "aac"},
		D:    d, Starts: []float64{0, 6, 12, 18, 24}}
}

func TestArgsRemux(t *testing.T) {
	in := baseIn(Decision{Mode: ModeRemux, CopyAudio: true})
	a := mustArgs(t, in)
	if !hasPair(a, "-c:v", "copy") || !hasPair(a, "-c:a", "copy") {
		t.Fatalf("copy erwartet: %v", a)
	}
	if argAfter(t, a, "-segment_times") != "5.900,11.900,17.900,23.900" {
		t.Fatalf("segment_times: %v", a)
	}
	in.D.CopyAudio = false
	in.Info.AudioCodec = "ac3"
	a = mustArgs(t, in)
	if !hasPair(a, "-c:a", "aac") || !hasPair(a, "-ac", "2") {
		t.Fatalf("aac erwartet: %v", a)
	}
	if a[len(a)-1] != "/tmp/o/%d.ts" {
		t.Fatalf("Ausgabe: %v", a[len(a)-1])
	}
}

func TestArgsCPUTranscode4K(t *testing.T) {
	in := baseIn(Decision{Mode: ModeTranscode, Encoder: EncoderCPU, MaxHeight: 1080})
	in.Info.Width, in.Info.Height, in.Info.VideoCodec = 3840, 2160, "hevc"
	a := mustArgs(t, in)
	j := strings.Join(a, " ")
	if !hasPair(a, "-c:v", "libx264") || !strings.Contains(j, "scale=-2:1080") {
		t.Fatalf("%v", a)
	}
	if strings.Contains(j, "cuda") || strings.Contains(j, "nvenc") {
		t.Fatalf("GPU-Bezug in CPU-Befehl: %v", a)
	}
	if argAfter(t, a, "-force_key_frames") != "6.000,12.000,18.000,24.000" {
		t.Fatalf("force_key_frames: %v", a)
	}
}

func TestArgsCPUFilters(t *testing.T) {
	in := baseIn(Decision{Mode: ModeTranscode, Encoder: EncoderCPU, Tonemap: true})
	in.Info.Interlaced = true
	vf := argAfter(t, mustArgs(t, in), "-vf")
	if !strings.HasPrefix(vf, "bwdif,") || !strings.Contains(vf, media.CPUTonemapFilter) {
		t.Fatalf("vf: %s", vf)
	}
}

func TestArgsGPU(t *testing.T) {
	in := baseIn(Decision{Mode: ModeTranscode, Encoder: EncoderGPU})
	a := mustArgs(t, in)
	if !hasPair(a, "-c:v", "h264_nvenc") || !hasPair(a, "-hwaccel", "cuda") || !hasPair(a, "-hwaccel_output_format", "cuda") {
		t.Fatalf("%v", a)
	}
	if !strings.Contains(argAfter(t, a, "-vf"), "scale_cuda=format=yuv420p") {
		t.Fatalf("%v", a)
	}
	in.D.Tonemap = true
	if !strings.Contains(argAfter(t, mustArgs(t, in), "-vf"), "tonemap_cuda") {
		t.Fatalf("tonemap_cuda fehlt")
	}
}

func TestArgsSeekFrom(t *testing.T) {
	in := baseIn(Decision{Mode: ModeRemux})
	in.From = 3
	a := mustArgs(t, in)
	ss, i := idx(a, "-ss"), idx(a, "-i")
	if ss < 0 || ss > i || a[ss+1] != "18.000" {
		t.Fatalf("-ss: %v", a)
	}
	if argAfter(t, a, "-segment_start_number") != "3" || argAfter(t, a, "-segment_times") != "5.900" {
		t.Fatalf("%v", a)
	}
}

func TestArgsSpecialPath(t *testing.T) {
	in := baseIn(Decision{Mode: ModeRemux})
	in.Src = "a b#1 & 'x'.mkv"
	a := mustArgs(t, in)
	if argAfter(t, a, "-i") != in.Src {
		t.Fatalf("%v", a)
	}
}

func mustArgs(t *testing.T, in CmdInput) []string {
	t.Helper()
	a, err := BuildArgs(in)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestArgsFromOutOfRange(t *testing.T) {
	in := baseIn(Decision{Mode: ModeRemux})
	for _, from := range []int{-1, 5} {
		in.From = from
		if _, err := BuildArgs(in); err == nil {
			t.Errorf("From=%d: Fehler erwartet", from)
		}
	}
	in.Starts = nil
	in.From = 0
	if _, err := BuildArgs(in); err == nil {
		t.Error("leerer Plan: Fehler erwartet")
	}
}
