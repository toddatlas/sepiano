package piano

import (
	"testing"

	"sepiano/se"
)

// stepped draws a damper as a transcription does: flat steps at the given
// depths, each held for the given samples, with a one-sample drop to 0
// between steps.
func stepped(steps ...[2]int) *se.Pedal {
	var s []byte
	for i, st := range steps {
		if i > 0 {
			s = append(s, 0)
		}
		for range st[1] {
			s = append(s, byte(st[0]))
		}
	}
	return &se.Pedal{Samples: append(s, 0, 0, 0)}
}

func TestMapPedalsStepped(t *testing.T) {
	// Eleven steps at 120 to 160; the fifth is 8 samples (80 ms): a pedal
	// change split in two.
	steps := [][2]int{{140, 150}, {120, 100}, {160, 120}, {150, 90}, {130, 8}, {140, 200}, {145, 60}, {135, 80}, {150, 70}, {140, 90}, {150, 100}}
	ped := stepped(steps...)
	p := &se.Performance{Damper: ped}
	before := PieceDamper(p)
	if !before.Segmented() || before.HalfShare() < 0.8 { // all but the step at 160
		t.Fatalf("not seen as stepped and part lifted: segmented %v, half %.2f", before.Segmented(), before.HalfShare())
	}
	r := MapPedals(p)
	if r.Damper.Gain < 1.6 || r.Damper.Gain > 1.9 || !r.Damper.Segmented {
		t.Fatalf("gain %.2f, segmented %v", r.Damper.Gain, r.Damper.Segmented)
	}
	after := PieceDamper(p)
	if after.DownRest() < DamperTarget-10 || after.HalfShare() > 0.05 {
		t.Errorf("after: rests at %d, %.0f%% part lifted", after.DownRest(), after.HalfShare()*100)
	}
	// The split change is one lift (the 8-sample press is gone), and the
	// eight other lifts are widened.
	if r.Damper.Lifts != 9 || after.Presses != 10 {
		t.Errorf("lifts changed %d, presses after %d (want 9 and 10)", r.Damper.Lifts, after.Presses)
	}
	// Every lift is at least MinLiftMs long, and the dampers reach the
	// strings once the speed limit has made the moves gradual.
	for _, l := range lifts(ped.Samples) {
		if (l[1]-l[0])*10 < MinLiftMs {
			t.Errorf("a lift of %d ms", (l[1]-l[0])*10)
		}
	}
	LimitPedals(&se.Performance{Damper: ped}, true, false)
	for _, l := range lifts(ped.Samples) {
		low := 255
		for _, v := range ped.Samples[l[0]-3 : l[1]+3] {
			low = min(low, int(v))
		}
		if low > PedalUp {
			t.Errorf("a lift at %d reaches only %d after the speed limit", l[0], low)
		}
	}
}

// Without the map the speed limit loses a transcription's pedal changes:
// the reason for widening them.
func TestOneSampleLiftIsLostToTheSpeedLimit(t *testing.T) {
	ped := stepped([2]int{158, 100}, [2]int{122, 100})
	LimitPedals(&se.Performance{Damper: ped}, false, false)
	if low := int(ped.Samples[100]); low <= PedalUp {
		t.Fatalf("the drop reached %d; expected it to stay up", low)
	}
}

func TestMapPedalsLeavesFullAndOnOffAlone(t *testing.T) {
	// A Zenph-like damper: deep presses with real lifts between.
	var s []byte
	for range 20 {
		for range 60 {
			s = append(s, 250)
		}
		for range 12 {
			s = append(s, 0)
		}
	}
	onOff := make([]byte, len(s))
	for i, v := range s {
		if v > 0 {
			onOff[i] = 255
		}
	}
	for _, c := range []struct {
		name string
		s    []byte
	}{{"deep", s}, {"on/off", onOff}} {
		p := &se.Performance{Damper: &se.Pedal{Samples: append([]byte(nil), c.s...)}}
		if r := MapPedals(p); r.Changed() {
			t.Errorf("%s: changed %+v", c.name, r)
		}
	}
}

func TestMapPedalsGainLimit(t *testing.T) {
	// A damper in steps resting at 100: deepened at most MaxPedalGain
	// times.
	var steps [][2]int
	for range 12 {
		steps = append(steps, [2]int{100, 50})
	}
	p := &se.Performance{Damper: stepped(steps...)}
	r := MapPedals(p)
	if r.Damper.Gain != MaxPedalGain || p.Damper.Samples[0] != 200 {
		t.Errorf("gain %.2f, sample %d", r.Damper.Gain, p.Damper.Samples[0])
	}
}

// A recorded pedal held part way (a Disklavier's, at 140 with real lifts)
// plays as it is: it may be the pianist's.
func TestMapPedalsLeavesRecordedHalfPedal(t *testing.T) {
	var s []byte
	for range 20 {
		for range 60 {
			s = append(s, 140)
		}
		for range 12 {
			s = append(s, 0)
		}
	}
	p := &se.Performance{Damper: &se.Pedal{Samples: s}}
	if r := MapPedals(p); r.Changed() || r.Damper.Segmented {
		t.Errorf("changed: %+v", r)
	}
}

func TestMapSoftPedalJoinsSteps(t *testing.T) {
	// A soft pedal in steps at 120 to 150 with one-sample (20 ms) drops:
	// the drops are filled and the pedal deepened.
	ped := stepped([2]int{120, 30}, [2]int{150, 20}, [2]int{130, 40}, [2]int{140, 25}, [2]int{125, 30},
		[2]int{135, 30}, [2]int{145, 20}, [2]int{130, 30}, [2]int{140, 30}, [2]int{120, 30})
	p := &se.Performance{Soft: ped}
	r := MapPedals(p)
	if !r.Soft.Segmented || r.Soft.Lifts != 9 {
		t.Fatalf("soft: %+v", r.Soft)
	}
	after := PieceSoft(p)
	if after.Presses != 1 || after.DownRest() < 230 {
		t.Errorf("soft after: %d presses, rests at %d", after.Presses, after.DownRest())
	}
}
