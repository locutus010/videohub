package config_test

import (
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := config.Load(func(string) string { return "" }, func(string) bool { return false })
	require.NoError(t, err)
	assert.Equal(t, "/media", cfg.MediaRoot)
	assert.Equal(t, "/data", cfg.DataDir)
	assert.Equal(t, 8080, cfg.Port)
	assert.Equal(t, time.Hour, cfg.ScanInterval)
	assert.Equal(t, 2, cfg.PreviewWorkers)
	assert.Equal(t, "auto", cfg.GPU)
	assert.Equal(t, "ffmpeg", cfg.FFmpeg)
	assert.Equal(t, "ffprobe", cfg.FFprobe)
}

func TestLoadPrefersJellyfinFFmpeg(t *testing.T) {
	cfg, err := config.Load(func(string) string { return "" }, func(string) bool { return true })
	require.NoError(t, err)
	assert.Equal(t, "/usr/lib/jellyfin-ffmpeg/ffmpeg", cfg.FFmpeg)
	assert.Equal(t, "/usr/lib/jellyfin-ffmpeg/ffprobe", cfg.FFprobe)
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"VH_PORT": "9000", "VH_SCAN_INTERVAL": "30m", "VH_PREVIEW_WORKERS": "4",
		"VH_GPU": "off", "VH_FFMPEG": "/x/ffmpeg", "VH_FFPROBE": "/x/ffprobe",
		"VH_PASSWORD": "geheim", "VH_MEDIA_ROOT": "/m", "VH_DATA_DIR": "/d",
	}), func(string) bool { return true })
	require.NoError(t, err)
	assert.Equal(t, 9000, cfg.Port)
	assert.Equal(t, 30*time.Minute, cfg.ScanInterval)
	assert.Equal(t, 4, cfg.PreviewWorkers)
	assert.Equal(t, "off", cfg.GPU)
	assert.Equal(t, "/x/ffmpeg", cfg.FFmpeg)
	assert.Equal(t, "/x/ffprobe", cfg.FFprobe)
	assert.Equal(t, "geheim", cfg.Password)
	assert.Equal(t, "/m", cfg.MediaRoot)
	assert.Equal(t, "/d", cfg.DataDir)
}

func TestLoadRejectsInvalid(t *testing.T) {
	for k, v := range map[string]string{
		"VH_PORT": "abc", "VH_SCAN_INTERVAL": "x", "VH_PREVIEW_WORKERS": "0", "VH_GPU": "maybe",
	} {
		_, err := config.Load(env(map[string]string{k: v}), func(string) bool { return false })
		require.Error(t, err, k)
		assert.Contains(t, err.Error(), k)
	}
}
