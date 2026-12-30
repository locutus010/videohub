package playback

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/locutus010/videohub/internal/db"
)

const (
	// lookahead: so viele Segmente hinter dem gerade geschriebenen wartet eine Anfrage
	// auf den laufenden ffmpeg, statt ihn neu zu starten.
	lookahead   = 5
	segmentWait = 30 * time.Second
	killGrace   = 3 * time.Second
	pollEvery   = 100 * time.Millisecond

	// maxAhead: so viele Segmente darf ffmpeg der letzten Anfrage voraus sein, dann wird
	// er angehalten; ab resumeAhead läuft er weiter. keepBehind: so viele Segmente hinter
	// der letzten Anfrage bleiben liegen, ältere werden gelöscht.
	maxAhead    = 20
	resumeAhead = 15
	keepBehind  = 10
	governEvery = 250 * time.Millisecond

	// maxCopySegment: AV1 kann beliebig große Abstände zwischen Schlüsselbildern haben. Würde
	// ein Segment beim Umverpacken länger (Sekunden), wird stattdessen umgewandelt.
	maxCopySegment = 30.0
)

var (
	ErrNoSession = errors.New("Abspielsitzung nicht gefunden")
	ErrNoSegment = errors.New("Segment nicht gefunden")
)

// Manager verwaltet die HLS-Sitzungen. Es gibt höchstens eine Sitzung (ein Nutzer).
type Manager struct {
	FFmpeg, FFprobe, TmpDir string
	GPU                     bool
	IdleTimeout             time.Duration // Sitzungen ohne Anfrage so lange werden beendet
	Log                     *slog.Logger

	startMu  sync.Mutex // reiht Start-Aufrufe hintereinander: nie zwei Sitzungen gleichzeitig
	mu       sync.Mutex
	sessions map[string]*Session
}

// Session ist eine HLS-Sitzung zu einem Video.
type Session struct {
	ID     string
	D      Decision
	Starts []float64

	video      db.Video
	videoStart float64 // Beginn der Videospur (nur Remux), siehe CmdInput.VideoStart
	src        string
	dir        string

	lastUsed atomic.Int64 // Unix-Nanosekunden der letzten Anfrage

	mu      sync.Mutex // schützt alles darunter
	proc    *ffmpegRun
	done    map[int]bool // fertige Segmente früherer, beendeter Läufe
	lastReq int          // zuletzt angefragtes Segment (Wiedergabeposition)
	closed  bool
}

// ffmpegRun ist ein ffmpeg-Prozess, der die Segmente ab from schreibt.
type ffmpegRun struct {
	cmd    *exec.Cmd
	from   int
	exited chan struct{} // wird nach Wait geschlossen
	err    error         // gültig nach exited
	stderr *bytes.Buffer
	cur    int  // bekannter Schreibstand, nur aufsteigend (siehe writing)
	pruned int  // Segmente dieses Laufs unter pruned sind bereits gelöscht
	paused bool // per SIGSTOP angehalten
}

func (r *ffmpegRun) hasExited() bool {
	select {
	case <-r.exited:
		return true
	default:
		return false
	}
}

func (r *ffmpegRun) exitedCleanly() bool { return r.hasExited() && r.err == nil }

func (m *Manager) logger() *slog.Logger {
	if m.Log != nil {
		return m.Log
	}
	return slog.Default()
}

func newSessionID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand schlägt unter Linux nicht fehl
	}
	return hex.EncodeToString(b)
}

// Prepare leert TmpDir (Reste eines früheren Programmlaufs) und legt es neu an.
func (m *Manager) Prepare() error {
	if err := os.RemoveAll(m.TmpDir); err != nil {
		return fmt.Errorf("Zwischenspeicher %s leeren: %w", m.TmpDir, err)
	}
	return os.MkdirAll(m.TmpDir, 0o755)
}

// Run beendet im Hintergrund Sitzungen, die seit IdleTimeout keine Anfrage hatten.
// Endet ctx, werden alle Sitzungen beendet; Run kehrt erst danach zurück.
func (m *Manager) Run(ctx context.Context) {
	tick := min(max(m.IdleTimeout/4, 100*time.Millisecond), 5*time.Second)
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			m.StopAll()
			return
		case <-t.C:
			m.stopIdle()
		}
	}
}

func (m *Manager) stopIdle() {
	if m.IdleTimeout <= 0 {
		return
	}
	m.mu.Lock()
	var idle []string
	for id, s := range m.sessions {
		if time.Since(time.Unix(0, s.lastUsed.Load())) > m.IdleTimeout {
			idle = append(idle, id)
		}
	}
	m.mu.Unlock()
	for _, id := range idle {
		m.logger().Info("Abspielsitzung ohne Anfrage beendet", "sitzung", id)
		m.Stop(id)
	}
}

