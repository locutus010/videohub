package playback

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/locutus010/videohub/internal/media"
)

// CmdInput beschreibt einen ffmpeg-Lauf ab Segment From.
type CmdInput struct {
	FFmpeg, Src, OutDir string
	Info                media.Info
	D                   Decision
	Starts              []float64
	From                int
	// VideoStart ist der Beginn der Videospur relativ zur Container-Startzeit (nur für Remux).
	VideoStart float64
}

const cutSlack = 0.1

// headFile ist der Kopf, den jeder fMP4-Lauf neben seine Segmente schreibt.
const headFile = "lauf.mp4"

// fmp4Options: frag_custom schließt je Segment genau ein Fragment ab. Die übrigen lassen die
// Zeitstempel des Originals stehen; sonst begänne jeder ffmpeg-Lauf wieder bei 0.
const fmp4Options = "movflags=+frag_custom+empty_moov+default_base_moof+frag_discont:use_editlist=0:avoid_negative_ts=disabled"

func segExt(d Decision) string {
	if d.FMP4 {
		return ".m4s"
	}
	return ".ts"
}

func sec(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

// secFloor rundet auf ganze Millisekunden ab, damit ein Schlüsselbild bei genau
// dieser Zeit nicht durch Aufrunden des -ss-Werts verworfen wird.
func secFloor(v float64) string { return sec(math.Floor(v*1000+1e-6) / 1000) }

// BuildArgs baut die ffmpeg-Argumente (ohne Programmnamen), die die Segmente
// From.. als OutDir/<n>.ts (bei FMP4 <n>.m4s) schreiben. Der Aufruf erfolgt immer ohne Shell.
func BuildArgs(in CmdInput) ([]string, error) {
	if in.From < 0 || in.From >= len(in.Starts) {
		return nil, fmt.Errorf("Segment %d liegt außerhalb des Plans (%d Segmente)", in.From, len(in.Starts))
	}
	from := in.Starts[in.From]
	// Der Segment-Muxer misst die Schnittzeiten ab dem ersten Videopaket. Beim Umverpacken
	// liegt das bei from, außer die Videospur setzt erst später ein (Bild nach dem Ton).
	// Beim Umwandeln füllt ffmpeg die Lücke mit Bildern, dort beginnt das Video immer bei from.
	origin := from
	if in.D.Mode == ModeRemux {
		origin = math.Max(from, in.VideoStart)
	}
	var rel, cuts []string
	for _, s := range in.Starts[in.From+1:] {
		rel = append(rel, sec(s-from))
		// Der Segment-Muxer verfehlt ein Schlüsselbild, das exakt auf der Schnittzeit
		// liegt (Vergleich über DTS), und schneidet dann ein Segment zu spät. Etwas früher
		// schneiden; zwischen Schnittzeit und Schlüsselbild liegt kein anderes.
		cuts = append(cuts, sec(math.Max(s-origin-cutSlack, 0.001)))
	}
	relList := strings.Join(rel, ",")
	cutList := strings.Join(cuts, ",")

	// Eingangs-Seek und Ausgangs-Offset müssen derselbe Wert sein: ffmpeg zieht -ss von
	// allen Zeitstempeln ab, output_ts_offset gibt es zurück, die Zeitstempel bleiben also
	// die des Originals und passen zu den Segment-Startzeiten (auch bei -c copy, wo
	// ffmpeg sonst um den Abstand zum Schlüsselbild verschoben schreibt).
	seek := secFloor(from)
	gpu := in.D.Mode == ModeTranscode && in.D.Encoder == EncoderGPU
	a := []string{"-v", "error", "-nostdin", "-y"}
	if gpu {
		a = append(a, "-hwaccel", "cuda", "-hwaccel_output_format", "cuda")
	}
	a = append(a, "-ss", seek, "-i", in.Src, "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn")

	switch {
	case in.D.Mode == ModeRemux:
		// -copypriorss 0: Pakete vor -ss verwerfen. Ohne das beginnt ffmpeg beim Schlüsselbild
		// davor (wegen des Container-Startversatzes oft das vorige) und das Segment liefe zu früh los.
		a = append(a, "-c:v", "copy", "-copypriorss", "0")
	case gpu:
		vf := "scale_cuda=format=yuv420p"
		if in.D.Tonemap {
			vf = "tonemap_cuda=format=yuv420p:p=bt709:t=bt709:m=bt709:tonemap=bt2390:peak=100:desat=0"
		}
		a = append(a, "-vf", vf, "-c:v", "h264_nvenc", "-preset", "p4", "-cq", "21")
	default:
		var f []string
		if in.Info.Interlaced {
			f = append(f, "bwdif")
		}
		if in.D.MaxHeight > 0 {
			f = append(f, "scale=-2:"+strconv.Itoa(in.D.MaxHeight))
		}
		if in.D.Tonemap {
			f = append(f, media.CPUTonemapFilter)
		}
		if len(f) > 0 {
			a = append(a, "-vf", strings.Join(f, ","))
		}
		a = append(a, "-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-pix_fmt", "yuv420p")
	}
	if in.D.Mode == ModeTranscode && relList != "" {
		a = append(a, "-force_key_frames", relList)
	}

	if in.D.CopyAudio {
		a = append(a, "-c:a", "copy")
	} else {
		a = append(a, "-c:a", "aac", "-ac", "2", "-b:a", "192k")
	}

	if in.D.FMP4 && in.From == 0 {
		// Der Vorlauf von AAC kann vor 0 liegen; fMP4 speichert die Zeit vorzeichenlos.
		a = append(a, "-bsf:a", "noise=drop=lt(pts\\,0)")
	}

	format := "mpegts"
	if in.D.FMP4 {
		format = "mp4"
	}
	a = append(a, "-f", "segment", "-segment_format", format)
	if cutList != "" {
		a = append(a, "-segment_times", cutList)
	} else {
		a = append(a, "-segment_time", "1000000")
	}
	a = append(a, "-segment_start_number", strconv.Itoa(in.From),
		"-avoid_negative_ts", "disabled", "-reset_timestamps", "0", "-output_ts_offset", seek)
	if in.D.FMP4 {
		// Der Kopf (moov) steht in einer eigenen Datei, die Segmente enthalten nur Fragmente.
		a = append(a, "-individual_header_trailer", "0", "-segment_header_filename", filepath.Join(in.OutDir, headFile),
			"-segment_format_options", fmp4Options)
	} else {
		// mpegts_copyts=1 (Option des TS-Muxers, daher über segment_format_options): ohne sie
		// addiert der Muxer 1,4 s Anfangsverzögerung auf jedes Segment.
		a = append(a, "-segment_format_options", "mpegts_copyts=1")
	}
	return append(a, filepath.Join(in.OutDir, "%d"+segExt(in.D))), nil
}

// BuildHeadArgs baut einen kurzen Lauf, der nur dem fMP4-Kopf (OutDir/headFile) dient. Der Kopf
// hängt nicht von der Startstelle ab und gilt daher für die Segmente aller Läufe.
func BuildHeadArgs(in CmdInput) ([]string, error) {
	in.Starts, in.From = []float64{0}, 0
	a, err := BuildArgs(in)
	if err != nil {
		return nil, err
	}
	last := len(a) - 1
	return append(a[:last:last], "-t", "0.1", a[last]), nil
}
