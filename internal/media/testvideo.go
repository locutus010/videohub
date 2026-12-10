package media

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestVideoOpts steuert MakeTestVideo. Nullwerte ergeben ein 2 s langes
// 320x180-H.264-Video ohne Ton; Container leer = Endung aus dem Dateinamen.
type TestVideoOpts struct {
	Seconds       float64
	Width, Height int
	VideoCodec    string // ffmpeg-Encoder oder Codecname ("h264", "hevc", "mpeg2video", "libx264" …)
	Container     string // ffmpeg-Format für -f, leer = aus der Endung
	Audio         bool
	HDR           bool // 10-Bit-HEVC mit PQ/BT.2020
}

// MakeTestVideo erzeugt mit testsrc2 (und sine bei Audio) ein Testvideo in dir.
// Nur für Tests: überspringt den Test, wenn ffmpeg (bei HDR: libx265) fehlt.
func MakeTestVideo(t testing.TB, ffmpeg, dir, name string, opts TestVideoOpts) string {
	t.Helper()
	if _, err := exec.LookPath(ffmpeg); err != nil {
		t.Skipf("ffmpeg nicht verfügbar: %v", err)
	}
	if opts.HDR && !hasEncoder(ffmpeg, "libx265") {
		t.Skip("libx265 nicht verfügbar")
	}
	if opts.Seconds <= 0 {
		opts.Seconds = 2
	}
	if opts.Width <= 0 {
		opts.Width = 320
	}
	if opts.Height <= 0 {
		opts.Height = 180
	}
	secs := strconv.FormatFloat(opts.Seconds, 'f', -1, 64)
	path := filepath.Join(dir, name)

	args := []string{"-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=s=" + strconv.Itoa(opts.Width) + "x" + strconv.Itoa(opts.Height) + ":r=25:d=" + secs}
	if opts.Audio {
		args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:d="+secs)
	}
	codec := opts.VideoCodec
	switch {
	case opts.HDR:
		args = append(args, "-c:v", "libx265", "-pix_fmt", "yuv420p10le",
			// Nur über das x265-VUI: bei Jellyfin-ffmpeg 8 überschreiben die ffmpeg-Optionen
			// -color_trc & Co. die x265-Werte mit "unbekannt", die Datei trüge keine HDR-Kennung.
			"-x265-params", "log-level=error:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc")
	case codec == "" || codec == "h264" || codec == "libx264":
		args = append(args, "-c:v", "libx264", "-pix_fmt", "yuv420p")
	case codec == "hevc" || codec == "libx265":
		args = append(args, "-c:v", "libx265", "-pix_fmt", "yuv420p", "-x265-params", "log-level=error")
	default:
		args = append(args, "-c:v", codec)
	}
	if opts.Audio {
		ac := "aac"
		if codec == "mpeg2video" {
			ac = "mp2"
		}
		args = append(args, "-c:a", ac, "-shortest")
	}
	if opts.Container != "" {
		args = append(args, "-f", opts.Container)
	}
	args = append(args, path)

	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("Testvideo %s konnte nicht erzeugt werden: %v\n%s", name, err, out)
	}
	return path
}

func hasEncoder(ffmpeg, encoder string) bool {
	out, err := exec.Command(ffmpeg, "-hide_banner", "-encoders").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[1] == encoder {
			return true
		}
	}
	return false
}
