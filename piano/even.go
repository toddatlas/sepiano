package piano

import (
	"math"
	"sort"

	"sepiano/se"
)

// Evening out loudness, as a measure only (docs/AUDIO.md, "Better loudness
// from audio"). A transcriber hears each note's loudness on its own, and its
// guesses scatter: in Gould's 1955 Goldberg, transcribed from the CD, a
// note's loudness jumps from the note before it in its voice by 12.6% (the
// median), where Zenph's re-performance of the same recording jumps by 8.1%.
// Pulling each note 30% toward the notes around it brings the jumps to 8.6%
// and keeps the agreement with Zenph's loudness (0.68 to 0.69).
//
// It is NOT applied to anything that plays (the owner, 2026-12-07): in
// classical playing, sudden changes of loudness and colour can be the
// interpretation, and evening out cannot tell them from the transcriber's
// errors; it would also pull a melody note toward a softer accompaniment
// near it. It stays here so `sepianod compare -even` can measure what it
// would do, and JitterSurvey measures how much loudness jumps.

// The evening's settings, chosen on the Goldberg (tracks left out in turn).
const (
	EvenStrength = 0.3 // how far toward the neighbours' loudness
	EvenTime     = 0.3 // seconds: the neighbours' weight falls off over this (one sigma)
	EvenKeys     = 8.0 // keys: likewise across the keyboard
	evenReach    = 0.9 // seconds: neighbours further away are not counted (3 sigma)
	evenMinVel   = 4   // the loudest velocity an SE file holds
)

// EvenNote is a note for EvenVelocities: when it starts, its key and its SE
// velocity (smaller is louder).
type EvenNote struct {
	At  float64 // seconds
	Key int
	Vel uint16
}

// audible says whether an SE velocity sounds (0 and SilentVelocity and
// above are silent presses).
func audible(v uint16) bool { return v > 0 && v < SilentVelocity }

// EvenVelocities returns the notes' velocities evened out (see above), in
// the notes' order. Silent presses keep theirs.
func EvenVelocities(notes []EvenNote, strength float64) []uint16 {
	out := make([]uint16, len(notes))
	idx := make([]int, 0, len(notes))
	for i, n := range notes {
		out[i] = n.Vel
		if audible(n.Vel) {
			idx = append(idx, i)
		}
	}
	if strength <= 0 || len(idx) < 2 {
		return out
	}
	sort.SliceStable(idx, func(a, b int) bool { return notes[idx[a]].At < notes[idx[b]].At })
	logv := make([]float64, len(idx))
	for j, i := range idx {
		logv[j] = math.Log(float64(notes[i].Vel))
	}
	lo := 0
	for j, i := range idx {
		at := notes[i].At
		for notes[idx[lo]].At < at-evenReach {
			lo++
		}
		var sw, sx float64
		for k := lo; k < len(idx); k++ {
			d := notes[idx[k]].At - at
			if d > evenReach {
				break
			}
			if k == j {
				continue
			}
			dk := float64(notes[idx[k]].Key - notes[i].Key)
			w := math.Exp(-0.5*(d/EvenTime)*(d/EvenTime) - 0.5*(dk/EvenKeys)*(dk/EvenKeys))
			sw += w
			sx += w * logv[k]
		}
		if sw < 1e-6 {
			continue // alone: nothing to even against
		}
		x := logv[j] + strength*(sx/sw-logv[j])
		v := math.Round(math.Exp(x))
		out[i] = uint16(min(max(v, evenMinVel), SilentVelocity-1))
	}
	return out
}

// JitterSurvey measures how much loudness jumps from note to note, over one
// piece or many: for each audible note, the note before it in its voice
// (the nearest key within 7, started 0.05 to 0.8 s before), and the size of
// the jump as a ratio (0.12: 12% louder or softer). The jumps are kept as
// a histogram, so a survey of 40,000 pieces takes little memory.
type JitterSurvey struct {
	counts [jitterBins + 1]int // by log ratio, jitterStep wide; the last holds the rest
	n      int
}

const (
	jitterStep = 0.0005 // log units: a twentieth of a percent
	jitterBins = 4000   // up to a log ratio of 2 (7 times louder or softer)
)

// Add measures one piece's jumps.
func (s *JitterSurvey) Add(kb *se.KB) {
	var notes []EvenNote
	for _, e := range kb.Events {
		if e.On && !e.Filler() && audible(e.Vel) {
			notes = append(notes, EvenNote{At: float64(e.Tick) / se.TicksPerSecond, Key: int(e.Key), Vel: e.Vel})
		}
	}
	s.AddNotes(notes)
}

// AddNotes measures the jumps among notes (any order).
func (s *JitterSurvey) AddNotes(notes []EvenNote) {
	ns := append([]EvenNote(nil), notes...)
	sort.SliceStable(ns, func(a, b int) bool { return ns[a].At < ns[b].At })
	for i := range ns {
		best := -1
		for j := i - 1; j >= 0 && ns[i].At-ns[j].At <= 0.8; j-- {
			if ns[i].At-ns[j].At < 0.05 || abs(ns[i].Key-ns[j].Key) > 7 {
				continue
			}
			if best < 0 || abs(ns[i].Key-ns[j].Key) < abs(ns[i].Key-ns[best].Key) {
				best = j
			}
		}
		if best >= 0 {
			d := math.Abs(math.Log(float64(ns[i].Vel) / float64(ns[best].Vel)))
			s.counts[min(int(d/jitterStep), jitterBins)]++
			s.n++
		}
	}
}

// Median is the median jump, as a ratio (0.12 for 12%); 0 with none.
func (s *JitterSurvey) Median() float64 {
	if s.n == 0 {
		return 0
	}
	seen := 0
	for b, c := range s.counts {
		seen += c
		if 2*seen > s.n {
			return math.Exp((float64(b)+0.5)*jitterStep) - 1
		}
	}
	return math.Exp(jitterBins*jitterStep) - 1
}
