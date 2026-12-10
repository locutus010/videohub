package preview

import (
	"context"
	"fmt"
	"image/jpeg"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/locutus010/videohub/internal/media"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var _ Maker = Generator{}

func probe(t *testing.T, path string) media.Info {
	t.Helper()
	info, err := media.Probe(context.Background(), "ffprobe", path)
	require.NoError(t, err)
	return info
}

func TestGenerateSDR(t *testing.T) {
	dir := t.TempDir()
	src := media.MakeTestVideo(t, "ffmpeg", dir, "ein video #1 äö.mp4", media.TestVideoOpts{Seconds: 20, Width: 640, Height: 360, Audio: true})
	out := filepath.Join(dir, "out", "v1")
	g := Generator{FFmpeg: "ffmpeg", Threads: 2}
	require.NoError(t, g.Generate(context.Background(), src, probe(t, src), out))

	entries, err := os.ReadDir(out)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.ElementsMatch(t, []string{"thumb.jpg", "hover.mp4", "sprite.jpg", "sprite.vtt"}, names)

	h := probe(t, filepath.Join(out, "hover.mp4"))
	assert.InDelta(t, 6*0.75, h.Duration, 0.3)
	assert.Equal(t, 320, h.Width)
	assert.Equal(t, "", h.AudioCodec)

	f, err := os.Open(filepath.Join(out, "thumb.jpg"))
	require.NoError(t, err)
	defer f.Close()
	cfg, err := jpeg.DecodeConfig(f)
	require.NoError(t, err)
	assert.Equal(t, 480, cfg.Width)

	vtt, _ := os.ReadFile(filepath.Join(out, "sprite.vtt"))
	assert.True(t, strings.HasPrefix(string(vtt), "WEBVTT"))
	sp := probe(t, filepath.Join(out, "sprite.jpg"))
	assert.Equal(t, 160*10, sp.Width) // 10 Spalten, Rest schwarz aufgefüllt
	assert.Equal(t, 90, sp.Height)
}

func TestGenerateHDR(t *testing.T) {
	out, _ := exec.Command("ffmpeg", "-hide_banner", "-filters").Output()
	if !strings.Contains(string(out), "zscale") {
		t.Skip("ffmpeg ohne zscale")
	}
	dir := t.TempDir()
	src := media.MakeTestVideo(t, "ffmpeg", dir, "hdr.mkv", media.TestVideoOpts{Seconds: 6, Width: 640, Height: 360, HDR: true})
	info := probe(t, src)
	require.NotEqual(t, media.HDRNone, info.HDR)
	od := filepath.Join(dir, "o")
	require.NoError(t, Generator{FFmpeg: "ffmpeg", Threads: 2}.Generate(context.Background(), src, info, od))

	f, err := os.Open(filepath.Join(od, "thumb.jpg"))
	require.NoError(t, err)
	defer f.Close()
	img, err := jpeg.Decode(f)
	require.NoError(t, err)
	b := img.Bounds()
	var sum, n float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			sum += float64(r+g+bl) / 3 / 257
			n++
		}
	}
	mean := sum / n
	assert.Greater(t, mean, 40.0)
	assert.Less(t, mean, 220.0)
}

func TestGenerateCorrupt(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg fehlt")
	}
	dir := t.TempDir()
	junk := make([]byte, 5000)
	rand.New(rand.NewSource(2)).Read(junk)
	src := filepath.Join(dir, "kaputt.mp4")
	require.NoError(t, os.WriteFile(src, junk, 0o644))
	out := filepath.Join(dir, "o")
	err := Generator{FFmpeg: "ffmpeg", Threads: 1}.Generate(context.Background(), src,
		media.Info{Duration: 20, Width: 640, Height: 360}, out)
	assert.Error(t, err)
	entries, rerr := os.ReadDir(out)
	if rerr != nil {
		assert.True(t, os.IsNotExist(rerr), rerr)
	}
	assert.Empty(t, entries)
	err = Generator{FFmpeg: "ffmpeg"}.Generate(context.Background(), src, media.Info{}, out)
	assert.Error(t, err)
}

func TestBuildArgsThreads(t *testing.T) {
	a := Generator{FFmpeg: "ffmpeg", Threads: 3}.buildArgs("-ss", "1.000", "-i", "in.mp4", "-c:v", "libx264", "out.mp4")
	idx := func(v string) int {
		for i, x := range a {
			if x == v {
				return i
			}
		}
		return -1
	}
	assert.GreaterOrEqual(t, idx("-filter_threads"), 0)
	assert.Equal(t, "out.mp4", a[len(a)-1])
	assert.Equal(t, []string{"-threads", "3", "out.mp4"}, a[len(a)-3:], "Threads als Ausgabe-Option")
	assert.Less(t, idx("-threads"), idx("-i"), "Threads auch als Eingabe-Option")
	assert.Less(t, idx("-ss"), idx("-i"))
	assert.Equal(t, "1", Generator{}.buildArgs("x")[idx0(Generator{}.buildArgs("x"), "-threads")+1])
}

func idx0(a []string, v string) int {
	for i, x := range a {
		if x == v {
			return i
		}
	}
	return -1
}

