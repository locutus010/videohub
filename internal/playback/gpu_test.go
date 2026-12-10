package playback

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDetectGPUOff(t *testing.T) {
	ok, reason := DetectGPU(context.Background(), "/nicht/da", "off")
	if ok || reason != "abgeschaltet" {
		t.Fatalf("ok=%v reason=%q", ok, reason)
	}
}

func TestDetectGPUMissingBinary(t *testing.T) {
	ok, reason := DetectGPU(context.Background(), "/nicht/da", "auto")
	if ok || reason == "" {
		t.Fatalf("ok=%v reason=%q", ok, reason)
	}
}

func fakeFFmpeg(t *testing.T, script string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDetectGPUWithoutCuda(t *testing.T) {
	ff := fakeFFmpeg(t, "echo 'Hardware acceleration methods:'; echo vaapi\n")
	ok, reason := DetectGPU(context.Background(), ff, "auto")
	if ok || reason == "" {
		t.Fatalf("ok=%v reason=%q", ok, reason)
	}
}

func TestDetectGPUEncodeFails(t *testing.T) {
	ff := fakeFFmpeg(t, "if [ \"$2\" = -hwaccels ]; then echo cuda; exit 0; fi\necho 'no device' >&2; exit 1\n")
	ok, reason := DetectGPU(context.Background(), ff, "auto")
	if ok || reason == "" {
		t.Fatalf("ok=%v reason=%q", ok, reason)
	}
}

func TestDetectGPUSuccess(t *testing.T) {
	ff := fakeFFmpeg(t, "if [ \"$2\" = -hwaccels ]; then echo cuda; fi\nexit 0\n")
	ok, reason := DetectGPU(context.Background(), ff, "auto")
	if !ok {
		t.Fatalf("erwartet ok, Grund %q", reason)
	}
}
