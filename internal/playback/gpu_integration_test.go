//go:build gpu

package playback

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/locutus010/videohub/internal/media"
)

func gpuFFmpeg(t *testing.T) string {
	t.Helper()
	ff := os.Getenv("VH_FFMPEG")
	if ff == "" {
		if p := "/usr/lib/jellyfin-ffmpeg/ffmpeg"; fileExists(p) {
			ff = p
		} else {
			ff = "ffmpeg"
		}
	}
	if _, err := exec.LookPath(ff); err != nil {
		t.Skipf("ffmpeg nicht verfügbar: %v", err)
	}
	if ok, reason := DetectGPU(context.Background(), ff, "auto"); !ok {
		t.Skipf("keine nutzbare GPU: %s", reason)
	}
	return ff
}

// gpuFFprobe liefert ffprobe passend zu gpuFFmpeg: VH_FFPROBE, sonst Jellyfin-ffprobe, sonst PATH.
func gpuFFprobe() string {
	if fp := os.Getenv("VH_FFPROBE"); fp != "" {
		return fp
	}
	if p := "/usr/lib/jellyfin-ffmpeg/ffprobe"; fileExists(p) {
		return p
	}
	return "ffprobe"
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func hasFilter(t *testing.T, ff, name string) bool {
	t.Helper()
	out, err := exec.Command(ff, "-hide_banner", "-filters").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(out), "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[1] == name {
			return true
		}
	}
	return false
}

// make4KHEVC erzeugt ein 8 s langes 4K-HEVC-Video mit Schlüsselbild alle 2 s.
func make4KHEVC(t *testing.T, ff, pixFmt string, hdr bool) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "4k.mkv")
	// HDR-Kennung über das x265-VUI; -color_trc & Co. würden sie bei neuem ffmpeg überschreiben.
	x265 := "scenecut=0:log-level=error"
	if hdr {
		x265 += ":colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc"
	}
	args := []string{"-v", "error", "-nostdin", "-y", "-f", "lavfi", "-i", "testsrc2=s=3840x2160:r=10:d=8",
		"-f", "lavfi", "-i", "sine=frequency=440:d=8", "-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", pixFmt,
		"-g", "20", "-keyint_min", "20", "-x265-params", x265, "-c:a", "aac", "-shortest"}
	if out, err := exec.Command(ff, append(args, p)...).CombinedOutput(); err != nil {
		t.Fatalf("Testvideo: %v\n%s", err, out)
	}
	return p
}

func gpuSegmentRun(t *testing.T, ff, src string, info media.Info, d Decision) string {
	t.Helper()
	kf, err := Keyframes(context.Background(), gpuFFprobe(), src)
	if err != nil || len(kf) < 3 {
		t.Fatalf("Keyframes: %v %v", kf, err)
	}
	starts := PlanSegments(8, kf, SegmentTarget)
	dir := t.TempDir()
	runSegments(t, CmdInput{FFmpeg: ff, Src: src, OutDir: dir, Info: info, D: d, Starts: starts, From: 0})
	return filepath.Join(dir, "0.ts")
}

func probeVideo(t *testing.T, path string) (codec, trc string) {
	t.Helper()
	out, err := exec.Command(gpuFFprobe(), "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=codec_name,color_transfer", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Split(strings.TrimSpace(string(out)), ",")
	codec = f[0]
	if len(f) > 1 {
		trc = f[1]
	}
	return
}

// Prüft die GPU-Argumentliste (NVDEC, scale_cuda, NVENC) ohne Tonemapping.
func TestGPUTranscode4KHEVCSDR(t *testing.T) {
	ff := gpuFFmpeg(t)
	for _, pix := range []string{"yuv420p", "yuv420p10le"} {
		t.Run(pix, func(t *testing.T) {
			src := make4KHEVC(t, ff, pix, false)
			info := media.Info{Duration: 8, Width: 3840, Height: 2160, VideoCodec: "hevc", AudioCodec: "aac", PixFmt: pix}
			seg := gpuSegmentRun(t, ff, src, info, Decision{Mode: ModeTranscode, Encoder: EncoderGPU, CopyAudio: true})
			if codec, _ := probeVideo(t, seg); codec != "h264" {
				t.Fatalf("Codec %q, erwartet h264", codec)
			}
		})
	}
}

func TestGPUTranscode4KHEVCHDR(t *testing.T) {
	ff := gpuFFmpeg(t)
	if !hasFilter(t, ff, "tonemap_cuda") {
		t.Skip("ffmpeg ohne tonemap_cuda (Jellyfin-ffmpeg nötig)")
	}
	src := make4KHEVC(t, ff, "yuv420p10le", true)
	info := media.Info{Duration: 8, Width: 3840, Height: 2160, VideoCodec: "hevc", AudioCodec: "aac",
		PixFmt: "yuv420p10le", ColorTransfer: "smpte2084", ColorPrimaries: "bt2020"}
	seg := gpuSegmentRun(t, ff, src, info, Decision{Mode: ModeTranscode, Encoder: EncoderGPU, Tonemap: true, CopyAudio: true})
	codec, trc := probeVideo(t, seg)
	if codec != "h264" || trc == "smpte2084" {
		t.Fatalf("Codec %q, color_transfer %q", codec, trc)
	}
}
