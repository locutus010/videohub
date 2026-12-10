package playback

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const gpuProbeTimeout = 15 * time.Second

// DetectGPU prüft, ob NVIDIA-Beschleunigung (CUDA + h264_nvenc) nutzbar ist.
// mode "off" schaltet die Erkennung ab. Die Probe ist zeitlich begrenzt, damit ein
// hängender Treiber den Start nicht blockiert. Bei false steht in reason ein kurzer Grund.
func DetectGPU(ctx context.Context, ffmpeg, mode string) (ok bool, reason string) {
	if mode == "off" {
		return false, "abgeschaltet"
	}
	ctx, cancel := context.WithTimeout(ctx, gpuProbeTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-hwaccels").Output()
	if err != nil {
		return false, fmt.Sprintf("ffmpeg nicht ausführbar: %v", err)
	}
	cuda := false
	for _, l := range strings.Fields(string(out)) {
		if l == "cuda" {
			cuda = true
		}
	}
	if !cuda {
		return false, "ffmpeg ohne CUDA-Unterstützung"
	}
	args := []string{"-v", "error", "-nostdin", "-f", "lavfi", "-i", "testsrc2=s=256x144",
		"-t", "1", "-c:v", "h264_nvenc", "-f", "null", "-"}
	if out, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return false, "Test-Kodierung nach 15 s abgebrochen (Zeitüberschreitung)"
		}
		msg := strings.TrimSpace(string(out))
		if i := strings.LastIndex(msg, "\n"); i >= 0 {
			msg = msg[i+1:]
		}
		return false, "NVENC-Test-Kodierung fehlgeschlagen: " + msg
	}
	return true, ""
}
