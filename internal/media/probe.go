// Package media liest Metadaten von Videodateien (ffprobe) und bildet
// Fingerabdrücke. Videodateien werden ausschließlich gelesen.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type HDRKind string

const (
	HDRNone HDRKind = ""
	HDR10   HDRKind = "hdr10"
	HLG     HDRKind = "hlg"
)

// Info beschreibt die für Abspielen und Vorschau nötigen Eigenschaften eines Videos.
type Info struct {
	Duration float64
	// VideoDuration ist die Laufzeit der Videospur (0 = unbekannt). Sie kann kürzer
	// sein als die Containerlaufzeit, z. B. bei längerer Tonspur.
	VideoDuration                     float64
	Width, Height                     int
	VideoCodec, AudioCodec, Container string
	Bitrate                           int64
	PixFmt, ColorTransfer             string
	ColorPrimaries                    string
	HDR                               HDRKind
	Interlaced                        bool
}

// PreviewDuration ist die Laufzeit, bis zu der sich Bilder aus der Videospur holen
// lassen: die Videolaufzeit, wenn bekannt und kürzer als der Container, sonst Duration.
func (i Info) PreviewDuration() float64 {
	if i.VideoDuration > 0 && (i.Duration <= 0 || i.VideoDuration < i.Duration) {
		return i.VideoDuration
	}
	return i.Duration
}

// Is4K ist wahr ab 3200 Pixel Breite oder 2000 Pixel Höhe.
func (i Info) Is4K() bool { return i.Width >= 3200 || i.Height >= 2000 }

type probeOutput struct {
	Streams []struct {
		CodecType      string `json:"codec_type"`
		CodecName      string `json:"codec_name"`
		Width          int    `json:"width"`
		Height         int    `json:"height"`
		PixFmt         string `json:"pix_fmt"`
		ColorTransfer  string `json:"color_transfer"`
		ColorPrimaries string `json:"color_primaries"`
		FieldOrder     string `json:"field_order"`
		Duration       string `json:"duration"`
		Disposition    struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
		BitRate    string `json:"bit_rate"`
	} `json:"format"`
}

// ParseProbe wertet die JSON-Ausgabe von ffprobe aus. ext ist die Dateiendung
// (mit Punkt), sie entscheidet bei mehrdeutigen Containern.
func ParseProbe(data []byte, ext string) (Info, error) {
	var out probeOutput
	if err := json.Unmarshal(data, &out); err != nil {
		return Info{}, fmt.Errorf("ffprobe-Ausgabe ungültig: %w", err)
	}
	var info Info
	haveVideo := false
	for _, s := range out.Streams {
		switch s.CodecType {
		case "video":
			if haveVideo || s.Disposition.AttachedPic == 1 {
				continue
			}
			haveVideo = true
			info.Width, info.Height = s.Width, s.Height
			info.VideoCodec = s.CodecName
			info.PixFmt = s.PixFmt
			info.ColorTransfer = s.ColorTransfer
			info.ColorPrimaries = s.ColorPrimaries
			info.Interlaced = s.FieldOrder != "" && s.FieldOrder != "progressive" && s.FieldOrder != "unknown"
			switch s.ColorTransfer {
			case "smpte2084":
				info.HDR = HDR10
			case "arib-std-b67":
				info.HDR = HLG
			}
			if d, err := strconv.ParseFloat(s.Duration, 64); err == nil {
				info.Duration = d
				info.VideoDuration = d
			}
		case "audio":
			if info.AudioCodec == "" {
				info.AudioCodec = s.CodecName
			}
		}
	}
	if !haveVideo {
		return Info{}, errors.New("keine Videospur gefunden")
	}
	if d, err := strconv.ParseFloat(out.Format.Duration, 64); err == nil && d > 0 {
		info.Duration = d
	}
	if b, err := strconv.ParseInt(out.Format.BitRate, 10, 64); err == nil {
		info.Bitrate = b
	}
	info.Container = containerName(out.Format.FormatName, ext)
	return info, nil
}

func containerName(formatName, ext string) string {
	ext = strings.ToLower(ext)
	first, _, _ := strings.Cut(formatName, ",")
	switch first {
	case "matroska":
		if ext == ".webm" {
			return "webm"
		}
		return "mkv"
	case "mov":
		if ext == ".mov" {
			return "mov"
		}
		return "mp4"
	case "mpegts":
		return "ts"
	case "asf":
		return "wmv"
	}
	return first
}

// Probe ruft ffprobe auf (ohne Shell) und liest die Medieninfos der Datei.
func Probe(ctx context.Context, ffprobe, path string) (Info, error) {
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json", "-show_format", "-show_streams", path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return Info{}, fmt.Errorf("ffprobe fehlgeschlagen: %s", msg)
	}
	return ParseProbe(stdout.Bytes(), extOf(path))
}

func extOf(path string) string {
	if i := strings.LastIndexByte(path, '.'); i >= 0 && !strings.ContainsAny(path[i:], `/\`) {
		return path[i:]
	}
	return ""
}
