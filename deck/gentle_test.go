package deck

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"sepiano/se"
	"sepiano/sim"
)

// heldPedal is a damper held at 200 with lifts to 0 lasting liftMs at the
// given seconds, for a piece of the given length.
func heldPedal(seconds int, liftMs int, at ...float64) []byte {
	s := make([]byte, seconds*se.TicksPerSecond/se.DamperPeriod+1)
	for i := range s {
		s[i] = 200
	}
	for _, a := range at {
		i := int(a * se.TicksPerSecond / se.DamperPeriod)
		for j := i; j < i+liftMs/10 && j < len(s); j++ {
			s[j] = 0
		}
	}
	return s
}

func TestQuietPoint(t *testing.T) {
	const sec = se.TicksPerSecond
	damper := heldPedal(10, 120, 3, 6)
	// From 1 s: the lift at 3 s.
	if at, how := QuietPoint(damper, nil, 1*sec, 4*sec); how != Quiet || at != 3*sec {
		t.Errorf("lift at 3 s: got %d (%v)", at, how)
	}
	// A lift of 30 ms is too short to land the key in.
	short := heldPedal(10, 30, 3)
	if _, how := QuietPoint(short, nil, 1*sec, 4*sec); how != Lowest {
		t.Errorf("a 30 ms lift was taken (%v)", how)
	}
	// The soft pedal down over the damper's lift at 3 s: the next one, at 6 s.
	soft := make([]byte, 10*sec/se.SoftPeriod)
	for i := 2 * sec / se.SoftPeriod; i < 4*sec/se.SoftPeriod; i++ {
		soft[i] = 255
	}
	if at, how := QuietPoint(damper, soft, 1*sec, 6*sec); how != Quiet || at != 6*sec {
		t.Errorf("both up at 6 s: got %d (%v)", at, how)
	}
	// The soft pedal held through the window (Arrau's "Tristesse"): the
	// damper's own lift, at 3 s, not the window's first moment.
	held := make([]byte, 10*sec/se.SoftPeriod)
	for i := range held {
		held[i] = 214
	}
	if at, how := QuietPoint(damper, held, 1*sec, 4*sec); how != DamperQuiet || at != 3*sec {
		t.Errorf("soft held: got %d (%v); want the damper's lift at %d", at, how, 3*sec)
	}
	// Both held through: the lowest point, the shallower pedal breaking ties.
	deep := heldPedal(10, 0)
	deep[2*sec/se.DamperPeriod] = 90
	if at, how := QuietPoint(deep, held, 1*sec, 2*sec); how != Lowest || at != 2*sec {
		t.Errorf("held: got %d (%v)", at, how)
	}
	// Past the end of the piece the pedals count as up.
	if at, how := QuietPoint(heldPedal(2, 0), nil, 1*sec, 4*sec); how != Quiet || at < 2*sec {
		t.Errorf("past the end: got %d (%v)", at, how)
	}
}

// A stop waits for the piece's next pedal lift and quits the player in it;
// without the gentle stop it quits at once, with the pedal down.
func TestGentleStop(t *testing.T) {
	for _, gentle := range []bool{true, false} {
		var mu sync.Mutex
		quitAt := int32(-1)
		f := newFixture(t, func(in *sim.Instrument) {
			in.Quit = func(clock int32) { mu.Lock(); quitAt = clock; mu.Unlock() }
		}, func(c *Config) {
			if gentle {
				c.GentleStop = 4 * time.Second
			}
		})
		p := sim.Phrase(uint32(20 * se.TicksPerSecond))
		damper := heldPedal(20, 150, 8, 14)
		p.Damper = &se.Pedal{Samples: damper}
		base := filepath.Join(f.dir, "HELD")
		if err := p.Save(base); err != nil {
			t.Fatal(err)
		}
		job := Job{Piece: PieceRef{ID: "held", Title: "Held"}, Dir: f.dir, Name: "HELD", Duration: p.Duration()}
		if err := f.d.Play(f.ctx(), job); err != nil {
			t.Fatal(err)
		}
		f.wait(Playing, 5*time.Second)
		for f.d.Status().PositionMs < 5000 { // piano time; Speed 10
			time.Sleep(5 * time.Millisecond)
		}
		if err := f.d.Stop(f.ctx()); err != nil {
			t.Fatal(err)
		}
		f.wait(Idle, 10*time.Second)
		mu.Lock()
		at := quitAt
		mu.Unlock()
		i := int(at) / se.DamperPeriod
		if at < 0 || i >= len(damper) {
			t.Fatalf("gentle %v: quit at %d", gentle, at)
		}
		if gentle && damper[i] != 0 {
			t.Errorf("gentle: quit at %.2f s with the damper at %d", float64(at)/se.TicksPerSecond, damper[i])
		}
		if !gentle && (damper[i] == 0 || at > 7*se.TicksPerSecond) {
			t.Errorf("not gentle: quit at %.2f s (damper %d); expected at once", float64(at)/se.TicksPerSecond, damper[i])
		}
	}
}
