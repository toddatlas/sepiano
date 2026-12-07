package piano

import (
	"math"
	"path/filepath"
	"testing"
)

// 100% and 0 change nothing, whatever the velocity or the middle.
func TestShapeAsItIsChangesNothing(t *testing.T) {
	for _, sh := range []Shape{{}, {Contrast: 100}, {Contrast: 100, Loudness: 0, Middle: 91}} {
		if sh.Active() {
			t.Fatalf("%+v is active", sh)
		}
		for v := uint16(0); v <= 1023; v++ {
			for _, m := range []uint16{0, 24, 91, 300, 639} {
				if got := sh.Velocity(v, m); got != v {
					t.Fatalf("%+v: %d (middle %d) became %d", sh, v, m, got)
				}
			}
		}
	}
}

// Every shape within the limits keeps the notes' order, keeps them within
// this piano's limits (no louder than the guard, audible stays audible),
// and leaves silent presses alone.
func TestShapeKeepsOrderAndLimits(t *testing.T) {
	for c := MinContrast; c <= MaxContrast; c += ContrastStep {
		for l := MinShapeLoudness; l <= MaxShapeLoudness; l++ {
			sh := Shape{Contrast: c, Loudness: l}
			if err := sh.Check(); err != nil {
				t.Fatal(err)
			}
			for _, m := range []uint16{40, 91, 130} {
				prev := uint16(0)
				for v := uint16(1); v < SilentVelocity; v++ {
					got := sh.Velocity(v, m)
					if got < prev {
						t.Fatalf("%+v middle %d: %d → %d after %d (order lost)", sh, m, v, got, prev)
					}
					if got < ConvertedLoudest && sh.Active() {
						t.Fatalf("%+v middle %d: %d → %d, louder than the guard", sh, m, v, got)
					}
					if got == 0 || got >= SilentVelocity {
						t.Fatalf("%+v middle %d: %d → %d, no longer audible", sh, m, v, got)
					}
					if got > v && got > max(v, ShapeSoftest) {
						t.Fatalf("%+v middle %d: %d → %d, softer than the piano's calibration covers", sh, m, v, got)
					}
					prev = got
				}
				for _, v := range []uint16{0, 640, 700, 1023} {
					if got := sh.Velocity(v, m); got != v {
						t.Fatalf("%+v: silent press %d became %d", sh, v, got)
					}
				}
			}
		}
	}
}

// The formula: around the middle on the log scale.
func TestShapeFormula(t *testing.T) {
	const m = 91
	cases := []struct {
		sh   Shape
		v    uint16
		want uint16
	}{
		{Shape{Contrast: 200}, m, m},                 // the middle stays
		{Shape{Contrast: 200}, 182, 364},             // twice as soft becomes four times as soft
		{Shape{Contrast: 200}, 46, ConvertedLoudest}, // twice as loud: four times (23), but no louder than the guard
		{Shape{Contrast: 50}, 182, 129},              // twice as soft becomes √2 as soft
		{Shape{Contrast: 50}, 24, 47},                // the loudest native note comes in towards the middle
		{Shape{Contrast: 200}, 300, ShapeSoftest},    // made softer only down to 400
		{Shape{Contrast: 200}, 500, 500},             // already softer than 400: left there
		{Shape{Loudness: 2}, 100, 89},                // 100 / 1.06²
		{Shape{Loudness: -2}, 100, 112},              // 100 × 1.06²
		{Shape{Loudness: 8}, 30, ConvertedLoudest},   // the guard
		{Shape{Contrast: 150, Loudness: -1}, 50, 0},  // worked out below
	}
	cases[len(cases)-1].want = uint16(math.Round(m * math.Pow(50.0/m, 1.5) * 1.06))
	for _, c := range cases {
		if got := c.sh.Velocity(c.v, m); got != c.want {
			t.Errorf("%+v: %d → %d, want %d", c.sh, c.v, got, c.want)
		}
	}
}

func TestShapeCheck(t *testing.T) {
	for _, bad := range []Shape{{Contrast: 45}, {Contrast: 205}, {Loudness: 9}, {Loudness: -9}} {
		if bad.Check() == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

// The album's middle as played: through the loudness map and the fit, as
// the notes are.
func TestAsPlayed(t *testing.T) {
	m, err := NewLoudnessMap(maestro, Native)
	if err != nil {
		t.Fatal(err)
	}
	if got := AsPlayed(98, m, Fit{}); got != 91 {
		t.Errorf("MAESTRO's median as played: %d, want 91", got)
	}
	if got := AsPlayed(100, nil, Fit{Speed: 25}); got != 80 {
		t.Errorf("with a +25%% fit: %d, want 80", got)
	}
	if got := AsPlayed(100, nil, Fit{}); got != 100 {
		t.Errorf("no map, no fit: %d", got)
	}
}

// The store drops shapes that change nothing and refuses bad ones.
func TestShapeStore(t *testing.T) {
	st := &ShapeStore{Path: filepath.Join(t.TempDir(), "shapes.json")}
	if sh, err := st.Load(); err != nil || len(sh.Albums) != 0 {
		t.Fatalf("empty: %+v %v", sh, err)
	}
	saved, err := st.Update(func(s *Shapes) error {
		s.Albums["Goldberg (CD)"] = Shape{Contrast: 150, Loudness: -1, Middle: 98, Tracks: 32}
		s.Albums["As it is"] = Shape{Contrast: 100}
		return nil
	})
	if err != nil || len(saved.Albums) != 1 {
		t.Fatalf("saved: %+v %v", saved, err)
	}
	got, err := st.Load()
	if err != nil || got.Albums["Goldberg (CD)"].Contrast != 150 || got.Albums["Goldberg (CD)"].Middle != 98 {
		t.Fatalf("loaded: %+v %v", got, err)
	}
	if _, err := st.Update(func(s *Shapes) error { s.Albums["x"] = Shape{Contrast: 300}; return nil }); err == nil {
		t.Fatal("contrast 300% accepted")
	}
	if got, _ := st.Load(); len(got.Albums) != 1 {
		t.Fatalf("a refused change was saved: %+v", got)
	}
}
