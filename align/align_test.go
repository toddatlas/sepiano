package align

import (
	"math"
	"math/rand/v2"
	"testing"

	"sepiano/se"
)

// compose makes up a piece: chords of one to three notes of a scale, a
// beat of 150 to 600 ms apart. Times in ms from 0; each note held for two
// beats.
func compose(rng *rand.Rand, chords int) []Note {
	var ns []Note
	t := int32(0)
	root := 40 + rng.IntN(12)
	scale := []int{0, 2, 4, 5, 7, 9, 11}
	for range chords {
		beat := int32(150 + rng.IntN(450))
		used := map[int]bool{}
		for range 1 + rng.IntN(3) {
			k := root + scale[rng.IntN(len(scale))] + 12*rng.IntN(3)
			if !used[k] {
				used[k] = true
				ns = append(ns, Note{On: t, Off: t + 2*beat, Key: uint8(k)})
			}
		}
		t += beat
	}
	sortNotes(ns)
	return ns
}

// perform plays notes from at: tempo stretches the time (1.2 is 20%
// slower), rubato bends it by up to 300 ms, each onset is off by up to
// 15 ms, and a share slips of the notes is missed or played a key or two
// off (never the first or the last).
func perform(rng *rand.Rand, ns []Note, at int32, tempo, slips float64) []Note {
	tm := func(t int32) int32 {
		return at + int32(tempo*float64(t)+300*math.Sin(float64(t)/5000))
	}
	var out []Note
	for i, n := range ns {
		inner := i > 0 && i < len(ns)-1
		if inner && rng.Float64() < slips/2 {
			continue
		}
		if inner && rng.Float64() < slips/2 {
			n.Key += uint8(1 + rng.IntN(2))
		}
		jitter := int32(rng.IntN(31)) - 15
		n.On, n.Off = tm(n.On)+jitter, tm(n.Off)
		out = append(out, n)
	}
	sortNotes(out)
	return out
}

func piece(ns []Note) *Piece { return &Piece{Notes: ns, End: lastOnset(ns) + 3000} }

// A set of eight made-up pieces, each played with its own tempo, rubato and
// slips, with silences between; each piece played alone by someone else
// is found where it is, in order.
func TestFindInSet(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	var works [][]Note
	for range 8 {
		works = append(works, compose(rng, 60+rng.IntN(120)))
	}
	var set []Note
	type place struct{ start, last int32 }
	var where []place
	at := int32(1500)
	for _, w := range works {
		p := perform(rng, w, at, 0.85+0.35*rng.Float64(), 0.04)
		where = append(where, place{p[0].On, lastOnset(p)})
		set = append(set, p...)
		at = lastOnset(p) + 2000 + int32(rng.IntN(4000))
	}
	sortNotes(set)
	s := piece(set)
	prev := int32(-1)
	for i, w := range works {
		ref := piece(perform(rng, w, 1000, 0.85+0.35*rng.Float64(), 0.04))
		m, ok := Find(s, ref)
		if !ok {
			t.Fatalf("piece %d not found (confidence %.2f)", i+1, m.Confidence)
		}
		if d := m.StartMs - where[i].start; d < -100 || d > 100 {
			t.Errorf("piece %d starts at %d ms, not %d", i+1, m.StartMs, where[i].start)
		}
		if d := m.LastMs - where[i].last; d < -300 || d > 300 {
			t.Errorf("piece %d's last note at %d ms, not %d", i+1, m.LastMs, where[i].last)
		}
		if m.Confidence < 0.8 {
			t.Errorf("piece %d: confidence %.2f", i+1, m.Confidence)
		}
		if m.StartMs <= prev || m.EndMs < m.LastMs {
			t.Errorf("piece %d: %d-%d after %d", i+1, m.StartMs, m.EndMs, prev)
		}
		prev = m.LastMs
	}
	// A piece the set does not hold is not offered.
	other := piece(perform(rng, compose(rng, 150), 1000, 1, 0.04))
	if m, ok := Find(s, other); ok {
		t.Errorf("a piece not in the set found at %d ms (confidence %.2f)", m.StartMs, m.Confidence)
	}
}

// The set's pianist takes a repeat of the opening (A A B) that the other
// did not (A B): the piece starts at the first A, not the second. And one
// at the end (A B B): it ends after the second B.
func TestFindTakesRepeats(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	before := compose(rng, 80)
	after := compose(rng, 80)
	a, b := compose(rng, 40), compose(rng, 70)
	shift := func(ns []Note, by int32) []Note {
		out := make([]Note, len(ns))
		for i, n := range ns {
			out[i] = Note{On: n.On + by, Off: n.Off + by, Key: n.Key}
		}
		return out
	}
	la := lastOnset(a) + 400
	lb := lastOnset(b) + 400
	once := append(append([]Note{}, a...), shift(b, la)...)
	twiceA := append(append(append([]Note{}, a...), shift(a, la)...), shift(b, 2*la)...)
	twiceB := append(append(append([]Note{}, a...), shift(b, la)...), shift(b, la+lb)...)
	for _, c := range []struct {
		name string
		play []Note
	}{{"the opening repeated", twiceA}, {"the end repeated", twiceB}} {
		p0 := perform(rng, before, 1000, 1, 0.03)
		at := lastOnset(p0) + 4000
		p := perform(rng, c.play, at, 1.1, 0.03)
		at2 := lastOnset(p) + 4000
		p2 := perform(rng, after, at2, 1, 0.03)
		set := append(append(append([]Note{}, p0...), p...), p2...)
		sortNotes(set)
		ref := piece(perform(rng, once, 500, 0.95, 0.03))
		m, ok := Find(piece(set), ref)
		if !ok {
			t.Fatalf("%s: not found (confidence %.2f)", c.name, m.Confidence)
		}
		if d := m.StartMs - p[0].On; d < -100 || d > 100 {
			t.Errorf("%s: starts at %d ms, not %d", c.name, m.StartMs, p[0].On)
		}
		if d := m.LastMs - lastOnset(p); d < -300 || d > 300 {
			t.Errorf("%s: last note at %d ms, not %d", c.name, m.LastMs, lastOnset(p))
		}
	}
}

