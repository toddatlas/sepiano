package listen

import (
	"math"
	"testing"
)

func TestCalibrationTest(t *testing.T) {
	limit := func(k int) int {
		if k == 28 {
			return 50 // E1 can strike no louder than 50
		}
		return 0
	}
	perf := CalibrationTest(limit)
	ex := FromPerformance(perf, nil)
	singles := len(CalibrationLevels) * keys
	if want := singles + 2*15; len(ex.Notes) != want {
		t.Fatalf("%d notes, want %d", len(ex.Notes), want)
	}
	for i, n := range ex.Notes[:singles] {
		if n.Key != lowKey+i%keys {
			t.Fatalf("note %d is key %d, want %d", i, n.Key, lowKey+i%keys)
		}
		if n.Key == 28 && n.Vel < 50 {
			t.Fatalf("E1 asked for %d, louder than its limit", n.Vel)
		}
	}
	mins := float64(perf.KB.End) / 800 / 60
	if mins < 5 || mins > 7.5 {
		t.Errorf("the test lasts %.1f minutes", mins)
	}
	d := perf.Damper.Samples
	lifts := 0
	for i := 1; i < len(d); i++ {
		if math.Abs(float64(d[i])-float64(d[i-1])) > 32 {
			t.Fatalf("the damper moves %d in 10 ms at %.2f s", int(d[i])-int(d[i-1]), float64(i)/100)
		}
		if d[i-1] >= 128 && d[i] < 128 {
			lifts++
		}
	}
	if lifts != 10 {
		t.Errorf("%d lifts, want 10", lifts)
	}
}

func TestCalibrate(t *testing.T) {
	ex := FromPerformance(CalibrationTest(nil), nil)
	faults := map[int]fault{50: {extraDB: 6}, 70: {strikeMs: 30}, 60: {releaseMs: 80}, 82: {silent: true}}
	res := Analyze(synth(ex, 1.7, faults), ex)
	if !res.Tracks[0].Found {
		t.Fatal("the test not found in its recording")
	}
	if !IsCalibration(res) {
		t.Fatal("not recognised as the calibration test")
	}
	c := Calibrate(res, nil, "")
	has := func(k int, f string) bool {
		for _, x := range c.Keys[k-lowKey].Flags {
			if x == f {
				return true
			}
		}
		return false
	}
	if k := c.Keys[50-lowKey]; !has(50, "uneven") || math.Abs(k.EvenDB-6) > 2 || k.Trim >= 0 {
		t.Errorf("D3 6 dB loud: even %+.1f dB, trim %d, flags %v", k.EvenDB, k.Trim, k.Flags)
	}
	if k := c.Keys[70-lowKey]; !has(70, "strike") || math.Abs(k.StrikeOff-30) > 10 {
		t.Errorf("A#4 30 ms late: %+.1f ms, flags %v", k.StrikeOff, k.Flags)
	}
	if k := c.Keys[60-lowKey]; !has(60, "release") || math.Abs(k.RelOff-80) > 30 {
		t.Errorf("C4's damper 80 ms late: %+.1f ms, flags %v", k.RelOff, k.Flags)
	}
	if !has(82, "silent") {
		t.Errorf("A#5 never sounds: flags %v", c.Keys[82-lowKey].Flags)
	}
	if c.Flagged > 8 {
		var bad []int
		for _, k := range c.Keys {
			if len(k.Flags) > 0 {
				bad = append(bad, k.Key)
			}
		}
		t.Errorf("%d keys flagged (%v); four have faults", c.Flagged, bad)
	}
	for _, r := range c.Registers {
		for i := 1; i < len(r.Level); i++ {
			if r.Level[i] >= r.Level[i-1] {
				t.Errorf("%s: %s no softer than %s (%v)", r.Name, CalibrationLevelNames[i], CalibrationLevelNames[i-1], r.Level)
			}
		}
	}
	for _, p := range c.Pedal {
		if len(p.Ms) != 2 {
			t.Errorf("%s: %d lifts measured, want 2", p.Register, len(p.Ms))
		}
		for _, ms := range p.Ms {
			if ms < 0 || ms > 200 {
				t.Errorf("%s: the ringing stopped %.0f ms after the lift", p.Register, ms)
			}
		}
	}
	// A month later D3 is fixed: the change is reported.
	delete(faults, 50)
	res2 := Analyze(synth(ex, 2.1, faults), ex)
	c2 := Calibrate(res2, c, "before")
	found := false
	for _, ch := range c2.Changes {
		if ch.Key == 50 && math.Abs(ch.EvenDB+6) < 2.5 {
			found = true
		}
	}
	if c2.Previous != "before" || !found {
		t.Errorf("changes since the last test: %+v", c2.Changes)
	}
}
