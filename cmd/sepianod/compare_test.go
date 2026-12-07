package main

import (
	"math"
	"testing"
)

// The test performance is the reference shifted by 0.9 s and 0.2% slower
// (and the tune repeats every 10 s, so 10.9 s fits nearly as well),
// with one note missing, one invented, one an octave out, and each onset a
// few milliseconds off.
func TestComparePerfs(t *testing.T) {
	const hz = 800
	var ref, test perfDoc
	ref.TickHz, test.TickHz = hz, hz
	for i := range 200 {
		key := uint32(40 + (i*7)%40)
		on := 1.0 + float64(i)*0.25
		ref.Notes = append(ref.Notes, [4]uint32{key, uint32(on * hz), uint32((on + 0.2) * hz), uint32(80 + i%60)})
		switch i {
		case 50: // missed
			continue
		case 60: // an octave up
			key += 12
		}
		jitter := float64(i%5-2) * 0.003
		ton := on*1.002 + 0.9 + jitter
		test.Notes = append(test.Notes, [4]uint32{key, uint32(ton * hz), uint32((ton + 0.2) * hz), uint32(85 + i%60)})
	}
	test.Notes = append(test.Notes, [4]uint32{100, uint32(30 * hz), uint32(30.1 * hz), 90}) // invented
	r := comparePerfs(ref, test, 0.05, false)
	if r.Matched != 198 || r.Ref != 200 || r.Test != 200 { // 199 kept and one invented
		t.Fatalf("matched %d of %d (test %d); shift %.3f scale %.5f", r.Matched, r.Ref, r.Test, r.Shift, r.Scale)
	}
	if r.Octave != 1 {
		t.Errorf("octave slips %d, want 1", r.Octave)
	}
	if math.Abs(r.Shift-0.9) > 0.01 || math.Abs(r.Scale-1.002) > 0.0005 {
		t.Errorf("shift %.3f scale %.4f", r.Shift, r.Scale)
	}
	if r.OnsetMedMs > 6 || r.VelCorr < 0.99 {
		t.Errorf("onset %.1f ms, loudness r %.2f", r.OnsetMedMs, r.VelCorr)
	}
}
