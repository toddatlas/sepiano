package deck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"sepiano/host"
	"sepiano/se"
	"sepiano/sim"
)

// fixture runs a deck against a fast simulated instrument.
type fixture struct {
	t      *testing.T
	inst   *sim.Instrument
	d      *Deck
	dir    string
	mu     sync.Mutex
	saved  []string // pieces imported by OnRecorded
	lastKB *se.KB   // the last recording's key stream
	levels []int
	events []Event
}

func newFixture(t *testing.T, tweak func(*sim.Instrument), configure ...func(*Config)) *fixture {
	inst := sim.New()
	inst.Baud = 1_000_000 // ~100 KB/s: uploads take a few ms
	inst.Speed = 10
	if tweak != nil {
		tweak(inst)
	}
	f := &fixture{t: t, inst: inst, dir: t.TempDir()}
	cfg := Config{
		Connect: func(ctx context.Context, o host.ConnectOptions) (*host.Conn, error) {
			p, err := inst.Dial()
			if err != nil {
				return nil, err
			}
			return host.ConnectOn(ctx, p, inst.Baud, o)
		},
		Port:       "sim",
		Simulated:  true,
		Player:     func() (*host.Program, error) { return sim.PlayerProgram(), nil },
		Recorder:   func() (*host.Program, error) { return sim.RecorderProgram(), nil },
		StagingDir: t.TempDir(),
		OnRecorded: func(dir, name, title string) (string, string, error) {
			p, err := se.Load(filepath.Join(dir, name))
			if err != nil {
				return "", "", err
			}
			f.mu.Lock()
			f.saved = append(f.saved, title)
			f.lastKB = p.KB
			f.mu.Unlock()
			if title == "Faulty" {
				return "newpiece", "readings lost", nil
			}
			return "newpiece", "", nil
		},
		OnLevel: func(l int) {
			f.mu.Lock()
			f.levels = append(f.levels, l)
			f.mu.Unlock()
		},
		ConfirmTimeout: 2 * time.Second,
		RetryMin:       100 * time.Millisecond,
		RetryMax:       300 * time.Millisecond,
		Log:            t.Logf,
	}
	for _, c := range configure {
		c(&cfg)
	}
	f.d = New(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ev, unsub := f.d.Subscribe()
	go func() {
		for e := range ev {
			f.mu.Lock()
			f.events = append(f.events, e)
			f.mu.Unlock()
		}
	}()
	go func() { f.d.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; unsub() })
	f.wait(Idle, 5*time.Second)
	return f
}

// wait polls until the deck reaches state s.
func (f *fixture) wait(s State, timeout time.Duration) Status {
	f.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		st := f.d.Status()
		if st.State == s {
			return st
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("waited %v for %s; state is %s (%q)", timeout, s, st.State, st.Message)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fixture) ctx() context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	f.t.Cleanup(cancel)
	return ctx
}

// piece writes a performance of the given length (in piano seconds) and
// returns a job for it.
func (f *fixture) piece(seconds int) Job {
	f.t.Helper()
	p := sim.Phrase(uint32(seconds * se.TicksPerSecond))
	base := filepath.Join(f.dir, "TESTPIEC")
	if err := p.Save(base); err != nil {
		f.t.Fatal(err)
	}
	return Job{Piece: PieceRef{ID: "testpiec", Title: "Test"}, Dir: f.dir, Name: "TESTPIEC", Duration: p.Duration()}
}

func (f *fixture) sawNotice(sub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range f.events {
		if n, ok := e.Data.(Notice); ok && e.Type == "notice" && strings.Contains(n.Text, sub) {
			return true
		}
	}
	return false
}