// Start legt eine neue Sitzung an und beendet vorher alle anderen. ffmpeg startet
// erst mit der ersten Segment-Anfrage.
func (m *Manager) Start(ctx context.Context, v db.Video, absPath string, d Decision) (*Session, error) {
	if d.Mode != ModeRemux && d.Mode != ModeTranscode {
		return nil, fmt.Errorf("Abspielart %q braucht keine Sitzung", d.Mode)
	}
	m.startMu.Lock()
	defer m.startMu.Unlock()
	m.StopAll()

	var kf []float64
	if d.Mode == ModeRemux {
		var err error
		kf, err = Keyframes(ctx, m.FFprobe, absPath)
		if err != nil || len(kf) == 0 {
			// Ohne Schlüsselbilder lässt sich nicht verlustfrei schneiden.
			m.logger().Warn("Keine Schlüsselbilder gefunden, wandle stattdessen um", "id", v.ID, "datei", v.RelPath, "fehler", err)
			d, kf = cpuFallback(v, d), nil
		}
	}
	s := &Session{
		ID: newSessionID(), D: d, Starts: PlanSegments(v.Info.Duration, kf, SegmentTarget),
		video: v, src: absPath, done: map[int]bool{},
	}
	if len(kf) > 0 {
		s.videoStart = kf[0]
	}
	s.touch()
	s.dir = filepath.Join(m.TmpDir, s.ID)
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, fmt.Errorf("Sitzungsordner anlegen: %w", err)
	}
	if s.D.FMP4 {
		var err error
		if l := longestSegment(s.Starts, v.Info.Duration); l > maxCopySegment {
			err = fmt.Errorf("Schlüsselbilder bis zu %.0f s auseinander", l)
		} else {
			err = m.writeHead(ctx, s)
		}
		if err != nil {
			if ctx.Err() != nil {
				_ = os.RemoveAll(s.dir)
				return nil, ctx.Err()
			}
			m.logger().Warn("Umverpacken nicht möglich, wandle stattdessen um", "id", v.ID, "datei", v.RelPath, "fehler", err)
			s.D, s.videoStart = cpuFallback(v, d), 0
			s.Starts = PlanSegments(v.Info.Duration, nil, SegmentTarget)
		}
	}
	m.mu.Lock()
	if m.sessions == nil {
		m.sessions = map[string]*Session{}
	}
	m.sessions[s.ID] = s
	m.mu.Unlock()
	m.logger().Info("Abspielsitzung gestartet", "sitzung", s.ID, "id", v.ID, "art", s.D.Mode, "encoder", s.D.Encoder, "segmente", len(s.Starts))
	return s, nil
}

// cpuFallback ersetzt ein Umverpacken, das nicht geht, durch Umwandeln auf dem Prozessor.
func cpuFallback(v db.Video, d Decision) Decision {
	f := Decision{Mode: ModeTranscode, Encoder: EncoderCPU, CopyAudio: d.CopyAudio}
	if v.Info.Is4K() {
		f.MaxHeight = 1080
	}
	return f
}

// writeHead erzeugt den gemeinsamen Kopf der fMP4-Segmente (initPath).
func (m *Manager) writeHead(ctx context.Context, s *Session) error {
	// Eigener Ordner: das angefangene Segment dieses Laufs darf nicht als Segment 0 gelten.
	tmp := filepath.Join(s.dir, "kopf")
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	args, err := BuildHeadArgs(CmdInput{FFmpeg: m.FFmpeg, Src: s.src, OutDir: tmp, Info: s.video.Info, D: s.D, VideoStart: s.videoStart})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, segmentWait)
	defer cancel()
	if out, err := exec.CommandContext(ctx, m.FFmpeg, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("MP4-Kopf erzeugen: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return os.Rename(filepath.Join(tmp, headFile), s.initPath())
}

func (s *Session) initPath() string { return filepath.Join(s.dir, "init.mp4") }

// Init liefert den Pfad des gemeinsamen Kopfs der fMP4-Segmente.
func (m *Manager) Init(id string) (string, error) {
	s, err := m.session(id)
	if err != nil {
		return "", err
	}
	if !s.D.FMP4 {
		return "", ErrNoSegment
	}
	return s.initPath(), nil
}

// session sucht die Sitzung und vermerkt die Anfrage.
func (m *Manager) session(id string) (*Session, error) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return nil, ErrNoSession
	}
	s.touch()
	return s, nil
}

