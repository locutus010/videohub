package playback

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/media"
)

func newManager(t *testing.T) *Manager {
	t.Helper()
	m := &Manager{FFmpeg: "ffmpeg", FFprobe: "ffprobe", TmpDir: filepath.Join(t.TempDir(), "transcode"), IdleTimeout: time.Minute,
		Log: slog.New(slog.DiscardHandler)}
	t.Cleanup(m.StopAll)
	return m
}

// makeLongVideo erzeugt ein 60-s-720p-Video, dessen Umwandlung einige Sekunden dauert.
func makeLongVideo(t *testing.T) (string, db.Video) {
	t.Helper()
	p := media.MakeTestVideo(t, "ffmpeg", t.TempDir(), "lang #1 ?x %20.mkv",
		media.TestVideoOpts{Seconds: 60, Width: 1280, Height: 720, VideoCodec: "mpeg2video", Audio: true})
	return p, probed(t, p)
}

func probed(t *testing.T, p string) db.Video {
	t.Helper()
	info, err := media.Probe(context.Background(), "ffprobe", p)
	if err != nil {
		t.Fatal(err)
	}
	return db.Video{ID: 1, Root: "r", RelPath: filepath.Base(p), Info: info}
}

var cpuTranscode = Decision{Mode: ModeTranscode, Encoder: EncoderCPU}

func pidAlive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func mustSegment(t *testing.T, m *Manager, id string, n int) string {
	t.Helper()
	p, err := m.Segment(context.Background(), id, n)
	if err != nil {
		t.Fatalf("Segment %d: %v", n, err)
	}
	return p
}

func checkTS(t *testing.T, p string) {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=format_name:stream=codec_name",
		"-of", "default=nw=1:nk=1", p).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", p, err)
	}
	s := string(out)
	if !strings.Contains(s, "mpegts") || !strings.Contains(s, "h264") {
		t.Fatalf("kein gültiges TS mit H.264: %q", s)
	}
}

func TestSessionServesSegments(t *testing.T) {
	src := makeGOPVideo(t, t.TempDir(), "mpg")
	v := probed(t, src)
	m := newManager(t)
	s, err := m.Start(context.Background(), v, src, cpuTranscode)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Starts) != 5 {
		t.Fatalf("Starts: %v", s.Starts)
	}
	pl, err := m.Playlist(s.ID)
	if err != nil || !strings.Contains(pl, "/api/hls/"+s.ID+"/0.ts") || !strings.Contains(pl, "/api/hls/"+s.ID+"/4.ts") {
		t.Fatalf("Playlist: %v\n%s", err, pl)
	}
	for _, n := range []int{0, 1} {
		checkTS(t, mustSegment(t, m, s.ID, n))
	}
	for _, n := range []int{-1, 5} {
		if _, err := m.Segment(context.Background(), s.ID, n); err != ErrNoSegment {
			t.Errorf("Segment %d: %v, erwartet ErrNoSegment", n, err)
		}
	}
	if _, err := m.Segment(context.Background(), "gibtsnicht", 0); err != ErrNoSession {
		t.Errorf("unbekannte Sitzung: %v", err)
	}
}

func TestSessionSeekRestarts(t *testing.T) {
	src, v := makeLongVideo(t)
	m := newManager(t)
	s, err := m.Start(context.Background(), v, src, cpuTranscode)
	if err != nil {
		t.Fatal(err)
	}
	mustSegment(t, m, s.ID, 0)
	pid0 := s.pid()
	// Segment 1 liegt im Fenster des laufenden Prozesses: kein Neustart.
	mustSegment(t, m, s.ID, 1)
	if s.pid() != pid0 {
		t.Fatal("Neustart innerhalb des Fensters")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "8.ts")); err == nil {
		t.Fatal("Umwandlung zu schnell, Segment 8 liegt schon vor")
	}
	checkTS(t, mustSegment(t, m, s.ID, 8))
	if s.pid() == pid0 {
		t.Fatal("ffmpeg wurde beim Spulen nicht neu gestartet")
	}
	if pidAlive(pid0) {
		t.Fatal("alter ffmpeg-Prozess läuft noch")
	}
	// Zurückspulen zu einem fertigen Segment liefert es sofort.
	checkTS(t, mustSegment(t, m, s.ID, 0))
}