func TestGenerateRemovesStaleTmp(t *testing.T) {
	dir := t.TempDir()
	src := media.MakeTestVideo(t, "ffmpeg", dir, "a.mp4", media.TestVideoOpts{Seconds: 4})
	out := filepath.Join(dir, "o")
	require.NoError(t, os.MkdirAll(filepath.Join(out, ".tmp-alt"), 0o755))
	require.NoError(t, Generator{FFmpeg: "ffmpeg"}.Generate(context.Background(), src, probe(t, src), out))
	_, err := os.Stat(filepath.Join(out, ".tmp-alt"))
	assert.True(t, os.IsNotExist(err))
}

func TestCommandNice(t *testing.T) {
	c := Generator{FFmpeg: "/x/ffmpeg", Threads: 1, Nice: 10}.command(context.Background(), "-i", "a b.mp4", "out.mp4")
	assert.Equal(t, []string{"nice", "-n", "10", "/x/ffmpeg"}, c.Args[:4])
	assert.Equal(t, "out.mp4", c.Args[len(c.Args)-1])
	c = Generator{FFmpeg: "/x/ffmpeg"}.command(context.Background(), "out.mp4")
	assert.Equal(t, "/x/ffmpeg", c.Args[0])
}

func TestGenerateWithNice(t *testing.T) {
	if _, err := exec.LookPath("nice"); err != nil {
		t.Skip("nice fehlt")
	}
	dir := t.TempDir()
	src := media.MakeTestVideo(t, "ffmpeg", dir, "a.mp4", media.TestVideoOpts{Seconds: 4})
	out := filepath.Join(dir, "o")
	require.NoError(t, Generator{FFmpeg: "ffmpeg", Nice: 10}.Generate(context.Background(), src, probe(t, src), out))
	assert.FileExists(t, filepath.Join(out, "thumb.jpg"))
}

func TestGenerateShortVideos(t *testing.T) {
	for _, secs := range []float64{3, 1, 0.5} {
		t.Run(fmt.Sprintf("%gs", secs), func(t *testing.T) {
			dir := t.TempDir()
			src := media.MakeTestVideo(t, "ffmpeg", dir, "kurz.mp4", media.TestVideoOpts{Seconds: secs})
			out := filepath.Join(dir, "out")
			require.NoError(t, Generator{FFmpeg: "ffmpeg", Threads: 2}.Generate(context.Background(), src, probe(t, src), out))
			for _, n := range []string{"thumb.jpg", "hover.mp4", "sprite.jpg", "sprite.vtt"} {
				st, err := os.Stat(filepath.Join(out, n))
				require.NoError(t, err, n)
				assert.Greater(t, st.Size(), int64(0), n)
			}
			vtt, _ := os.ReadFile(filepath.Join(out, "sprite.vtt"))
			assert.Equal(t, 1, strings.Count(string(vtt), "#xywh="), "genau eine Kachel")
			assert.Contains(t, string(vtt), "#xywh=0,0,160,90")
			sp := probe(t, filepath.Join(out, "sprite.jpg"))
			assert.Equal(t, 1600, sp.Width)
		})
	}
}

func TestGenerateAudioLongerThanVideo(t *testing.T) {
	for _, c := range []struct{ video, audio float64 }{{1, 3}, {2.9, 3.5}} {
		t.Run(fmt.Sprintf("%gs_%gs", c.video, c.audio), func(t *testing.T) {
			dir := t.TempDir()
			v := media.MakeTestVideo(t, "ffmpeg", dir, "v.mp4", media.TestVideoOpts{Seconds: c.video})
			a := filepath.Join(dir, "a.m4a")
			require.NoError(t, exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i",
				fmt.Sprintf("sine=frequency=440:d=%g", c.audio), "-c:a", "aac", a).Run())
			src := filepath.Join(dir, "mix.mp4")
			require.NoError(t, exec.Command("ffmpeg", "-v", "error", "-y", "-i", v, "-i", a, "-c", "copy", src).Run())
			info := probe(t, src)
			require.Greater(t, info.Duration, info.VideoDuration+0.5, "Testdatei muss längere Tonspur haben")
			out := filepath.Join(dir, "out")
			require.NoError(t, Generator{FFmpeg: "ffmpeg", Threads: 2}.Generate(context.Background(), src, info, out))
			h := probe(t, filepath.Join(out, "hover.mp4"))
			assert.Greater(t, h.Width, 0)
			vtt, _ := os.ReadFile(filepath.Join(out, "sprite.vtt"))
			assert.Equal(t, 1, strings.Count(string(vtt), "#xywh="))
		})
	}
}

func TestHoverRetriesEarlierWhenStartBeyondVideo(t *testing.T) {
	dir := t.TempDir()
	v := media.MakeTestVideo(t, "ffmpeg", dir, "v.mp4", media.TestVideoOpts{Seconds: 1})
	// Laufzeit absichtlich zu lang angegeben (veraltete Datenbankzeile ohne VideoDuration).
	info := probe(t, v)
	info.Duration, info.VideoDuration = 3, 0
	require.NoError(t, Generator{FFmpeg: "ffmpeg", Threads: 2}.Generate(context.Background(), v, info, filepath.Join(dir, "o")))
}