func TestPlayPauseResumeLevelStop(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.d.Play(f.ctx(), f.piece(120)); err != nil {
		t.Fatal(err)
	}
	st := f.wait(Playing, 5*time.Second)
	if st.Piece == nil || st.Piece.ID != "testpiec" || st.DurationMs != 120000 || !strings.Contains(st.Program, "PLAYER") {
		t.Fatalf("status %+v", st)
	}
	time.Sleep(500 * time.Millisecond) // 5 s of piano time at Speed 10
	if p := f.d.Status().PositionMs; p < 2000 || p > 9000 {
		t.Fatalf("position %d ms after 5 piano seconds", p)
	}

	if err := f.d.Pause(f.ctx()); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.State != Paused {
		t.Fatalf("after pause: %s", st.State)
	}
	time.Sleep(300 * time.Millisecond) // let the position catch up (sampled every 200 ms)
	held := f.d.Status().PositionMs
	time.Sleep(400 * time.Millisecond)
	if p := f.d.Status().PositionMs; p-held > 300 {
		t.Fatalf("position moved while paused: %d -> %d", held, p)
	}
	if err := f.d.Resume(f.ctx()); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.State != Playing {
		t.Fatalf("after resume: %s", st.State)
	}

	if err := f.d.ChangeLevel(f.ctx(), -1); err != nil {
		t.Fatal(err)
	}
	if err := f.d.SetLevel(f.ctx(), -3); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.Level != -3 || st.TargetLevel != -3 {
		t.Fatalf("level %d target %d", st.Level, st.TargetLevel)
	}
	if err := f.d.ChangeLevel(f.ctx(), +1); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.Level != -2 {
		t.Fatalf("level %d after +1", st.Level)
	}

	if err := f.d.Restart(f.ctx()); err != nil {
		t.Fatal(err)
	}
	if err := f.d.Stop(f.ctx()); err != nil {
		t.Fatal(err)
	}
	st = f.wait(Idle, 5*time.Second)
	if st.Piece != nil || st.Level != -2 || st.TargetLevel != -2 {
		t.Fatalf("idle status %+v", st)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.levels) == 0 || f.levels[len(f.levels)-1] != -2 {
		t.Fatalf("persisted levels %v", f.levels)
	}
}