func TestNewSessionStopsOld(t *testing.T) {
	src, v := makeLongVideo(t)
	m := newManager(t)
	a, err := m.Start(context.Background(), v, src, cpuTranscode)
	if err != nil {
		t.Fatal(err)
	}
	mustSegment(t, m, a.ID, 0)
	pidA := a.pid()
	if _, err := m.Start(context.Background(), v, src, cpuTranscode); err != nil {
		t.Fatal(err)
	}
	if pidAlive(pidA) {
		t.Error("Prozess der alten Sitzung läuft noch")
	}
	if _, err := os.Stat(a.dir); !os.IsNotExist(err) {
		t.Errorf("Verzeichnis der alten Sitzung existiert noch: %v", err)
	}
	if _, err := m.Playlist(a.ID); err != ErrNoSession {
		t.Errorf("alte Sitzung noch abrufbar: %v", err)
	}
}

func TestIdleCleanup(t *testing.T) {
	src, v := makeLongVideo(t)
	m := newManager(t)
	m.IdleTimeout = time.Second
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)
	s, err := m.Start(context.Background(), v, src, cpuTranscode)
	if err != nil {
		t.Fatal(err)
	}
	mustSegment(t, m, s.ID, 0)
	pid := s.pid()
	time.Sleep(3 * time.Second)
	if pidAlive(pid) {
		t.Error("Prozess läuft nach Leerlauf noch")
	}
	if _, err := os.Stat(s.dir); !os.IsNotExist(err) {
		t.Errorf("Verzeichnis nach Leerlauf noch da: %v", err)
	}
}

func TestStopKillsProcess(t *testing.T) {
	src, v := makeLongVideo(t)
	m := newManager(t)
	s, err := m.Start(context.Background(), v, src, cpuTranscode)
	if err != nil {
		t.Fatal(err)
	}
	mustSegment(t, m, s.ID, 0)
	pid := s.pid()
	if !pidAlive(pid) {
		t.Fatal("Prozess sollte noch laufen")
	}
	m.Stop(s.ID)
	if pidAlive(pid) {
		t.Fatal("Prozess existiert nach Stop noch")
	}
	if _, err := os.Stat(s.dir); !os.IsNotExist(err) {
		t.Fatalf("Verzeichnis nach Stop noch da: %v", err)
	}
	if _, err := m.Segment(context.Background(), s.ID, 1); err != ErrNoSession {
		t.Fatalf("Segment nach Stop: %v", err)
	}
}

func TestCPUBusy(t *testing.T) {
	src := makeGOPVideo(t, t.TempDir(), "mkv")
	v := probed(t, src)
	m := newManager(t)
	if m.CPUBusy() {
		t.Fatal("ohne Sitzung beschäftigt")
	}
	s, err := m.Start(context.Background(), v, src, Decision{Mode: ModeRemux, CopyAudio: true})
	if err != nil {
		t.Fatal(err)
	}
	if s.D.Mode != ModeRemux || len(s.Starts) < 4 {
		t.Fatalf("remux erwartet: %+v %v", s.D, s.Starts)
	}
	if m.CPUBusy() {
		t.Fatal("remux gilt als CPU-Umwandlung")
	}
	s, err = m.Start(context.Background(), v, src, cpuTranscode)
	if err != nil {
		t.Fatal(err)
	}
	if !m.CPUBusy() {
		t.Fatal("CPU-Umwandlung nicht erkannt")
	}
	m.Stop(s.ID)
	if m.CPUBusy() {
		t.Fatal("nach Stop noch beschäftigt")
	}
}

