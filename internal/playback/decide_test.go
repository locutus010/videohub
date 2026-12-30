package playback

import (
	"encoding/json"
	"testing"

	"github.com/locutus010/videohub/internal/media"
)

func info(container, v, a string, w, h int, hdr media.HDRKind) media.Info {
	return media.Info{Container: container, VideoCodec: v, AudioCodec: a, Width: w, Height: h, HDR: hdr}
}

func TestDecide(t *testing.T) {
	chrome := Caps{H264: true, AV1: true, VP9: true, AAC: true, MP3: true, Opus: true, FLAC: true}
	hevc := chrome
	hevc.HEVC = true
	hevcHDR := hevc
	hevcHDR.HDR = true

	tests := []struct {
		name  string
		info  media.Info
		caps  Caps
		force string
		gpu   bool
		want  Decision
	}{
		{"mp4 h264 aac", info("mp4", "h264", "aac", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeDirect}},
		{"mkv h264 aac", info("mkv", "h264", "aac", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeRemux, CopyAudio: true}},
		{"mkv h264 ac3", info("mkv", "h264", "ac3", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeRemux}},
		{"mpeg2", info("mpeg", "mpeg2video", "mp2", 720, 576, ""), chrome, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU}},
		{"hevc 1080p ohne hevc-caps", info("mkv", "hevc", "aac", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: true}},
		{"hevc 4k ohne hevc-caps", info("mkv", "hevc", "aac", 3840, 2160, ""), chrome, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderGPU, CopyAudio: true}},
		{"hevc 4k ohne gpu", info("mkv", "hevc", "aac", 3840, 2160, ""), chrome, "", false,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, MaxHeight: 1080, CopyAudio: true}},
		{"hevc 4k hdr10, browser hdr+hevc", info("mp4", "hevc", "aac", 3840, 2160, media.HDR10), hevcHDR, "", true,
			Decision{Mode: ModeDirect}},
		{"hevc 4k hdr10, kein hdr", info("mp4", "hevc", "aac", 3840, 2160, media.HDR10), hevc, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderGPU, Tonemap: true, CopyAudio: true}},
		{"hevc 4k hdr10, force original", info("mp4", "hevc", "aac", 3840, 2160, media.HDR10), hevc, "original", true,
			Decision{Mode: ModeDirect}},
		{"hevc 4k hdr10, force sdr", info("mp4", "hevc", "aac", 3840, 2160, media.HDR10), hevcHDR, "sdr", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderGPU, Tonemap: true, CopyAudio: true}},
		{"av1 4k hdr10, kein hdr", info("mkv", "av1", "opus", 3840, 2160, media.HDR10), chrome, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, Tonemap: true, MaxHeight: 1080}},
		{"avi mpeg4", info("avi", "mpeg4", "mp3", 640, 480, ""), chrome, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: true}},
		{"nur video, kein audio", info("mp4", "h264", "", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeDirect}},
		{"hevc 1080p mit gpu bleibt cpu", info("mkv", "hevc", "aac", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: true}},
		{"mov h264 direkt", info("mov", "h264", "aac", 1920, 1080, ""), chrome, "", false,
			Decision{Mode: ModeDirect}},
		{"mov av1: remux als fmp4", info("mov", "av1", "aac", 1920, 1080, ""), chrome, "", false,
			Decision{Mode: ModeRemux, FMP4: true, CopyAudio: true}},
		{"mkv av1 opus: remux als fmp4", info("mkv", "av1", "opus", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeRemux, FMP4: true}},
		{"mkv av1 mp3: ton wird aac", info("mkv", "av1", "mp3", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeRemux, FMP4: true}},
		{"mkv av1 4k: remux in voller aufloesung", info("mkv", "av1", "opus", 3840, 2160, ""), chrome, "", true,
			Decision{Mode: ModeRemux, FMP4: true}},
		{"mkv av1 ohne av1-caps: transcode", info("mkv", "av1", "aac", 1920, 1080, ""), Caps{H264: true, AAC: true}, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: true}},
		{"webm vp9 vorbis: transcode", info("webm", "vp9", "vorbis", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU}},
		{"mp4 av1 ac3: remux als fmp4", info("mp4", "av1", "ac3", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeRemux, FMP4: true}},
		{"mkv vp9 4k opus: transcode auf 1080", info("mkv", "vp9", "opus", 3840, 2160, ""), chrome, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, MaxHeight: 1080}},
		{"mp4 av1 opus direkt", info("mp4", "av1", "opus", 1920, 1080, ""), chrome, "", true,
			Decision{Mode: ModeDirect}},
		{"webm vp9 opus direkt", info("webm", "vp9", "opus", 1920, 1080, ""), chrome, "", false,
			Decision{Mode: ModeDirect}},
		{"mp4 h264 ac3 ohne ac3-caps: remux", info("mp4", "h264", "ac3", 1920, 1080, ""), chrome, "", false,
			Decision{Mode: ModeRemux}},
		{"mp4 h264 ac3 mit ac3-caps: direkt", info("mp4", "h264", "ac3", 1920, 1080, ""), Caps{H264: true, AC3: true}, "", false,
			Decision{Mode: ModeDirect}},
		{"hlg ohne hdr 1080p", info("mp4", "hevc", "aac", 1920, 1080, media.HLG), hevc, "", true,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, Tonemap: true, CopyAudio: true}},
		{"hdr remux wird transcode bei tonemap", info("mkv", "h264", "aac", 1920, 1080, media.HDR10), chrome, "", false,
			Decision{Mode: ModeTranscode, Encoder: EncoderCPU, Tonemap: true, CopyAudio: true}},
		{"hdr mkv mit hdr-caps: remux", info("mkv", "hevc", "aac", 3840, 2160, media.HDR10), hevcHDR, "", true,
			Decision{Mode: ModeRemux, CopyAudio: true}},
		{"sdr-video mit force sdr unverändert", info("mp4", "h264", "aac", 1920, 1080, ""), chrome, "sdr", true,
			Decision{Mode: ModeDirect}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Decide(tc.info, tc.caps, tc.force, tc.gpu)
			if got != tc.want {
				t.Errorf("Decide = %+v, erwartet %+v", got, tc.want)
			}
		})
	}
}

func TestCapsJSONKeys(t *testing.T) {
	b, err := json.Marshal(Caps{})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]bool
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"H264", "HEVC", "AV1", "VP9", "AAC", "MP3", "Opus", "FLAC", "AC3", "EAC3", "HDR"} {
		if _, ok := m[k]; !ok {
			t.Errorf("JSON-Schlüssel %s fehlt", k)
		}
	}
	if len(m) != 11 {
		t.Errorf("%d Schlüssel, erwartet 11", len(m))
	}
}
