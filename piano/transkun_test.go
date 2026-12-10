package piano

import (
	"math"
	"testing"

	"sepiano/se"
)

func TestTrebleFactor(t *testing.T) {
	for _, c := range []struct {
		key    int
		lo, hi float64
	}{
		{21, 1, 1}, {60, 1, 1}, {70, 1, 1}, // the bass and middle as transcribed
		{72, 1.05, 1.07}, {76, 1.09, 1.10}, {84, 1.09, 1.10}, // about 9% from C5 to C6
		{96, 1.30, 1.32}, {108, 1.38, 1.40}, // rising, at most 39%
	} {
		if f := TrebleFactor(c.key); f < c.lo || f > c.hi {
			t.Errorf("key %d: %.3f, want %.2f to %.2f", c.key, f, c.lo, c.hi)
		}
	}
	for k := 21; k < 108; k++ {
		if TrebleFactor(k+1) < TrebleFactor(k) {
			t.Errorf("softer at %d than at %d", k, k+1)
		}
	}
}

// transcribed is a piece as Transkun makes it: on-or-off pedals.
func transcribed() *se.Performance {
	kb := &se.KB{Events: []se.Event{
		{Tick: 0, Key: 60, On: true, Vel: 100},
		{Tick: 10, Key: 84, On: true, Vel: 100},
		{Tick: 20, Key: 96, On: true, Vel: 600},
		{Tick: 30, Key: 96, On: true, Vel: 0},    // a silent press
		{Tick: 40, Key: 100, On: true, Vel: 700}, // silent too
		{Tick: 800, Key: 60},
		{Tick: 800, Key: 84},
		{Tick: 800, Key: 96},
		{Tick: 800, Key: 100},
	}, End: 1600}
	d := make([]byte, 200)
	for i := 20; i < 120; i++ { // down from 0.2 s to 1.2 s
		d[i] = 255
	}
	for i := 150; i < 154; i++ { // a 40 ms press
		d[i] = 255
	}
	s := make([]byte, 100)
	for i := 10; i < 60; i++ {
		s[i] = 255
	}
	return &se.Performance{KB: kb, Damper: &se.Pedal{Samples: d}, Soft: &se.Pedal{Samples: s}}
}

func TestFixTranscription(t *testing.T) {
	p := transcribed()
	r := FixTranscription(p, AudioFix{})
	if !r.Changed() {
		t.Fatal("nothing changed")
	}
	for _, x := range p.Soft.Samples {
		if x != 0 {
			t.Fatal("soft pedal left down")
		}
	}
	vel := map[uint8]uint16{}
	for _, e := range p.KB.Events {
		if e.On {
			vel[e.Key] = e.Vel
		}
	}
	mid := TranskunVelocity(100)
	if vel[60] != mid {
		t.Errorf("middle C %d, want %d (Transkun's scale only)", vel[60], mid)
	}
	if want := uint16(math.Round(float64(mid) * TrebleFactor(84))); vel[84] != want {
		t.Errorf("C6 %d, want %d", vel[84], want)
	}
	if vel[100] != 700 {
		t.Errorf("silent press changed: %d", vel[100])
	}
	var c7 []uint16
	for _, e := range p.KB.Events {
		if e.On && e.Key == 96 {
			c7 = append(c7, e.Vel)
		}
	}
	if c7[0] != SilentVelocity-1 || c7[1] != 0 {
		t.Errorf("C7 %v: the soft note should stay audible (639), the silent press silent", c7)
	}
	// The long press: down 10 ms later, up 40 ms earlier. The short one
	// keeps its 40 ms (shorter than the least, kept whole).
	d := p.Damper.Samples
	first, last := -1, -1
	for i := 0; i < 140; i++ {
		if d[i] != 0 {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first != 21 || last != 115 {
		t.Errorf("press %d to %d, want 21 to 115", first, last)
	}
	n := 0
	for i := 140; i < 200; i++ {
		if d[i] != 0 {
			n++
		}
	}
	if n != 4 {
		t.Errorf("short press %d samples, want 4", n)
	}
}

func TestFixTranscriptionSwitches(t *testing.T) {
	p := transcribed()
	off := AudioFix{SoftKept: true, TrebleKept: true, DamperKept: true, MapKept: true}
	r := FixTranscription(p, off)
	if r.Changed() {
		t.Fatalf("changed with every correction off: %+v", r)
	}
	if off.Any() || !(AudioFix{}).Any() {
		t.Fatal("Any")
	}
	// A damper with depths in between is a hand's, not Transkun's: kept.
	q := transcribed()
	q.Damper.Samples[50] = 128
	before := append([]byte(nil), q.Damper.Samples...)
	FixTranscription(q, AudioFix{})
	for i := range before {
		if before[i] != q.Damper.Samples[i] {
			t.Fatal("a damper with part depths was retimed")
		}
	}
}

// Transkun's loudness onto Zenph's: the Rachmaninoff CD's figures, in
// order, silent presses silent.
func TestTranskunVelocity(t *testing.T) {
	for _, c := range [][2]uint16{{37, 48}, {86, 85}, {115, 108}, {146, 134}, {311, 285}, {0, 0}, {700, 700}} {
		if v := TranskunVelocity(c[0]); v != c[1] {
			t.Errorf("%d → %d, want %d", c[0], v, c[1])
		}
	}
	prev := uint16(0)
	for v := uint16(1); v < SilentVelocity; v++ {
		got := TranskunVelocity(v)
		if got < prev || got >= SilentVelocity || got < 22 {
			t.Fatalf("%d → %d (after %d)", v, got, prev)
		}
		prev = got
	}
}
