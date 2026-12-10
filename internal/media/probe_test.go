package media

import (
	"context"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parseFixture(t *testing.T, name, ext string) Info {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	info, err := ParseProbe(data, ext)
	require.NoError(t, err)
	return info
}

func TestParseProbeH264MP4(t *testing.T) {
	info := parseFixture(t, "h264_mp4.json", ".mp4")
	assert.InDelta(t, 5, info.Duration, 0.2)
	assert.Equal(t, 640, info.Width)
	assert.Equal(t, 360, info.Height)
	assert.Equal(t, "h264", info.VideoCodec)
	assert.Equal(t, "aac", info.AudioCodec)
	assert.Equal(t, "mp4", info.Container)
	assert.Equal(t, HDRNone, info.HDR)
	assert.False(t, info.Interlaced)
	assert.Greater(t, info.Bitrate, int64(0))
}

func TestParseProbeHEVCHDR10(t *testing.T) {
	info := parseFixture(t, "hevc_hdr10.json", ".mkv")
	assert.Equal(t, HDR10, info.HDR)
	assert.Equal(t, "hevc", info.VideoCodec)
	assert.Equal(t, "yuv420p10le", info.PixFmt)
	assert.Equal(t, "mkv", info.Container)
	assert.Equal(t, "smpte2084", info.ColorTransfer)
}

func TestParseProbeMPEG2(t *testing.T) {
	info := parseFixture(t, "mpeg2.json", ".mpg")
	assert.Equal(t, "mpeg", info.Container)
	assert.Equal(t, "mpeg2video", info.VideoCodec)
}

func TestParseProbeNoAudio(t *testing.T) {
	info := parseFixture(t, "noaudio.json", ".mp4")
	assert.Equal(t, "", info.AudioCodec)
	assert.Equal(t, "h264", info.VideoCodec)
}

func TestParseProbeContainerAndHDRMapping(t *testing.T) {
	mk := func(format, extra string) []byte {
		return []byte(`{"format":{"format_name":"` + format + `","duration":"1.0"},"streams":[{"codec_type":"video","codec_name":"h264","width":10,"height":10` + extra + `}]}`)
	}
	cases := []struct{ format, ext, want string }{
		{"matroska,webm", ".mkv", "mkv"},
		{"matroska,webm", ".webm", "webm"},
		{"mov,mp4,m4a,3gp,3g2,mj2", ".mp4", "mp4"},
		{"mov,mp4,m4a,3gp,3g2,mj2", ".MOV", "mov"},
		{"mpegts", ".ts", "ts"},
		{"avi", ".avi", "avi"},
		{"asf", ".wmv", "wmv"},
		{"flv", ".flv", "flv"},
	}
	for _, c := range cases {
		info, err := ParseProbe(mk(c.format, ""), c.ext)
		require.NoError(t, err)
		assert.Equal(t, c.want, info.Container, c.format+c.ext)
	}
	info, err := ParseProbe(mk("avi", `,"color_transfer":"arib-std-b67","field_order":"tt"`), ".avi")
	require.NoError(t, err)
	assert.Equal(t, HLG, info.HDR)
	assert.True(t, info.Interlaced)
}

func TestParseProbeErrors(t *testing.T) {
	_, err := ParseProbe([]byte("kein json"), ".mp4")
	assert.Error(t, err)
	_, err = ParseProbe([]byte(`{"format":{"format_name":"mp3"},"streams":[{"codec_type":"audio","codec_name":"mp3"}]}`), ".mp3")
	assert.Error(t, err, "ohne Videospur")
}

func TestIs4K(t *testing.T) {
	assert.True(t, Info{Width: 3840, Height: 2160}.Is4K())
	assert.True(t, Info{Width: 3840, Height: 1600}.Is4K())
	assert.False(t, Info{Width: 1920, Height: 1080}.Is4K())
	assert.True(t, Info{Width: 2048, Height: 2048}.Is4K())
}

func TestProbeCorruptFile(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe nicht verfügbar")
	}
	dir := t.TempDir()
	junk := make([]byte, 1000)
	rand.New(rand.NewSource(1)).Read(junk)
	corrupt := filepath.Join(dir, "kaputt.mp4")
	require.NoError(t, os.WriteFile(corrupt, junk, 0o644))
	empty := filepath.Join(dir, "leer.mp4")
	require.NoError(t, os.WriteFile(empty, nil, 0o644))

	for _, p := range []string{corrupt, empty, filepath.Join(dir, "fehlt.mp4")} {
		_, err := Probe(context.Background(), "ffprobe", p)
		assert.Error(t, err, p)
	}
}

func TestProbeRealVideo(t *testing.T) {
	dir := t.TempDir()
	path := MakeTestVideo(t, "ffmpeg", dir, "ein video #1 äö.mp4", TestVideoOpts{Seconds: 2, Width: 320, Height: 180, Audio: true})
	info, err := Probe(context.Background(), "ffprobe", path)
	require.NoError(t, err)
	assert.Equal(t, "h264", info.VideoCodec)
	assert.Equal(t, "aac", info.AudioCodec)
	assert.Equal(t, 320, info.Width)
	assert.InDelta(t, 2, info.Duration, 0.3)
}

func TestProbeRealHDR(t *testing.T) {
	dir := t.TempDir()
	path := MakeTestVideo(t, "ffmpeg", dir, "hdr.mkv", TestVideoOpts{Seconds: 1, Width: 320, Height: 180, HDR: true})
	info, err := Probe(context.Background(), "ffprobe", path)
	require.NoError(t, err)
	assert.Equal(t, HDR10, info.HDR)
	assert.Equal(t, "hevc", info.VideoCodec)
}
