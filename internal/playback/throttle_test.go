package playback

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// steadyFFmpeg schreibt ab -segment_start_number alle 50 ms ein Segment, bis 99.
const steadyFFmpeg = `prev=
for a; do
	[ "$prev" = "-segment_start_number" ] && n=$a
	prev=$a
	last=$a
done
dir=$(dirname "$last")
i=$n
while [ $i -lt 100 ]; do echo x > "$dir/$i.ts"; i=$((i+1)); sleep 0.05; done
`

// slack: so viele Segmente schreibt steadyFFmpeg zwischen zwei Prüfungen der Bremse.
const slack = int(governEvery/(50*time.Millisecond)) + 1

// longSession startet eine Umwandlung mit 100 geplanten Segmenten und steadyFFmpeg.
func longSession(t *testing.T) (*Manager, *Session) {
	t.Helper()
	src := makeGOPVideo(t, t.TempDir(), "mkv")
	v := probed(t, src)
	v.Info.Duration = 600
	m := newManager(t)
	m.FFmpeg = fakeFFmpeg(t, steadyFFmpeg)
	s, err := m.Start(context.Background(), v, src, cpuTranscode)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Starts) != 100 {
		t.Fatalf("%d Segmente geplant, erwartet 100", len(s.Starts))
	}
	return m, s
}

// segmentFiles liefert die Nummern der vorhandenen Segmentdateien.
func segmentFiles(t *testing.T, dir string) map[int]bool {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int]bool{}
	for _, e := range es {
		if n, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".ts")); err == nil {
			got[n] = true
		}
	}
	return got
}

func maxSegment(files map[int]bool) int {
	m := -1
	for n := range files {
		m = max(m, n)
	}
	return m
}

// procState liefert den Zustand aus /proc/<pid>/stat ("T" = angehalten).
func procState(t *testing.T, pid int) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return ""
	}
	f := strings.Fields(string(b)[strings.LastIndexByte(string(b), ')')+1:])
	return f[0]
}

func TestFFmpegPausesFarAheadAndResumes(t *testing.T) {
	m, s := longSession(t)
	mustSegment(t, m, s.ID, 0)
	time.Sleep(2500 * time.Millisecond) // ungebremst wären jetzt etwa 50 Segmente geschrieben
	if top := maxSegment(segmentFiles(t, s.dir)); top > maxAhead+slack {
		t.Fatalf("ffmpeg ist bis Segment %d vorausgelaufen, erlaubt etwa %d", top, maxAhead)
	}
	if st := procState(t, s.pid()); st != "T" {
		t.Errorf("ffmpeg nicht angehalten, Zustand %q", st)
	}

	mustSegment(t, m, s.ID, 30)
	time.Sleep(2500 * time.Millisecond)
	files := segmentFiles(t, s.dir)
	if top := maxSegment(files); top < 30+maxAhead || top > 30+maxAhead+slack {
		t.Errorf("nach Anfrage 30 bis Segment %d geschrieben, erwartet etwa %d", top, 30+maxAhead)
	}
	for n := range files {
		if n < 30-keepBehind {
			t.Errorf("Segment %d liegt weit hinter der Wiedergabe und wurde nicht gelöscht", n)
		}
	}
}

func TestDeletedSegmentIsRegenerated(t *testing.T) {
	m, s := longSession(t)
	mustSegment(t, m, s.ID, 0)
	mustSegment(t, m, s.ID, 30)
	time.Sleep(time.Second)
	if segmentFiles(t, s.dir)[2] {
		t.Fatal("Segment 2 sollte aufgeräumt sein")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := m.Segment(ctx, s.ID, 2); err != nil {
		t.Fatalf("aufgeräumtes Segment nicht neu erzeugt: %v", err)
	}
}

func TestStopEndsPausedFFmpegQuickly(t *testing.T) {
	m, s := longSession(t)
	mustSegment(t, m, s.ID, 0)
	time.Sleep(2500 * time.Millisecond)
	pid := s.pid()
	if procState(t, pid) != "T" {
		t.Fatal("ffmpeg nicht angehalten")
	}
	began := time.Now()
	m.Stop(s.ID)
	if d := time.Since(began); d > killGrace/2 {
		t.Errorf("Beenden dauerte %v: angehaltener Prozess reagiert nicht auf SIGTERM", d)
	}
	if pidAlive(pid) {
		t.Error("ffmpeg läuft noch")
	}
}