func (s *Session) touch() { s.lastUsed.Store(time.Now().UnixNano()) }

// Playlist liefert die HLS-Playlist der Sitzung.
func (m *Manager) Playlist(id string) (string, error) {
	s, err := m.session(id)
	if err != nil {
		return "", err
	}
	base, initURL := "/api/hls/"+s.ID+"/", ""
	if s.D.FMP4 {
		initURL = base + "init.mp4"
	}
	return Playlist(s.Starts, s.video.Info.Duration, initURL, func(i int) string {
		return base + strconv.Itoa(i) + segExt(s.D)
	}), nil
}

// Segment liefert den Pfad des fertigen Segments n und startet ffmpeg bei Bedarf
// (neu). Es wartet höchstens 30 s.
func (m *Manager) Segment(ctx context.Context, id string, n int) (string, error) {
	s, err := m.session(id)
	if err != nil {
		return "", err
	}
	if n < 0 || n >= len(s.Starts) {
		return "", ErrNoSegment
	}
	ctx, cancel := context.WithTimeout(ctx, segmentWait)
	defer cancel()
	for {
		path, err := m.segmentStep(s, n)
		if path != "" || err != nil {
			s.touch()
			return path, err
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("Segment %d nicht rechtzeitig fertig: %w", n, ctx.Err())
		case <-time.After(pollEvery):
		}
	}
}

// segmentStep prüft einmal, ob n fertig ist, und startet ffmpeg neu, wenn der
// laufende Prozess n nicht bald liefert. "" ohne Fehler heißt: weiter warten.
func (m *Manager) segmentStep(s *Session, n int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", ErrNoSession
	}
	s.lastReq = n
	s.govern()
	if s.ready(n) {
		return s.segPath(n), nil
	}
	p := s.proc
	if p != nil && p.from == n && p.hasExited() {
		// Ein Lauf genau ab n ist vorbei, ohne n zu liefern: ein weiterer Neustart an
		// derselben Stelle hilft nicht. Liegt n anderswo (etwa hinter der Stelle, an der
		// ein früherer Lauf scheiterte), wird unten ab n neu gestartet.
		return "", fmt.Errorf("ffmpeg (ab Segment %d) beendet ohne Segment %d: %v: %s",
			p.from, n, p.err, strings.TrimSpace(p.stderr.String()))
	}
	if p != nil && !p.hasExited() && n >= p.from {
		// Liegt n hinter dem Schreibstand und ist nicht fertig, wurde es aufgeräumt: neu starten.
		if cur := s.writing(); n >= cur && n <= cur+lookahead {
			return "", nil
		}
	}
	return "", m.restart(s, n)
}

func (s *Session) segPath(n int) string { return filepath.Join(s.dir, strconv.Itoa(n)+segExt(s.D)) }

func (s *Session) exists(n int) bool {
	_, err := os.Stat(s.segPath(n))
	return err == nil
}

// ready: Segment n ist vollständig. Ein Segment des laufenden Prozesses ist fertig, sobald
// das nächste begonnen hat oder der Prozess fehlerfrei endete.
func (s *Session) ready(n int) bool {
	if s.done[n] {
		return true
	}
	p := s.proc
	return p != nil && n >= p.from && s.exists(n) && (s.exists(n+1) || p.exitedCleanly())
}

// writing ist das Segment, das der laufende Prozess gerade schreibt (oder als Nächstes).
// ffmpeg schreibt die Segmente der Reihe nach; der Stand wird daher nur fortgeschrieben.
func (s *Session) writing() int {
	p := s.proc
	for s.exists(p.cur + 1) {
		p.cur++
	}
	return p.cur
}

// govern hält ffmpeg an, wenn er der Wiedergabe mehr als maxAhead Segmente voraus ist,
// lässt ihn ab resumeAhead weiterlaufen und löscht Segmente, die mehr als keepBehind
// hinter der Wiedergabe liegen. So belegt eine Sitzung nur wenige Segmente auf der Platte.
// Aufruf mit s.mu.
func (s *Session) govern() {
	limit := s.lastReq - keepBehind
	for k := range s.done {
		if k < limit {
			_ = os.Remove(s.segPath(k))
			delete(s.done, k)
		}
	}
	p := s.proc
	if p == nil {
		return
	}
	cur := s.writing()
	for k := max(p.pruned, p.from); k < min(limit, cur); k++ {
		_ = os.Remove(s.segPath(k))
		p.pruned = k + 1
	}
	if p.hasExited() {
		return
	}
	switch {
	case !p.paused && cur > s.lastReq+maxAhead:
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGSTOP)
		p.paused = true
	case p.paused && cur <= s.lastReq+resumeAhead:
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGCONT)
		p.paused = false
	}
}

