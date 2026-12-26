package piano

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

// spread is an album whose middle note and loudest tenth are both `steps`
// volume steps louder than Zenph's.
func spread(steps float64) *Histogram {
	at := func(bench float64) uint16 { return uint16(math.Round(bench / math.Pow(ShapeStep, steps))) }
	h := &Histogram{}
	add := func(v uint16, n int) { h.Counts[v] += n; h.Notes += n }
	add(at(BenchLoudest), 200)
	add(at(BenchMedian), 500)
	add(at(BenchMedian)+60, 300)
	return h
}

func TestCheckLoudness(t *testing.T) {
	for _, c := range []struct {
		name           string
		steps, minutes float64
		verdict        string
		suggest        int
	}{
		{"as loud as Zenph's", 0, 60, LoudnessOK, 0},
		{"the Köln Concert", 4.9, 64, LoudnessTooLoud, -5},
		{"the Paris Concert", 3.0, 50, LoudnessTooLoud, -3},
		{"a long album within the range", 2, 60, LoudnessOK, 0},
		{"a loud single piece is not a fault", 4.1, 9, LoudnessLoud, -1},
		{"the same loudness for a whole album", 4.1, 60, LoudnessTooLoud, -4},
		{"a showpiece keeps most of its loudness", 5.9, 4, LoudnessTooLoud, -3},
		{"a single piece barely loud", 3.3, 4, LoudnessLoud, -1},
		{"never past the slider", 11, 60, LoudnessTooLoud, MinShapeLoudness},
		{"a quiet piece stays as it is", -11, 7, LoudnessQuiet, 0},
		{"a quietish piece", -6, 7, LoudnessOK, 0},
	} {
		got := CheckLoudness(spread(c.steps), c.minutes)
		if got.Verdict != c.verdict || got.Suggest != c.suggest || math.Abs(got.Steps-c.steps) > 0.3 {
			t.Errorf("%s: %+v, want %s %d", c.name, got, c.verdict, c.suggest)
		}
	}
	if got := CheckLoudness(&Histogram{Notes: 5}, 1); got.Verdict != LoudnessUnknown || got.Suggest != 0 {
		t.Errorf("too few notes: %+v", got)
	}
	// The suggestion does what it says: a long album then measures as
	// Zenph's.
	h, sh := spread(5), Shape{Loudness: CheckLoudness(spread(5), 60).Suggest}
	after := &Histogram{Notes: h.Notes}
	for v, n := range h.Counts {
		if n > 0 {
			after.Counts[sh.Velocity(uint16(v), h.At(0.5))] += n
		}
	}
	if got := CheckLoudness(after, 60); math.Abs(got.Steps) > 0.3 || got.Verdict != LoudnessOK {
		t.Errorf("after the suggestion: %+v", got)
	}
}

func TestShapesByHand(t *testing.T) {
	st := &ShapeStore{Path: filepath.Join(t.TempDir(), "shapes.json")}
	_, err := st.Update(func(x *Shapes) error {
		x.Albums["auto"] = Shape{Loudness: -5, Middle: 80, Auto: true}
		x.Albums["hand"] = Shape{Loudness: -4, Middle: 80}
		x.AsIs = map[string]time.Time{"reset": time.Now()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	x, err := st.Load() // as saved
	if err != nil {
		t.Fatal(err)
	}
	for album, want := range map[string]bool{"auto": false, "hand": true, "reset": true, "never touched": false} {
		if got := x.ByHand(album); got != want {
			t.Errorf("%s: by hand %v, want %v", album, got, want)
		}
	}
}
