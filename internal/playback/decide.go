// Package playback entscheidet, wie ein Video im Browser abgespielt wird:
// direkt, umverpackt (HLS ohne Neukodierung des Bildes) oder umgewandelt.
package playback

import "github.com/locutus010/videohub/internal/media"

// Caps beschreibt, was der Browser abspielen kann. Die JSON-Schlüssel sind
// bewusst die Feldnamen selbst (keine Struct-Tags); das Frontend nutzt dieselben.
type Caps struct {
	H264, HEVC, AV1, VP9            bool
	AAC, MP3, Opus, FLAC, AC3, EAC3 bool
	HDR                             bool
}

type Mode string

const (
	ModeDirect    Mode = "direct"
	ModeRemux     Mode = "remux"
	ModeTranscode Mode = "transcode"
)

type Encoder string

const (
	EncoderNone Encoder = ""
	EncoderCPU  Encoder = "cpu"
	EncoderGPU  Encoder = "gpu"
)

// Decision ist das Ergebnis von Decide. MaxHeight 0 heißt Originalhöhe.
type Decision struct {
	Mode      Mode
	Encoder   Encoder
	Tonemap   bool
	MaxHeight int
	CopyAudio bool
	FMP4      bool // Segmente als fragmentiertes MP4 statt MPEG-TS (nur Remux)
}

func videoOK(codec string, c Caps) bool {
	switch codec {
	case "h264":
		return c.H264
	case "hevc":
		return c.HEVC
	case "av1":
		return c.AV1
	case "vp9":
		return c.VP9
	}
	return false
}

func audioOK(codec string, c Caps) bool {
	switch codec {
	case "":
		return true
	case "aac":
		return c.AAC
	case "mp3":
		return c.MP3
	case "opus":
		return c.Opus
	case "flac":
		return c.FLAC
	case "ac3":
		return c.AC3
	case "eac3":
		return c.EAC3
	}
	return false
}

func containerDirect(info media.Info) bool {
	switch info.Container {
	case "mp4", "webm":
		return true
	case "mov":
		return info.VideoCodec == "h264" || info.VideoCodec == "hevc"
	}
	return false
}

// remuxable meldet, ob der Videocodec in MPEG-TS-Segmenten im Browser abspielbar ist.
func remuxable(codec string) bool { return codec == "h264" || codec == "hevc" }

// Decide wählt Abspielart, Encoder und Tonemapping. force ist "", "original" oder "sdr".
// Die GPU wird nur für 4K-HEVC-Umwandlungen genutzt.
func Decide(info media.Info, caps Caps, force string, gpu bool) Decision {
	vOK := videoOK(info.VideoCodec, caps)
	aOK := audioOK(info.AudioCodec, caps)
	needTonemap := info.HDR != "" && (force == "sdr" || (!caps.HDR && force != "original"))
	copyAudio := info.AudioCodec == "aac" || info.AudioCodec == "mp3"

	if vOK && aOK && containerDirect(info) && !needTonemap {
		return Decision{Mode: ModeDirect}
	}
	// Umverpackt wird nach MPEG-TS; der TS-Demuxer von hls.js kennt nur H.264 und HEVC.
	// AV1 geht daher als fMP4, dort bleibt nur AAC unverändert. VP9 aus anderen Containern
	// wird umgewandelt.
	if vOK && info.VideoCodec == "av1" && !needTonemap {
		return Decision{Mode: ModeRemux, FMP4: true, CopyAudio: info.AudioCodec == "aac"}
	}
	if vOK && remuxable(info.VideoCodec) && !needTonemap {
		return Decision{Mode: ModeRemux, CopyAudio: copyAudio}
	}
	d := Decision{Mode: ModeTranscode, Encoder: EncoderCPU, Tonemap: needTonemap, CopyAudio: copyAudio}
	if info.VideoCodec == "hevc" && info.Is4K() && gpu {
		d.Encoder = EncoderGPU
	}
	if d.Encoder == EncoderCPU && info.Is4K() {
		d.MaxHeight = 1080
	}
	return d
}
