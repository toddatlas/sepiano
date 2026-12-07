package piano

import (
	"math"
	"testing"

	"sepiano/se"
)

// kbOf makes a piece of notes, each held 200 ms.
func kbOf(notes []EvenNote) *se.KB {
	kb := &se.KB{}
	for _, n := range notes {
		t := uint32(math.Round(n.At * se.TicksPerSecond))
		kb.Events = append(kb.Events, se.Event{Tick: t, Key: uint8(n.Key), On: true, Vel: n.Vel},
			se.Event{Tick: t + se.TicksPerSecond/5, Key: uint8(n.Key)})
		kb.End = max(kb.End, t+se.TicksPerSecond)
	}
	return kb
}

// evenKB evens a piece's notes in place (EvenVelocities) and returns how
// many changed.
func evenKB(kb *se.KB) int {
	var notes []EvenNote
	var at []int
	for i, e := range kb.Events {
		if e.On && !e.Filler() && audible(e.Vel) {
			notes = append(notes, EvenNote{At: float64(e.Tick) / se.TicksPerSecond, Key: int(e.Key), Vel: e.Vel})
			at = append(at, i)
		}
	}
	n := 0
	for j, v := range EvenVelocities(notes, EvenStrength) {
		if e := &kb.Events[at[j]]; e.Vel != v {
			e.Vel = v
			n++
		}
	}
	return n
}

func jitterOf(kb *se.KB) float64 {
	var s JitterSurvey
	s.Add(kb)
	return s.Median()
}

func TestEvenVelocities(t *testing.T) {
	// A melody whose loudness scatters by about 25% from note to note around
	// a steady level: the scatter shrinks, the level stays.
	var noisy []EvenNote
	for i := range 40 {
		v := uint16(100)
		if i%2 == 1 {
			v = 125
		}
		noisy = append(noisy, EvenNote{At: 1 + 0.25*float64(i), Key: 60 + i%5, Vel: v})
	}
	kb := kbOf(noisy)
	before := jitterOf(kb)
	if n := evenKB(kb); n == 0 {
		t.Fatal("nothing evened")
	}
	after := jitterOf(kb)
	if before < 0.2 || after > before*0.8 {
		t.Errorf("jumps from note to note: %.3f before, %.3f after", before, after)
	}
	var sum float64
	for _, e := range kb.Events {
		if e.On {
			sum += math.Log(float64(e.Vel))
		}
	}
	if mid := math.Exp(sum / 40); mid < 105 || mid > 118 {
		t.Errorf("the level moved: %.0f", mid)
	}

	// A steady line, a lone note, silent presses: unchanged.
	steady := kbOf([]EvenNote{{1, 60, 90}, {1.3, 62, 90}, {1.6, 64, 90}, {1.9, 65, 90}})
	if n := evenKB(steady); n != 0 {
		t.Errorf("a steady line changed %d notes", n)
	}
	lone := kbOf([]EvenNote{{1, 60, 90}, {9, 62, 300}})
	if n := evenKB(lone); n != 0 {
		t.Errorf("notes far apart changed: %d", n)
	}
	silent := kbOf([]EvenNote{{1, 60, 90}, {1.2, 62, 0}, {1.4, 64, 700}, {1.6, 65, 30}})
	evenKB(silent)
	for _, e := range silent.Events {
		if e.On && (e.Key == 62 && e.Vel != 0 || e.Key == 64 && e.Vel != 700) {
			t.Errorf("a silent press changed: %+v", e)
		}
	}

	// A gradual swell over four seconds keeps its shape: the notes inside
	// it hardly move; only its ends come a little toward the middle.
	var swell []EvenNote
	for i := range 17 {
		swell = append(swell, EvenNote{At: 1 + 0.25*float64(i), Key: 60, Vel: uint16(math.Round(200 * math.Pow(0.5, float64(i)/16)))})
	}
	ev := EvenVelocities(swell, EvenStrength)
	for i := 3; i < 14; i++ {
		if d := math.Abs(math.Log(float64(ev[i]) / float64(swell[i].Vel))); d > 0.01 {
			t.Errorf("note %d of the swell moved by %.1f%%", i, 100*d)
		}
	}

	// Audible stays audible, within the SE scale.
	edge := EvenVelocities([]EvenNote{{1, 60, 4}, {1.1, 61, 639}, {1.2, 62, 4}, {1.3, 63, 639}}, 1)
	for i, v := range edge {
		if !audible(v) || v < evenMinVel {
			t.Errorf("note %d: %d", i, v)
		}
	}
}

func TestJitterSurvey(t *testing.T) {
	var s JitterSurvey
	if s.Median() != 0 {
		t.Fatal("an empty survey")
	}
	// Each note 10% softer than the one before: jumps of 10%.
	var ns []EvenNote
	v := 100.0
	for i := range 20 {
		ns = append(ns, EvenNote{At: float64(i) * 0.3, Key: 60, Vel: uint16(math.Round(v))})
		v *= 1.1
	}
	s.AddNotes(ns)
	if m := s.Median(); m < 0.09 || m > 0.11 {
		t.Errorf("median jump %.3f, want about 0.10", m)
	}
	// Notes in other voices (over 7 keys away) or too far apart in time are
	// not compared.
	var far JitterSurvey
	far.AddNotes([]EvenNote{{0, 40, 100}, {0.3, 60, 200}, {2, 60, 50}})
	if far.Median() != 0 {
		t.Errorf("compared notes in other voices: %.3f", far.Median())
	}
}