// The other pianist takes a repeat (A A B) that the set's did not (A B):
// a third to half of the piece alone has no partner, and it is still found
// where it is.
func TestFindReferenceRepeats(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	for _, sizes := range [][2]int{{30, 90}, {50, 70}, {60, 60}} {
		a, b := compose(rng, sizes[0]), compose(rng, sizes[1])
		shift := func(ns []Note, by int32) []Note {
			out := make([]Note, len(ns))
			for i, n := range ns {
				out[i] = Note{On: n.On + by, Off: n.Off + by, Key: n.Key}
			}
			return out
		}
		la := lastOnset(a) + 400
		once := append(append([]Note{}, a...), shift(b, la)...)
		twice := append(append(append([]Note{}, a...), shift(a, la)...), shift(b, 2*la)...)
		before := perform(rng, compose(rng, 80), 1000, 1, 0.03)
		p := perform(rng, once, lastOnset(before)+4000, 1.1, 0.03)
		after := perform(rng, compose(rng, 80), lastOnset(p)+4000, 1, 0.03)
		set := append(append(append([]Note{}, before...), p...), after...)
		sortNotes(set)
		m, ok := Find(piece(set), piece(perform(rng, twice, 500, 1, 0.03)))
		if !ok || m.StartMs-p[0].On < -100 || m.StartMs-p[0].On > 100 || m.LastMs-lastOnset(p) < -300 || m.LastMs-lastOnset(p) > 300 {
			t.Errorf("A of %d chords, B of %d: %v %+v; the piece is at %d-%d", sizes[0], sizes[1], ok, m, p[0].On, lastOnset(p))
		}
	}
}

// The end is where the last notes stop sounding: the keys up, then the
// damper; never past the next piece's first note.
func TestSoundEnd(t *testing.T) {
	ns := []Note{{On: 0, Off: 500, Key: 60}, {On: 9000, Off: 10000, Key: 64}, {On: 9000, Off: 9500, Key: 67}, {On: 20000, Off: 21000, Key: 60}}
	damper := make([]byte, 2500)
	for i := 950; i < 1300; i++ {
		damper[i] = 255 // down from 9.5 s to 13 s
	}
	set := &Piece{Notes: ns, Damper: damper, End: 25000}
	if got := soundEnd(set, 0, 2); got != 13000 {
		t.Errorf("with the damper down to 13 s: %d", got)
	}
	set.Notes[3].On = 12000
	if got := soundEnd(set, 0, 2); got != 12000 {
		t.Errorf("with the next piece at 12 s: %d", got)
	}
	set.Damper = nil
	if got := soundEnd(set, 0, 2); got != 10000 {
		t.Errorf("without a damper: %d", got)
	}
}

// Silent presses (velocity 0, or 640 and more) are not notes that sound.
func TestFromPerformance(t *testing.T) {
	kb := &se.KB{Events: []se.Event{
		{Tick: 800, Key: 60, On: true, Vel: 300}, {Tick: 1600, Key: 60},
		{Tick: 800, Key: 64, On: true, Vel: 0}, {Tick: 1600, Key: 64},
		{Tick: 1200, Key: 67, On: true, Vel: 700}, {Tick: 1600, Key: 67},
		{Tick: 2400, Key: 72, On: true, Vel: 100}, {Tick: 3200, Key: 72},
	}, End: 4000}
	p := FromPerformance(&se.Performance{KB: kb, Damper: &se.Pedal{Samples: []byte{0, 255}}})
	want := []Note{{On: 1000, Off: 2000, Key: 60}, {On: 3000, Off: 4000, Key: 72}}
	if len(p.Notes) != len(want) || p.Notes[0] != want[0] || p.Notes[1] != want[1] {
		t.Errorf("notes %v, want %v", p.Notes, want)
	}
	if p.End != 5000 || len(p.Damper) != 2 {
		t.Errorf("end %d, damper %v", p.End, p.Damper)
	}
}

// A set of 40 minutes and a piece of 40 seconds, the costliest case
// (the shortest frames): well under the Pi's budget.
func BenchmarkFindLongSet(b *testing.B) {
	rng := rand.New(rand.NewPCG(5, 6))
	var set []Note
	at := int32(0)
	var short []Note
	for i := range 40 {
		w := compose(rng, 160)
		if i == 25 {
			short = w[:len(w)/3]
		}
		p := perform(rng, w, at, 1, 0.03)
		set = append(set, p...)
		at = lastOnset(p) + 3000
	}
	sortNotes(set)
	s, ref := piece(set), piece(perform(rng, short, 0, 1.1, 0.03))
	b.ResetTimer()
	for range b.N {
		Find(s, ref)
	}
}