func TestLevelAppliedAtStartAndFloor(t *testing.T) {
	f := newFixture(t, func(i *sim.Instrument) { i.MinLevel = -3 }, func(c *Config) { c.PlayerLevel = true }) // the player's own level
	if err := f.d.SetLevel(f.ctx(), -6); err != nil {                                                         // idle: remembered
		t.Fatal(err)
	}
	if st := f.d.Status(); st.TargetLevel != -6 || st.Level != -6 {
		t.Fatalf("idle level %+v", st)
	}
	f.d.Play(f.ctx(), f.piece(60))
	f.wait(Playing, 5*time.Second)
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := f.d.Status()
		if st.MinLevel != nil {
			if *st.MinLevel != -3 || st.Level != -3 || st.TargetLevel != -3 {
				t.Fatalf("floor: %+v", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("level never reached the floor: %+v", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := f.d.ChangeLevel(f.ctx(), -1); err != nil { // below the floor: clamped
		t.Fatal(err)
	}
	if st := f.d.Status(); st.TargetLevel != -3 {
		t.Fatalf("target %d below the floor", st.TargetLevel)
	}
	f.d.Stop(f.ctx())
	f.wait(Idle, 5*time.Second)
}

func TestEndOfPerformance(t *testing.T) {
	f := newFixture(t, nil)
	f.d.Play(f.ctx(), f.piece(3))
	f.wait(Playing, 5*time.Second)
	st := f.wait(Idle, 5*time.Second)
	if st.Piece != nil || st.Message != "" {
		t.Fatalf("after the end: %+v", st)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var sawEnd, sawFull bool
	for _, e := range f.events {
		if e.Type == "console" && e.Data.(map[string]string)["line"] == "END OF PERFORMANCE" {
			sawEnd = true
		}
		if s, ok := e.Data.(Status); ok && s.State == Stopping && s.PositionMs == s.DurationMs {
			sawFull = true
		}
	}
	if !sawEnd || !sawFull {
		t.Fatalf("end seen %v, full progress seen %v", sawEnd, sawFull)
	}
}

func TestPlayWhilePlayingSwitchesPiece(t *testing.T) {
	f := newFixture(t, nil)
	f.d.Play(f.ctx(), f.piece(60))
	f.wait(Playing, 5*time.Second)
	j := f.piece(60)
	j.Piece = PieceRef{ID: "second", Title: "Second"}
	if err := f.d.Play(f.ctx(), j); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := f.d.Status()
		if st.State == Playing && st.Piece != nil && st.Piece.ID == "second" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("second piece never played: %+v", st)
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.d.Stop(f.ctx())
	f.wait(Idle, 5*time.Second)
}

func TestRecording(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.d.Arm(f.ctx(), "Sunday practice"); err != nil {
		t.Fatal(err)
	}
	st := f.wait(Armed, 5*time.Second)
	if st.RecordingTitle != "Sunday practice" || !strings.Contains(st.Program, "RECORDER") {
		t.Fatalf("armed: %+v", st)
	}
	// The recorder prints all its prompts when armed, "DEPRESS ENTER TO END
	// RECORDING" included: that must not count as recording.
	time.Sleep(300 * time.Millisecond)
	if st := f.d.Status(); st.State != Armed {
		t.Fatalf("still armed? %s", st.State)
	}
	if err := f.d.StartRecording(f.ctx()); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.State != Recording {
		t.Fatalf("after start: %s", st.State)
	}
	time.Sleep(600 * time.Millisecond) // 6 piano seconds
	// The timer counts real time from START RECORDING: the real piano's clock
	// gave no usable position while recording (2026-11-24).
	if ms := f.d.Status().PositionMs; ms < 100 || ms > 2500 { // not stuck at 0, and not the simulator's 10× clock (6000)
		t.Errorf("recording position %d ms after 0.6 s", ms)
	}
	if err := f.d.StopRecording(f.ctx()); err != nil {
		t.Fatal(err)
	}
	f.wait(Idle, 5*time.Second)
	f.mu.Lock()
	saved := append([]string(nil), f.saved...)
	f.mu.Unlock()
	if len(saved) != 1 || saved[0] != "Sunday practice" {
		t.Fatalf("saved %v", saved)
	}
	if !f.sawNotice("Saved the recording") {
		t.Fatal("no notice for the saved recording")
	}
	f.mu.Lock()
	kb := f.lastKB
	f.mu.Unlock()
	if kb == nil || !strings.HasPrefix(kb.Text, "Sunday practice\r\nRecorded ") || kb.Format != 7 || kb.Model != 1 {
		t.Errorf("recorded header: %+v", kb)
	}
}

// TestRecordingRefused: with no recording type in the table, the recorder
// refuses, and the deck says why and goes back to idle.
// A warning about the recording itself follows the notice that it is saved.
func TestRecordingWarning(t *testing.T) {
	f := newFixture(t, nil)
	for _, title := range []string{"Sound", "Faulty"} {
		if err := f.d.Arm(f.ctx(), title); err != nil {
			t.Fatal(err)
		}
		f.wait(Armed, 5*time.Second)
		if err := f.d.StartRecording(f.ctx()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		if err := f.d.StopRecording(f.ctx()); err != nil {
			t.Fatal(err)
		}
		f.wait(Idle, 5*time.Second)
		if !f.sawNotice("Saved the recording “" + title + "”") {
			t.Fatalf("%s: no notice that it is saved", title)
		}
		if got, want := f.sawNotice("readings lost"), title == "Faulty"; got != want {
			t.Errorf("%s: warned %v, want %v", title, got, want)
		}
	}
}

func TestRecordingRefused(t *testing.T) {
	f := newFixture(t, func(in *sim.Instrument) { in.EEPROM[0x73C] = 0 })
	if err := f.d.Arm(f.ctx(), "x"); err != nil {
		t.Fatal(err)
	}
	f.wait(Idle, 5*time.Second)
	if !f.sawNotice("will not record") {
		t.Error("no notice for the refusal")
	}
}

func TestDiscardRecording(t *testing.T) {
	f := newFixture(t, nil)
	f.d.Arm(f.ctx(), "")
	f.wait(Armed, 5*time.Second)
	f.d.StartRecording(f.ctx())
	if err := f.d.Discard(f.ctx()); err != nil {
		t.Fatal(err)
	}
	f.wait(Idle, 5*time.Second)
	f.mu.Lock()
	n := len(f.saved)
	f.mu.Unlock()
	if n != 0 || !f.sawNotice("discarded") {
		t.Fatalf("saved %d, discard notice %v", n, f.sawNotice("discarded"))
	}
}

// TestInterlockFailure: the recorder checks the keyboard interlock as it
// starts, before it arms (record.exe calls FW#3 right after its banner).
func TestInterlockFailure(t *testing.T) {
	f := newFixture(t, func(i *sim.Instrument) { i.InterlockFailure = true })
	f.d.Arm(f.ctx(), "x")
	f.wait(Idle, 5*time.Second)
	if !f.sawNotice("INTERLOCK") {
		t.Fatal("no interlock notice")
	}
}

func TestPowerCycle(t *testing.T) {
	f := newFixture(t, nil)
	f.inst.SetPower(false)
	st := f.wait(Offline, 5*time.Second)
	if st.Online {
		t.Fatal("online while the piano is off")
	}
	if err := f.d.Arm(f.ctx(), ""); !errors.Is(err, ErrOffline) {
		t.Fatalf("arm while off: %v", err)
	}
	f.inst.SetPower(true)
	if st := f.wait(Idle, 5*time.Second); !st.Online {
		t.Fatal("idle but not online")
	}
}

func TestPowerCutWhilePlaying(t *testing.T) {
	f := newFixture(t, nil)
	f.d.Play(f.ctx(), f.piece(60))
	f.wait(Playing, 5*time.Second)
	f.inst.SetPower(false)
	f.wait(Fault, 5*time.Second)
	f.inst.SetPower(true)
	f.wait(Idle, 5*time.Second)
}

func TestCommandsInWrongState(t *testing.T) {
	f := newFixture(t, nil)
	for name, fn := range map[string]func(context.Context) error{
		"pause": f.d.Pause, "resume": f.d.Resume, "restart": f.d.Restart,
		"recstart": f.d.StartRecording, "recstop": f.d.StopRecording, "discard": f.d.Discard,
	} {
		if err := fn(f.ctx()); !errors.Is(err, ErrState) {
			t.Errorf("%s while idle: %v", name, err)
		}
	}
	if err := f.d.Stop(f.ctx()); err != nil {
		t.Errorf("stop while idle: %v", err)
	}
}

func TestParseLine(t *testing.T) {
	for line, want := range map[string]consoleEvent{
		"START PLAYING":                            evStart,
		"STOP PLAYING AT TIME=1:02.5":              evPause,
		"RESUME PLAYING":                           evResume,
		"QUIT PLAYING":                             evQuit,
		"RESTART PERFORMANCE":                      evRestart,
		"END OF PERFORMANCE":                       evEnd,
		"DEPRESS SPACE BAR TO STOP/RESUME PLAYING": evNone,
		"DEPRESS ENTER TO QUIT":                    evNone,
		"DEPRESS SPACE BAR TO START RECORDING":     evArmed,
		"DEPRESS ENTER TO END RECORDING":           evNone, // part of the armed prompts
		"START RECORDING":                          evRecording,
		"END OF RECORDING":                         evRecEnd,
		"DISCARD RECORDING":                        evDiscarded,
		"ILLEGAL RECORDING TYPE OR MODE":           evRecRefused,
		"KEYBOARD INTERLOCK FAILURE":               evInterlock,
	} {
		if got, _ := parseLine(line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
	for line, want := range map[string]int{"LEVEL=0 (NORMAL)": 0, "LEVEL=-3": -3, "LEVEL= -12": -12} {
		if ev, n := parseLine(line); ev != evLevel || n != want {
			t.Errorf("%q: %v %d", line, ev, n)
		}
	}
}

func TestLineWriter(t *testing.T) {
	var got []string
	w := &lineWriter{emit: func(s string) { got = append(got, s) }}
	w.Write([]byte("\r\nSTART PLA"))
	w.Write([]byte("YING\r\n\r\nEND OF PERFORMANCE\r\n"))
	if strings.Join(got, "|") != "START PLAYING|END OF PERFORMANCE" {
		t.Fatalf("%q", got)
	}
}

// A joined performance reports which of its tracks is playing.
func TestTracksFollowThePosition(t *testing.T) {
	f := newFixture(t, nil)
	j := f.piece(40)
	j.Piece = PieceRef{ID: "first", Title: "Aria"}
	j.Collection = &Collection{Kind: "album", ID: "Goldberg", Title: "Goldberg", Start: 0, Count: 2}
	j.Tracks = []TrackRef{
		{Piece: PieceRef{ID: "first", Title: "Aria"}, StartMs: 0, DurationMs: 10000},
		{Piece: PieceRef{ID: "second", Title: "Variation 1"}, StartMs: 10000, DurationMs: 30000},
	}
	if err := f.d.Play(f.ctx(), j); err != nil {
		t.Fatal(err)
	}
	st := f.wait(Playing, 5*time.Second)
	if st.TrackIndex != 0 || st.Piece == nil || st.Piece.ID != "first" || st.Collection == nil || len(st.Tracks) != 2 {
		t.Fatalf("at the start: %+v", st)
	}
	deadline := time.Now().Add(5 * time.Second) // 10 piano seconds take 1 s at Speed 10
	for {
		st = f.d.Status()
		if st.TrackIndex == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never reached the second track: %+v", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st.Piece == nil || st.Piece.ID != "second" || st.PositionMs < 10000 {
		t.Fatalf("second track: %+v", st)
	}
	f.d.Stop(f.ctx())
	if st := f.wait(Idle, 5*time.Second); st.Collection != nil || len(st.Tracks) != 0 {
		t.Fatalf("after stop: %+v", st)
	}
}

// TestUtility runs the simulated table retriever to its end, refuses play
// meanwhile, and returns to idle.
func TestUtility(t *testing.T) {
	f := newFixture(t, nil)
	path := filepath.Join(f.dir, "table.lut")
	done := make(chan UtilityResult, 1)
	go func() {
		done <- f.d.RunUtility(context.Background(), sim.RetrieverProgram(), path, 20*time.Second)
	}()
	f.wait(Working, 5*time.Second)
	err := f.d.Play(context.Background(), Job{Piece: PieceRef{ID: "x", Title: "x"}, Dir: f.dir, Name: "x"})
	if !errors.Is(err, ErrState) {
		t.Errorf("play during maintenance: %v, want ErrState", err)
	}
	r := <-done
	if r.Err != nil {
		t.Fatalf("utility: %v (console %q)", r.Err, r.Console)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(f.inst.EEPROM) {
		t.Errorf("retrieved %d bytes, not the instrument's table", len(got))
	}
	if !strings.Contains(strings.Join(r.Console, "\n"), "RETRIEVAL COMPLETE") {
		t.Errorf("console %q", r.Console)
	}
	f.wait(Idle, 5*time.Second)
	// A second run works too.
	r = f.d.RunUtility(context.Background(), sim.RetrieverProgram(), path, 20*time.Second)
	if r.Err != nil {
		t.Fatalf("second run: %v", r.Err)
	}
}

// TestNoDropWhileLoading: on 2026-11-24 a new preview, sent while the
// piano was still taking the player program, made the deck drop the link
// mid-upload, and the piano took no program after that until it was
// switched off and on. A new piece, or Stop, while the player loads must
// wait for it to start, then quit it with Enter.
func TestNoDropWhileLoading(t *testing.T) {
	f := newFixture(t, func(in *sim.Instrument) {
		in.Baud = 115200 // the upload takes most of a second
		in.WedgeOnDrop = true
	})
	first := f.piece(60)
	if err := f.d.Play(f.ctx(), first); err != nil {
		t.Fatal(err)
	}
	f.wait(Loading, time.Second)
	time.Sleep(100 * time.Millisecond) // mid-upload
	second := first
	second.Piece = PieceRef{ID: "second", Title: "Second"}
	if err := f.d.Play(f.ctx(), second); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		st := f.d.Status()
		if st.State == Playing && st.Piece != nil && st.Piece.ID == "second" {
			break
		}
		if f.inst.Wedged() {
			t.Fatal("the link was dropped while the player was loading: the piano is stuck")
		}
		if time.Now().After(deadline) {
			t.Fatalf("the second piece never played: %+v", st)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Stop while loading: the player starts, is quit, and the deck goes idle.
	f.d.Stop(f.ctx())
	f.wait(Idle, 10*time.Second)
	if err := f.d.Play(f.ctx(), first); err != nil {
		t.Fatal(err)
	}
	f.wait(Loading, time.Second)
	time.Sleep(100 * time.Millisecond)
	if err := f.d.Stop(f.ctx()); err != nil {
		t.Fatalf("stop while loading: %v", err)
	}
	f.wait(Idle, 10*time.Second)
	if f.inst.Wedged() {
		t.Fatal("stop while loading left the piano stuck")
	}
	// Several previews in quick succession, as when clicking "Play from
	// cursor" again and again: the last one plays, and nothing is stuck.
	for i := range 5 {
		j := first
		j.Piece = PieceRef{ID: fmt.Sprintf("p%d", i), Title: "Quick"}
		if err := f.d.Play(f.ctx(), j); err != nil {
			t.Fatal(err)
		}
		time.Sleep(150 * time.Millisecond)
	}
	deadline = time.Now().Add(20 * time.Second)
	for {
		st := f.d.Status()
		if st.State == Playing && st.Piece != nil && st.Piece.ID == "p4" {
			break
		}
		if f.inst.Wedged() {
			t.Fatal("quick previews left the piano stuck")
		}
		if time.Now().After(deadline) {
			t.Fatalf("the last preview never played: %+v", st)
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.d.Stop(f.ctx())
	f.wait(Idle, 10*time.Second)
}

// TestLevelOnThePi: by default the level is applied by the Pi to each note
// it sends; the player's own level is never touched (owners report it
// overheating the piano).
func TestLevelOnThePi(t *testing.T) {
	f := newFixture(t, nil)
	if st := f.d.Status(); !st.LevelOnPi || st.MinLevel == nil || *st.MinLevel != MinAppLevel {
		t.Fatalf("status %+v", st)
	}
	if err := f.d.SetLevel(f.ctx(), -6); err != nil {
		t.Fatal(err)
	}
	if err := f.d.Play(f.ctx(), f.piece(60)); err != nil {
		t.Fatal(err)
	}
	f.wait(Playing, 5*time.Second)
	if err := f.d.ChangeLevel(f.ctx(), -1); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.Level != -7 || st.TargetLevel != -7 {
		t.Fatalf("level %d target %d: not at once", st.Level, st.TargetLevel)
	}
	if err := f.d.SetLevel(f.ctx(), -40); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.Level != MinAppLevel {
		t.Fatalf("level %d below the lowest step", st.Level)
	}
	time.Sleep(300 * time.Millisecond)
	for _, line := range f.d.Info().Console {
		if strings.Contains(line, "LEVEL=-") {
			t.Fatalf("the player's own level was changed: %q", line)
		}
	}
	f.d.Stop(f.ctx())
	f.wait(Idle, 5*time.Second)
}

func TestSubdue(t *testing.T) {
	cases := []struct {
		v     uint16
		level int
		want  uint16
	}{
		{200, 0, 200},
		{200, -1, 212},
		{100, -16, 254},
		{200, -16, 400}, // no softer than the calibration covers
		{450, -4, 450},  // already softer than that: left as it is
		{0, -8, 0},      // a silent press stays silent
		{700, -8, 700},
		{100, -99, 254}, // the lowest step
	}
	for _, c := range cases {
		if got := Subdue(c.v, c.level); got != c.want {
			t.Errorf("Subdue(%d, %d) = %d, want %d", c.v, c.level, got, c.want)
		}
	}
}

// TestOpenPerfApplyLevel: the key stream the player reads carries the level
// of the moment it is read; the pedal files are sent as they are.
func TestOpenPerfApplyLevel(t *testing.T) {
	f := newFixture(t, nil)
	j := f.piece(10)
	base := filepath.Join(j.Dir, j.Name)
	orig, err := se.Load(base)
	if err != nil {
		t.Fatal(err)
	}
	f.d.vol.Store(-8)
	r, err := f.d.openPerf(0, base+".kb")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(r)
	kb, err := se.ParseKB(data)
	if err != nil {
		t.Fatal(err)
	}
	var a, b []uint16
	for _, e := range orig.KB.Events {
		if e.On && !e.Filler() {
			a = append(a, e.Vel)
		}
	}
	for _, e := range kb.Events {
		if e.On && !e.Filler() {
			b = append(b, e.Vel)
		}
	}
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("%d notes became %d", len(a), len(b))
	}
	for i := range a {
		if b[i] != Subdue(a[i], -8) {
			t.Fatalf("note %d: %d became %d, want %d", i, a[i], b[i], Subdue(a[i], -8))
		}
	}
	lp, err := f.d.openPerf(1, base+".lp")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(lp)
	lp.Close()
	want, _ := os.ReadFile(base + ".lp")
	if !bytes.Equal(got, want) {
		t.Fatal("the damper file was changed")
	}
}

// TestSwitchLevelMethod: the owner can switch between the two level
// methods to compare them. Idle, a switch applies at once; while a piece
// plays, it applies from the next piece, so a piece never changes method
// halfway.
func TestSwitchLevelMethod(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.d.SetLevelMethod(f.ctx(), true); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.LevelOnPi || st.LevelMethodPending || st.MinLevel != nil {
		t.Fatalf("idle switch to the player's level: %+v", st)
	}
	if err := f.d.SetLevel(f.ctx(), -2); err != nil {
		t.Fatal(err)
	}
	if err := f.d.Play(f.ctx(), f.piece(60)); err != nil {
		t.Fatal(err)
	}
	f.wait(Playing, 5*time.Second)
	deadline := time.Now().Add(5 * time.Second)
	for f.d.Status().Level != -2 { // pressed Down twice on the player
		if time.Now().After(deadline) {
			t.Fatalf("the player's level never reached -2: %+v", f.d.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
	sawPlayerLevel := false
	for _, line := range f.d.Info().Console {
		sawPlayerLevel = sawPlayerLevel || strings.Contains(line, "LEVEL=-2")
	}
	if !sawPlayerLevel {
		t.Fatal("the player's own level was not used")
	}

	// Back to the Pi while playing: from the next piece.
	if err := f.d.SetLevelMethod(f.ctx(), false); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.LevelOnPi || !st.LevelMethodPending {
		t.Fatalf("switch while playing: %+v", st)
	}
	f.d.Stop(f.ctx())
	st := f.wait(Idle, 5*time.Second)
	if !st.LevelOnPi || st.LevelMethodPending || st.MinLevel == nil || *st.MinLevel != MinAppLevel || st.TargetLevel != -2 {
		t.Fatalf("after the piece: %+v", st)
	}
}

// TestPiLevelRestoresThePlayers: the player keeps its own level in the
// controller's memory (EE80H), and nothing but its Down and Up keys changes
// it, so a level set by the piano's own method stays for every later piece.
// With the level on the Pi, a piece that starts with the player's own level
// down is brought back to 0 (the owner, 2026-12-11: stuck quiet after going
// back to the Pi's method and setting "as recorded").
func TestPiLevelRestoresThePlayers(t *testing.T) {
	f := newFixture(t, func(i *sim.Instrument) { i.KeepLevel = true }, func(c *Config) { c.PlayerLevel = true })
	if err := f.d.SetLevel(f.ctx(), -4); err != nil {
		t.Fatal(err)
	}
	if err := f.d.Play(f.ctx(), f.piece(60)); err != nil {
		t.Fatal(err)
	}
	f.wait(Playing, 5*time.Second)
	deadline := time.Now().Add(5 * time.Second)
	for f.d.Status().Level != -4 {
		if time.Now().After(deadline) {
			t.Fatalf("the player's level never reached -4: %+v", f.d.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.d.Stop(f.ctx())
	f.wait(Idle, 5*time.Second)

	// Back to the Pi, the level as recorded; the player's own is still -4.
	if err := f.d.SetLevelMethod(f.ctx(), false); err != nil {
		t.Fatal(err)
	}
	if err := f.d.SetLevel(f.ctx(), 0); err != nil {
		t.Fatal(err)
	}
	if err := f.d.Play(f.ctx(), f.piece(60)); err != nil {
		t.Fatal(err)
	}
	f.wait(Playing, 5*time.Second)
	lastLevel := func() string {
		last := ""
		for _, line := range f.d.Info().Console {
			if strings.HasPrefix(line, "LEVEL=") {
				last = line
			}
		}
		return last
	}
	deadline = time.Now().Add(5 * time.Second)
	for !strings.HasPrefix(lastLevel(), "LEVEL=0") {
		if time.Now().After(deadline) {
			t.Fatalf("the player's own level stayed down: last %q, status %+v", lastLevel(), f.d.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := f.d.Status(); st.Level != 0 || st.TargetLevel != 0 || !st.LevelOnPi {
		t.Fatalf("status %+v", st)
	}
	if !f.sawNotice("piano's own volume") {
		t.Fatal("no notice that the player's level was put back")
	}
	f.d.Stop(f.ctx())
	f.wait(Idle, 5*time.Second)

	// The next piece starts at 0: nothing more to press.
	n := len(f.d.Info().Console)
	if err := f.d.Play(f.ctx(), f.piece(60)); err != nil {
		t.Fatal(err)
	}
	f.wait(Playing, 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	for _, line := range f.d.Info().Console[n:] {
		if strings.HasPrefix(line, "LEVEL=") && !strings.HasPrefix(line, "LEVEL=0") {
			t.Fatalf("the next piece: %q", line)
		}
	}
	f.d.Stop(f.ctx())
	f.wait(Idle, 5*time.Second)
}
