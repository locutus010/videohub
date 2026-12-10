// Package config liest die Konfiguration aus Umgebungsvariablen.
package config

import (
	"fmt"
	"strconv"
	"time"
)

const jellyfinDir = "/usr/lib/jellyfin-ffmpeg/"

// Config enthält alle Einstellungen von Videohub.
type Config struct {
	MediaRoot       string
	DataDir         string
	Port            int
	Password        string
	ScanInterval    time.Duration
	FFmpeg, FFprobe string
	PreviewWorkers  int
	GPU             string
}

// Load liest die Konfiguration. getenv liefert Umgebungsvariablen,
// exists prüft, ob ein Dateipfad vorhanden ist.
func Load(getenv func(string) string, exists func(string) bool) (Config, error) {
	str := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	cfg := Config{
		MediaRoot:      str("VH_MEDIA_ROOT", "/media"),
		DataDir:        str("VH_DATA_DIR", "/data"),
		Password:       getenv("VH_PASSWORD"),
		Port:           8080,
		ScanInterval:   time.Hour,
		PreviewWorkers: 2,
		GPU:            str("VH_GPU", "auto"),
	}

	if v := getenv("VH_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return Config{}, fmt.Errorf("VH_PORT: ungültiger Port %q", v)
		}
		cfg.Port = p
	}
	if v := getenv("VH_SCAN_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("VH_SCAN_INTERVAL: ungültige Dauer %q", v)
		}
		cfg.ScanInterval = d
	}
	if v := getenv("VH_PREVIEW_WORKERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("VH_PREVIEW_WORKERS: ungültige Anzahl %q (mindestens 1)", v)
		}
		cfg.PreviewWorkers = n
	}
	switch cfg.GPU {
	case "auto", "off":
	default:
		return Config{}, fmt.Errorf("VH_GPU: ungültiger Wert %q (erlaubt: auto, off)", cfg.GPU)
	}

	cfg.FFmpeg = tool(getenv("VH_FFMPEG"), "ffmpeg", exists)
	cfg.FFprobe = tool(getenv("VH_FFPROBE"), "ffprobe", exists)
	return cfg, nil
}

// tool wählt den Pfad: explizite Angabe, sonst Jellyfin-ffmpeg, sonst PATH.
func tool(explicit, name string, exists func(string) bool) string {
	if explicit != "" {
		return explicit
	}
	if p := jellyfinDir + name; exists(p) {
		return p
	}
	return name
}
