package piano

import (
	"testing"

	"sepiano/se"
)

// The figures measured on 2026-11-28 (docs/LIBRARIES.md).
var maestro = Anchors{Loudest: 12, Top01: 20, Top1: 27, Median: 98, Softest1: 338, Notes: 7034190, Pieces: 1276}

func TestLoudnessMapHitsTheAnchors(t *testing.T) {
	m, err := NewLoudnessMap(maestro, Native)
	if err != nil {
		t.Fatal(err)
	}
	for from, want := range map[uint16]uint16{12: 24, 20: 35, 27: 43, 98: 91, 338: 288} {
		if got := m.Velocity(from); got != want {
			t.Errorf("%d → %d, want %d", from, got, want)
		}
	}
	// Order-preserving, audible, silent presses untouched.
	prev := uint16(0)
	for v := uint16(1); v < SilentVelocity; v++ {
		got := m.Velocity(v)
		if got < prev || got == 0 || got >= SilentVelocity {
			t.Fatalf("%d → %d after %d", v, got, prev)
		}
		prev = got
	}
	for _, v := range []uint16{0, 640, 1000} {
		if m.Velocity(v) != v {
			t.Errorf("silent %d changed to %d", v, m.Velocity(v))
		}
	}
	// Between anchors: a straight line on the log scale (the geometric
	// mean of 27 and 98 lands on that of 43 and 91).
	if got := m.Velocity(51); got < 61 || got > 64 {
		t.Errorf("51 → %d, want about 62.5", got)
	}
}

func TestLoudnessMapCoincidingAnchors(t *testing.T) {
	// ATEPP: its loudest 0.1% are all at 12. SUPRA: 56 three times.
	atepp := Anchors{Loudest: 12, Top01: 12, Top1: 30, Median: 104, Softest1: 301, Notes: 1}
	m, err := NewLoudnessMap(atepp, Native)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Velocity(12); got != 35 {
		t.Errorf("ATEPP 12 → %d, want 35 (the softer target)", got)
	}
	supra := Anchors{Loudest: 56, Top01: 56, Top1: 56, Median: 124, Softest1: 232, Notes: 1}
	m, err = NewLoudnessMap(supra, Native)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Velocity(56); got != 43 {
		t.Errorf("SUPRA 56 → %d, want 43", got)
	}
	// One loudness only: a ratio.
	one := Anchors{Loudest: 80, Top01: 80, Top1: 80, Median: 80, Softest1: 80, Notes: 1}
	if m, err := NewLoudnessMap(one, Native); err != nil || m.Velocity(80) != 288 || m.Velocity(40) != 144 {
		t.Errorf("one loudness: %v", err)
	}
	if _, err := NewLoudnessMap(Anchors{}, Native); err == nil {
		t.Error("unmeasured anchors made a map")
	}
}

func TestHistogramAnchors(t *testing.T) {
	var h Histogram
	k := &se.KB{}
	for i := range 1000 {
		k.Events = append(k.Events, se.Event{Key: 60, On: true, Vel: uint16(10 + i%500)}, se.Event{Key: 60})
	}
	k.Events = append(k.Events, se.Event{Key: 61, On: true, Vel: 0}, se.Event{Key: 62, On: true, Vel: 700}) // silent presses
	h.Add(k)
	a := h.Anchors()
	if a.Notes != 1000 || a.Loudest != 10 || a.Top01 != 10 || a.Top1 != 14 || a.Median != 259 || a.Softest1 != 504 || !a.Valid() {
		t.Fatalf("%+v", a)
	}
}

func TestGuardConverted(t *testing.T) {
	p := &se.Performance{KB: &se.KB{Events: []se.Event{
		{Key: 60, On: true, Vel: 12}, {Key: 61, On: true, Vel: 24}, {Key: 62, On: true, Vel: 0}, {Key: 63, On: true, Vel: 650},
	}}}
	if n := GuardConverted(p); n != 1 || p.KB.Events[0].Vel != 24 || p.KB.Events[2].Vel != 0 || p.KB.Events[3].Vel != 650 {
		t.Fatalf("%d changed: %+v", n, p.KB.Events)
	}
	for g, want := range map[string]bool{"performance": true, "transcribed": true, "roll": true, "sequenced": true, "native": false, "se-midi": false, "": false} {
		if Converted(g) != want {
			t.Errorf("Converted(%q) = %v", g, !want)
		}
	}
}

func TestLoudnessFor(t *testing.T) {
	l := Loudness{On: true, Collections: map[string]CollectionLoudness{
		"MAESTRO v3":               {Anchors: maestro, On: true},
		"SUPRA Welte-Mignon rolls": {Anchors: maestro, On: false},
	}}
	if _, ok := l.For("MAESTRO v3", "performance"); !ok {
		t.Error("MAESTRO not mapped")
	}
	if _, ok := l.For("MAESTRO v3", "native"); ok {
		t.Error("a native piece mapped")
	}
	if _, ok := l.For("SUPRA Welte-Mignon rolls", "roll"); ok {
		t.Error("a map switched off was used")
	}
	l.On = false
	if _, ok := l.For("MAESTRO v3", "performance"); ok {
		t.Error("maps switched off, still used")
	}
}
