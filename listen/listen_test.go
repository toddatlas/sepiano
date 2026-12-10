package listen

import (
	"math"
	"math/rand/v2"
	"testing"
)

// synth makes a recording of the expected notes with simple piano-like
// tones (six partials, a slow decay, a quick one once let go), starting
// lead seconds into it, with faults: a key that strikes late, one that
// sounds louder than asked, one whose damper lands late.
type fault struct {
	strikeMs, extraDB, releaseMs float64
	silent                       bool // never sounds
}

func synth(ex Expected, lead float64, faults map[int]fault) []float32 {
	end := lead
	for _, n := range ex.Notes {
		end = math.Max(end, lead+n.Off+1.5)
	}
	if l := lead + float64(len(ex.Damper))/100 + 1; l > end {
		end = l // a recording runs on past the pedal's last lift
	}
	out := make([]float32, int(end*SampleRate))
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range out {
		out[i] = float32(rng.NormFloat64() * 1e-4) // a quiet room
	}
	for _, n := range ex.Notes {
		f := faults[n.Key]
		if f.silent {
			continue
		}
		f0 := 440 * math.Pow(2, float64(n.Key-69)/12)
		amp := 0.02 * (640 / float64(n.Vel)) * math.Pow(10, f.extraDB/20)
		on := lead + n.On + f.strikeMs/1000
		// Let go: damped then, or when the damper pedal next comes up.
		up := n.Off
		for up < n.Off+30 && ex.damperAt(up) >= 128 {
			up += 0.01
		}
		off := lead + up + f.releaseMs/1000
		for i := int(on * SampleRate); i < len(out); i++ {
			t := float64(i)/SampleRate - on
			env := math.Exp(-t / 1.5)
			if tt := float64(i)/SampleRate - off; tt > 0 {
				env *= math.Exp(-tt / 0.04)
			}
			if env < 1e-5 {
				break
			}
			v := 0.0
			for h := 1; h <= 6; h++ {
				v += math.Sin(2*math.Pi*float64(h)*f0*t) / float64(h)
			}
			out[i] += float32(amp * env * math.Min(1, t/0.002) * v)
		}
	}
	return out
}

// melody: notes 0.25 to 0.45 s apart (unevenly, as music is) on seven
// keys sharing no partials, at changing loudness, starting at start
// (seconds) for dur seconds.
func melody(track int, start, dur float64, rng *rand.Rand) []Note {
	keysUsed := []int{59, 60, 62, 64, 65, 67, 69}
	var out []Note
	on := start
	for i := 0; on < start+dur; i++ {
		out = append(out, Note{Track: track, Key: keysUsed[i%len(keysUsed)], On: on, Off: on + 0.22, Vel: 40 + rng.IntN(300)})
		on += 0.25 + 0.2*rng.Float64()
	}
	return out
}

func TestAnalyze(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	ex := Expected{Tracks: []Track{{Title: "one", Start: 0, End: 30}, {Title: "again", Start: 30, End: 60}}}
	a := melody(0, 0.5, 28, rng)
	ex.Notes = append(ex.Notes, a...)
	for _, n := range a { // the same piece again
		n.Track, n.On, n.Off = 1, n.On+30, n.Off+30
		ex.Notes = append(ex.Notes, n)
	}
	ex.Damper = make([]byte, 6000)
	faults := map[int]fault{64: {strikeMs: 30}, 67: {extraDB: 6}, 60: {releaseMs: 80}}
	res := Analyze(synth(ex, 2.3, faults), ex)

	for i, tr := range res.Tracks {
		if !tr.Found || math.Abs(tr.Offset-2.3) > 0.02 {
			t.Errorf("track %d: found %v at %+.3f s, want 2.3", i, tr.Found, tr.Offset)
		}
		if tr.Loudness < 0.9 {
			t.Errorf("track %d: loudness follows the file at %.3f", i, tr.Loudness)
		}
	}
	if res.Heard < 0.95 {
		t.Errorf("heard %.1f%% of the notes", 100*res.Heard)
	}
	key := func(k int) KeyResult { return res.Keys[k-lowKey] }
	flagged := func(k int, f string) bool {
		for _, x := range key(k).Flags {
			if x == f {
				return true
			}
		}
		return false
	}
	if k := key(64); math.Abs(k.StrikeOff-30) > 10 || !flagged(64, "strike") {
		t.Errorf("E4 strikes 30 ms late: measured %+.1f ms against its neighbours, flags %v", k.StrikeOff, k.Flags)
	}
	if k := key(67); math.Abs(k.LevelOff-6) > 2 || !flagged(67, "level") {
		t.Errorf("G4 sounds 6 dB louder: measured %+.1f dB, flags %v", k.LevelOff, k.Flags)
	}
	if k := key(60); math.Abs(k.ReleaseOff-80) > 25 || !flagged(60, "release") {
		t.Errorf("C4's damper lands 80 ms late: measured %+.1f ms (%d releases), flags %v", k.ReleaseOff, k.Releases, k.Flags)
	}
	for _, k := range []int{59, 62, 65, 69} {
		if f := key(k).Flags; len(f) > 0 {
			t.Errorf("%d flagged %v with nothing wrong", k, f)
		}
	}
	if len(res.Pairs) != 1 || res.Pairs[0].Compare.Level < 0.9 || res.Pairs[0].Compare.Matched != len(a) {
		t.Fatalf("pairs: %+v", res.Pairs)
	}
}

// A recording that does not hold the piece: nothing found.
func TestAnalyzeNotFound(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	ex := Expected{Tracks: []Track{{Start: 0, End: 30}}, Notes: melody(0, 0.5, 28, rng), Damper: make([]byte, 3000)}
	other := Expected{Notes: melody(0, 0.5, 28, rand.New(rand.NewPCG(7, 8)))}
	for i := range other.Notes {
		other.Notes[i].Key += 5 // another tune
		other.Notes[i].On += 0.11 * float64(i%3)
	}
	res := Analyze(synth(other, 1, nil), ex)
	if res.Tracks[0].Found && res.Heard > 0.5 {
		t.Errorf("found the piece in another tune: strength %.1f, heard %.0f%%", res.Tracks[0].Strength, 100*res.Heard)
	}
}