// governLoop ruft govern regelmäßig auf, solange r der laufende Prozess der Sitzung ist.
func (s *Session) governLoop(r *ffmpegRun) {
	t := time.NewTicker(governEvery)
	defer t.Stop()
	for {
		select {
		case <-r.exited:
			return
		case <-t.C:
		}
		s.mu.Lock()
		if s.closed || s.proc != r {
			s.mu.Unlock()
			return
		}
		s.govern()
		s.mu.Unlock()
	}
}

// restart beendet den laufenden ffmpeg und startet ihn ab Segment from neu.
func (m *Manager) restart(s *Session, from int) error {
	s.stopProc()
	for k := from; k < len(s.Starts); k++ {
		delete(s.done, k)
		_ = os.Remove(s.segPath(k))
	}
	args, err := BuildArgs(CmdInput{FFmpeg: m.FFmpeg, Src: s.src, OutDir: s.dir, Info: s.video.Info, D: s.D, Starts: s.Starts, From: from, VideoStart: s.videoStart})
	if err != nil {
		return err
	}
	cmd := exec.Command(m.FFmpeg, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r := &ffmpegRun{cmd: cmd, from: from, cur: from, pruned: from, exited: make(chan struct{}), stderr: &bytes.Buffer{}}
	cmd.Stderr = &limitedWriter{buf: r.stderr, max: 4096}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg starten: %w", err)
	}
	go func() {
		r.err = cmd.Wait()
		close(r.exited)
	}()
	s.proc = r
	go s.governLoop(r)
	m.logger().Debug("ffmpeg gestartet", "sitzung", s.ID, "ab", from, "pid", cmd.Process.Pid)
	return nil
}

// stopProc beendet den laufenden ffmpeg, merkt sich dessen fertige Segmente und
// löscht das unvollständige. Aufruf mit s.mu.
func (s *Session) stopProc() {
	p := s.proc
	if p == nil {
		return
	}
	clean := p.exitedCleanly()
	if !clean {
		killGroup(p)
	}
	// Ab pruned (davor ist aufgeräumt) bis zum letzten geschriebenen Segment.
	for k, cur := max(p.pruned, p.from), s.writing(); k <= cur && k < len(s.Starts); k++ {
		if !s.exists(k) {
			continue
		}
		if clean || s.exists(k+1) {
			s.done[k] = true
		} else {
			_ = os.Remove(s.segPath(k)) // abgebrochen, unvollständig
		}
	}
	s.proc = nil
}

// killGroup schickt der Prozessgruppe SIGTERM, nach 3 s SIGKILL, und wartet auf das Ende.
func killGroup(p *ffmpegRun) {
	if p.hasExited() {
		return
	}
	pgid := p.cmd.Process.Pid
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	_ = syscall.Kill(-pgid, syscall.SIGCONT) // ein angehaltener Prozess verarbeitet SIGTERM erst danach
	select {
	case <-p.exited:
		return
	case <-time.After(killGrace):
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	<-p.exited
}

// pid des laufenden ffmpeg (0 ohne Prozess); für Tests.
func (s *Session) pid() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc == nil {
		return 0
	}
	return s.proc.cmd.Process.Pid
}

// Stop beendet die Sitzung: ffmpeg wird beendet, der Sitzungsordner gelöscht.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	if s.proc != nil {
		killGroup(s.proc)
		s.proc = nil
	}
	s.mu.Unlock()
	if err := os.RemoveAll(s.dir); err != nil {
		m.logger().Warn("Sitzungsordner löschen fehlgeschlagen", "ordner", s.dir, "fehler", err)
	}
}

// StopAll beendet alle Sitzungen.
func (m *Manager) StopAll() { m.stopWhere(func(*Session) bool { return true }) }

// StopVideo beendet die Sitzungen zu einem Video.
func (m *Manager) StopVideo(id int64) {
	m.stopWhere(func(s *Session) bool { return s.video.ID == id })
}

func (m *Manager) stopWhere(match func(*Session) bool) {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id, s := range m.sessions {
		if match(s) {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
}

// CPUBusy ist wahr, solange eine Sitzung auf dem Prozessor umwandelt.
func (m *Manager) CPUBusy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if s.D.Mode == ModeTranscode && s.D.Encoder == EncoderCPU {
			return true
		}
	}
	return false
}

// limitedWriter behält höchstens max Bytes (für Fehlermeldungen von ffmpeg).
type limitedWriter struct {
	buf *bytes.Buffer
	max int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if room := w.max - w.buf.Len(); room > 0 {
		w.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
