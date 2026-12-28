package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/locutus010/videohub/internal/api"
	"github.com/locutus010/videohub/internal/auth"
	"github.com/locutus010/videohub/internal/config"
	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/playback"
	"github.com/locutus010/videohub/internal/preview"
	"github.com/locutus010/videohub/internal/scan"
	"github.com/locutus010/videohub/internal/trash"
)

func main() {
	cfg, err := config.Load(os.Getenv, func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
	if err != nil {
		log.Fatalf("Konfiguration ungültig: %v", err)
	}
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(cfg.Port))
	}
	if err := run(cfg); err != nil {
		log.Fatalf("Fehler: %v", err)
	}
}

func healthcheck(port int) int {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Healthcheck fehlgeschlagen:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "Healthcheck fehlgeschlagen: Status", resp.StatusCode)
		return 1
	}
	return 0
}

func run(cfg config.Config) error {
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return fmt.Errorf("Datenordner %s anlegen: %w – %s", cfg.DataDir, err, chownHint(cfg.DataDir))
	}
	if err := checkWritable(cfg.DataDir); err != nil {
		return err
	}
	database, err := db.Open(filepath.Join(cfg.DataDir, "videohub.db"))
	if err != nil {
		return err
	}
	defer database.Close()
	authSvc := &auth.Service{DB: database}
	if err := authSvc.EnsurePassword(cfg.Password); err != nil {
		return fmt.Errorf("Passwort speichern: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	gpuOK, gpuReason := playback.DetectGPU(ctx, cfg.FFmpeg, cfg.GPU)
	if gpuOK {
		log.Println("GPU-Beschleunigung für 4K-HEVC aktiv (NVIDIA NVENC/CUDA)")
	} else {
		log.Printf("GPU-Beschleunigung nicht verfügbar: %s; 4K-HEVC wird auf dem Prozessor umgewandelt", gpuReason)
	}

	player := &playback.Manager{
		FFmpeg: cfg.FFmpeg, FFprobe: cfg.FFprobe,
		TmpDir:      filepath.Join(cfg.DataDir, "transcode"),
		GPU:         gpuOK,
		IdleTimeout: 60 * time.Second,
	}
	if err := player.Prepare(); err != nil {
		return err
	}
	playerDone := make(chan struct{})
	go func() { player.Run(ctx); close(playerDone) }()

	scanner := &scan.Scanner{DB: database, MediaRoot: cfg.MediaRoot, FFprobe: cfg.FFprobe}
	queue := &preview.Queue{
		DB:        database,
		Gen:       preview.Generator{FFmpeg: cfg.FFmpeg, FFprobe: cfg.FFprobe, Threads: 2, Nice: 10},
		MediaRoot: cfg.MediaRoot,
		CacheDir:  cfg.DataDir,
		Workers:   cfg.PreviewWorkers,
		Busy:      player.CPUBusy,
	}
	scanner.OnDone = queue.Wake
	go queue.Run(ctx)
	scanTrigger := make(chan struct{}, 1)
	go scan.Loop(ctx, scanner, cfg.ScanInterval, scanTrigger)

	srv := &http.Server{
		Addr: ":" + strconv.Itoa(cfg.Port),
		Handler: api.NewRouter(api.Deps{
			Auth: authSvc, DB: database, Scanner: scanner, ScanTrigger: scanTrigger, CacheDir: cfg.DataDir,
			MediaRoot: cfg.MediaRoot, Playback: player, GPU: func() bool { return gpuOK },
			Trash: &trash.Bin{DB: database, MediaRoot: cfg.MediaRoot, CacheDir: cfg.DataDir, Files: &scanner.Files},
			PreviewStats: func() api.PreviewStats {
				p, d, f, err := database.PreviewCounts()
				if err != nil {
					log.Printf("Vorschau-Zähler lesen fehlgeschlagen: %v", err)
				}
				return api.PreviewStats{Pending: p, Done: d, Failed: f}
			},
		}),
		ReadHeaderTimeout: 10 * time.Second,
		// Anfragen hängen am Programm-Kontext: Beim Beenden enden Warte-Schleifen
		// (z. B. HLS-Segmente) sofort statt bis zum Timeout zu blockieren.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Printf("Videohub läuft auf Port %d", cfg.Port)

	select {
	case err := <-errc:
		stop() // beendet auch alle Abspielsitzungen
		<-playerDone
		return err
	case <-ctx.Done():
	}
	log.Println("Beende Videohub …")
	err = stopServer(srv, stop, 3*time.Second)
	<-playerDone
	player.StopAll() // Sitzungen, die noch laufende Anfragen während des Herunterfahrens angelegt haben
	return err
}

// checkWritable prüft vor dem Öffnen der Datenbank, ob der Datenordner beschreibbar
// ist. Sonst meldet SQLite nur „unable to open database file“, ohne Hinweis, was zu tun ist.
func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".schreibtest-*")
	if err != nil {
		return fmt.Errorf("Datenordner %s ist nicht beschreibbar (%v) – %s", dir, err, chownHint(dir))
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

func chownHint(dir string) string {
	return fmt.Sprintf("Videohub läuft als UID %d; der Ordner muss ihr gehören. Am Host den eingehängten "+
		"Ordner freigeben, z. B.: chown -R %d:%d <Host-Pfad zu %s>", os.Getuid(), os.Getuid(), os.Getgid(), dir)
}

// stopServer beendet den HTTP-Server: laufende Anfragen werden abgebrochen,
// fertige Antworten bekommen bis zu grace Zeit. Danach werden übrige
// Verbindungen getrennt – etwa Videostreams eines pausierten Players, dessen
// Browser nicht mehr liest. Das ist beim Beenden gewollt und kein Fehler.
func stopServer(srv *http.Server, cancelRequests context.CancelFunc, grace time.Duration) error {
	cancelRequests()
	shutCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	err := srv.Shutdown(shutCtx)
	if errors.Is(err, context.DeadlineExceeded) {
		log.Println("Offene Verbindungen (z. B. Videostreams) werden getrennt")
		err = srv.Close()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
