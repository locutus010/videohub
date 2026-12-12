package playback

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loggingFFprobe ruft das echte ffprobe auf und schreibt jede Argumentliste in log.
func loggingFFprobe(t *testing.T) (ffprobe, log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "aufrufe.log")
	ffprobe = filepath.Join(dir, "ffprobe")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\nexec ffprobe \"$@\"\n"
	if err := os.WriteFile(ffprobe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return ffprobe, log
}

// fullScans zählt Aufrufe, die alle Pakete der Datei lesen.
func fullScans(t *testing.T, log string) int {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, "packet=") && !strings.Contains(l, "-read_intervals") {
			n++
		}
	}
	return n
}

func TestKeyframesUseIndexWithoutFullScan(t *testing.T) {
	src := makeGOPVideo(t, t.TempDir(), "mkv") // 30 s, Schlüsselbild alle 2 s
	ffprobe, log := loggingFFprobe(t)
	kf, err := Keyframes(context.Background(), ffprobe, src)
	if err != nil {
		t.Fatal(err)
	}
	if n := fullScans(t, log); n != 0 {
		t.Fatalf("%d vollständige Paket-Durchläufe, erwartet keiner", n)
	}
	all := map[float64]bool{}
	for k := 0; k < 30; k += 2 {
		all[float64(k)] = true
	}
	if len(kf) == 0 || kf[0] != 0 {
		t.Fatalf("erstes Schlüsselbild nicht bei 0: %v", kf)
	}
	for i, v := range kf {
		if !all[v] {
			t.Errorf("%.3f ist kein Schlüsselbild", v)
		}
		if i > 0 && (v <= kf[i-1] || v-kf[i-1] > SegmentTarget/2+2+0.01) {
			t.Errorf("Abstand %.3f→%.3f unpassend", kf[i-1], v)
		}
	}
	if last := kf[len(kf)-1]; last < 24 {
		t.Errorf("letztes Schlüsselbild %.3f, Ende fehlt: %v", last, kf)
	}
}

func TestKeyframesFallBackToFullScanWithoutIndex(t *testing.T) {
	src := makeGOPVideo(t, t.TempDir(), "ts") // TS: Springen trifft keine Schlüsselbilder
	ffprobe, log := loggingFFprobe(t)
	kf, err := Keyframes(context.Background(), ffprobe, src)
	if err != nil {
		t.Fatal(err)
	}
	if n := fullScans(t, log); n != 1 {
		t.Errorf("%d vollständige Durchläufe, erwartet einer", n)
	}
	if len(kf) != 15 {
		t.Fatalf("%d Schlüsselbilder, erwartet alle 15: %v", len(kf), kf)
	}
}
