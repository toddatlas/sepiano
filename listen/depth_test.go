package listen

import (
	"math"
	"math/rand/v2"
	"testing"
)

// A piece and its "transcription": the second without the first's quick
// repeats, its treble asked 43% harder. The pair's depth says so, and
// finds nothing else.
func TestPairDepth(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 10))
	keysUsed := []int{45, 50, 55, 59, 62, 66, 69, 73, 76, 80, 83, 86, 90}
	var a []Note
	on := 0.5
	for on < 27 {
		k := keysUsed[rng.IntN(len(keysUsed))]
		v := 60 + rng.IntN(200)
		if rng.IntN(6) == 0 { // a chord, its top note louder
			a = append(a, Note{Key: 48, On: on, Off: on + 0.3, Vel: v}, Note{Key: 55, On: on, Off: on + 0.3, Vel: v},
				Note{Key: 64, On: on + 0.01, Off: on + 0.3, Vel: v / 2})
		} else {
			a = append(a, Note{Key: k, On: on, Off: on + 0.09, Vel: v})
			if rng.IntN(5) == 0 { // struck again 0.1 s later
				a = append(a, Note{Key: k, On: on + 0.1, Off: on + 0.22, Vel: v + 40})
			}
		}
		on += 0.3 + 0.2*rng.Float64()
	}
	ex := Expected{Tracks: []Track{{Title: "original", Start: 0, End: 30}, {Title: "transcription", Start: 30, End: 60}}, Damper: make([]byte, 6000)}
	ex.Notes = append(ex.Notes, a...)
	repeats := 0
	for i, n := range a {
		if i > 0 && a[i-1].Key == n.Key && n.On-a[i-1].On < 0.15 {
			repeats++
			continue // the transcription hears it as one
		}
		n.Track, n.On, n.Off = 1, n.On+30, n.Off+30
		if n.Key >= 72 {
			n.Vel = int(math.Round(float64(n.Vel) * 0.7))
		}
		ex.Notes = append(ex.Notes, n)
	}
	sortNotes(ex.Notes)
	res := Analyze(synth(ex, 1.9, nil), ex)
	if len(res.Pairs) != 1 || res.Pairs[0].Depth == nil {
		t.Fatalf("pairs: %+v", res.Pairs)
	}
	d := res.Pairs[0].Depth
	if d.Missing != repeats || d.MissingRepeats < 0.99 || d.Extra != 0 {
		t.Errorf("missing %d (want %d), repeats %.0f%%, extra %d", d.Missing, repeats, 100*d.MissingRepeats, d.Extra)
	}
	for _, r := range d.Registers {
		treble := r.Name == "C5 to B5" || r.Name == "C6 up"
		switch {
		case treble && (math.Abs(r.SpeedPct-43) > 5 || r.LevelDB < 2 || r.LevelDB > 4.5):
			t.Errorf("%s: asked %+.0f%%, heard %+.1f dB; want about +43%%, +3 dB", r.Name, r.SpeedPct, r.LevelDB)
		case !treble && (math.Abs(r.SpeedPct) > 2 || math.Abs(r.LevelDB) > 1):
			t.Errorf("%s: asked %+.0f%%, heard %+.1f dB; want nothing", r.Name, r.SpeedPct, r.LevelDB)
		}
	}
	if math.Abs(d.ToneDB) > 1 || d.Sound < 0.8 || d.OnsetMs > 3 {
		t.Errorf("tone %+.1f dB, sound alike %.2f, onsets %.1f ms", d.ToneDB, d.Sound, d.OnsetMs)
	}
	if d.TopA < 3 || math.Abs(d.TopA-d.TopB) > 1.5 || math.Abs(d.BalanceA-d.BalanceB) > 1 {
		t.Errorf("chords: top %+.1f / %+.1f dB, balance %.1f / %.1f dB", d.TopA, d.TopB, d.BalanceA, d.BalanceB)
	}
}

func sortNotes(ns []Note) {
	for i := 1; i < len(ns); i++ {
		for j := i; j > 0 && ns[j].On < ns[j-1].On; j-- {
			ns[j], ns[j-1] = ns[j-1], ns[j]
		}
	}
}