func TestRemuxWithoutKeyframesFallsBackToTranscode(t *testing.T) {
	src := makeGOPVideo(t, t.TempDir(), "mkv")
	v := probed(t, src)
	m := newManager(t)
	// Ein ffprobe, das keine Schlüsselbilder liefert.
	fake := filepath.Join(t.TempDir(), "ffprobe")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.FFprobe = fake
	v.Info.Width, v.Info.Height = 3840, 2160
	s, err := m.Start(context.Background(), v, src, Decision{Mode: ModeRemux, CopyAudio: true})
	if err != nil {
		t.Fatal(err)
	}
	want := Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: true, MaxHeight: 1080}
	if s.D != want {
		t.Fatalf("Entscheidung %+v, erwartet %+v", s.D, want)
	}
	if len(s.Starts) != 5 || s.Starts[1] != 6 {
		t.Fatalf("festes Raster erwartet: %v", s.Starts)
	}
}

func TestPrepareClearsTmpDir(t *testing.T) {
	m := newManager(t)
	old := filepath.Join(m.TmpDir, "alt")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.Prepare(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("alte Daten noch da: %v", err)
	}
	if st, err := os.Stat(m.TmpDir); err != nil || !st.IsDir() {
		t.Fatalf("TmpDir fehlt: %v", err)
	}
}

func TestSessionIDsRandom(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := newSessionID()
		if len(id) != 32 || seen[id] {
			t.Fatalf("ID %q", id)
		}
		if _, err := strconv.ParseUint(id[:16], 16, 64); err != nil {
			t.Fatalf("ID nicht hexadezimal: %q", id)
		}
		seen[id] = true
	}
}

func TestConcurrentStartsLeaveOneSession(t *testing.T) {
	src := makeGOPVideo(t, t.TempDir(), "mkv")
	v := probed(t, src)
	m := newManager(t)
	// Ein langsames ffprobe öffnet das Zeitfenster zwischen StopAll und dem Eintragen.
	fake := filepath.Join(t.TempDir(), "ffprobe")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nsleep 0.5\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.FFprobe = fake

	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.Start(context.Background(), v, src, Decision{Mode: ModeRemux}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	m.mu.Lock()
	n := len(m.sessions)
	m.mu.Unlock()
	if n != 1 {
		t.Fatalf("%d Sitzungen, erwartet 1", n)
	}
	dirs, err := os.ReadDir(m.TmpDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 1 {
		t.Errorf("%d Sitzungsordner, erwartet 1", len(dirs))
	}
}

// failingFFmpeg schreibt Segment-Attrappen: ab 0 bricht es nach Segment 2 mit Fehler ab,
// ab 2 scheitert es sofort, sonst liefert es zwei Segmente und endet sauber.
const failingFFmpeg = `prev=
for a; do
	[ "$prev" = "-segment_start_number" ] && n=$a
	prev=$a
	last=$a
done
dir=$(dirname "$last")
case $n in
0) for i in 0 1 2; do echo x > "$dir/$i.ts"; done; exit 1 ;;
2) exit 1 ;;
*) echo x > "$dir/$n.ts"; echo x > "$dir/$((n+1)).ts"; exit 0 ;;
esac
`

func TestSeekAfterFailedRunRestarts(t *testing.T) {
	src, v := makeLongVideo(t)
	m := newManager(t)
	m.FFmpeg = fakeFFmpeg(t, failingFFmpeg)
	s, err := m.Start(context.Background(), v, src, cpuTranscode)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Starts) < 8 {
		t.Fatalf("zu wenige Segmente: %d", len(s.Starts))
	}
	mustSegment(t, m, s.ID, 0)
	// Der Lauf ab 0 ist bei Segment 2 gescheitert. Spulen dahinter startet neu.
	mustSegment(t, m, s.ID, 5)
	// Fertige Segmente des gescheiterten Laufs bleiben abrufbar.
	mustSegment(t, m, s.ID, 1)
	// Scheitert ein Neustart genau am angefragten Segment, kommt ein Fehler statt endloser Neustarts.
	if _, err := m.Segment(context.Background(), s.ID, 2); err == nil {
		t.Fatal("Fehler für dauerhaft kaputtes Segment 2 erwartet")
	}
}
