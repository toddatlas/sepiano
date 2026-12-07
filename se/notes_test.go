package se

import (
	"testing"
	"time"
)

// Straight from a transcriber's notes: times and loudness rounded once to
// the SE scales, overlaps resolved, pedals sampled, and a valid file.
func TestFromFound(t *testing.T) {
	f := Found{
		Notes: []FoundNote{
			{Start: 1.0000, End: 1.5, Key: 60, Loudness: 66.4},
			{Start: 1.0006, End: 1.4, Key: 64, Loudness: 66}, // 1.0006 s: tick 1600.48
			{Start: 1.0007, End: 1.4, Key: 67, Loudness: 67}, // 1.0007 s: tick 1600.56
			{Start: 1.2, End: 1.9, Key: 60, Loudness: 30},    // struck again before the first let go
			{Start: 2.0, End: 2.3, Key: 72, Loudness: 50},
			{Start: 2.0, End: 2.6, Key: 72, Loudness: 80}, // twice at once: one note
		},
		Damper: [][2]float64{{1.0, 2.0}},
		Soft:   [][2]float64{{0.004, 0.012}}, // shorter than a sample: still one
	}
	p, err := FromFound(f, DefaultCurve, time.Second, "test\r\n")
	if err != nil {
		t.Fatal(err)
	}
	type ev struct {
		tick uint32
		key  byte
		on   bool
	}
	var got []ev
	vel := map[uint32]map[byte]uint16{}
	for _, e := range p.KB.Events {
		got = append(got, ev{e.Tick, e.Key, e.On})
		if e.On {
			if vel[e.Tick] == nil {
				vel[e.Tick] = map[byte]uint16{}
			}
			vel[e.Tick][e.Key] = e.Vel
		}
	}
	want := []ev{
		{1600, 60, true}, {1600, 64, true}, {1601, 67, true},
		{1760, 60, false}, {1760, 60, true}, // cut short, struck again
		{1920, 64, false}, {1920, 67, false},
		{2320, 60, false},
		{2400, 72, true}, {2880, 72, false}, // held the longer
	}
	if len(got) != len(want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event %d: %v, want %v (all %v)", i, got[i], want[i], got)
		}
	}
	// 66.4 lies between 66 and 67 on the SE scale, rounded once.
	v664, v66, v67 := vel[1600][60], DefaultCurve.ToSE(66), DefaultCurve.ToSE(67)
	if !(v67 < v664 && v664 < v66) || v664 != DefaultCurve.ToSEFrom(66.4) {
		t.Errorf("66.4 → %d, between %d and %d", v664, v67, v66)
	}
	if vel[2400][72] != DefaultCurve.ToSE(80) {
		t.Errorf("twice at once: velocity %d, want the louder %d", vel[2400][72], DefaultCurve.ToSE(80))
	}
	// The damper down from the sample nearest 1 s (+1 s lead-in) to the
	// one nearest 2 s; the brief soft press keeps one sample.
	for i, s := range p.Damper.Samples {
		if down := i >= 200 && i < 300; (s == 255) != down {
			t.Fatalf("damper sample %d = %d", i, s)
		}
	}
	if n := countDown(p.Soft.Samples); n != 1 {
		t.Errorf("soft pedal down for %d samples, want 1", n)
	}
	// A valid SE performance, read back the same.
	kb, lp, sp, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	k2, err := ParseKB(kb)
	if err != nil {
		t.Fatal(err)
	}
	presses := 0
	for _, e := range k2.Notes() {
		if e.On {
			presses++
		}
	}
	if presses != 5 {
		t.Errorf("read back %d notes, want 5", presses)
	}
	if _, err := ParsePedal(lp); err != nil {
		t.Error(err)
	}
	if _, err := ParsePedal(sp); err != nil {
		t.Error(err)
	}
	if _, err := FromFound(Found{}, nil, 0, ""); err == nil {
		t.Error("no notes: no error")
	}
}

func countDown(s []byte) int {
	n := 0
	for _, v := range s {
		if v > 0 {
			n++
		}
	}
	return n
}
