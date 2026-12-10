package piano

import (
	"math"

	"sepiano/se"
)

// Corrections for pieces transcribed from audio by Transkun on the owner's
// PC (the converter, docs/AUDIO.md), applied as they play; the files never
// change. Found by the first listening test, this piano recorded with an
// iPhone playing Zenph's originals and our transcriptions of Zenph's CD,
// and by the two CD studies against Zenph's own files (docs/LISTEN.md, "In
// depth"; docs/AUDIO.md):
//   - Transkun's soft pedal is invented: 35% of the Rachmaninoff CD where
//     Zenph's files have 0.1%, 43% of Gould's Goldberg where Zenph's
//     Steinway files have none, never at the same moments; and the
//     recording shows it heard (duller, a little softer). It is dropped.
//   - It strikes the treble harder than the rest, against Zenph's files:
//     about 9% from C5, rising from C6 to about 30% near the top, on both
//     CDs (and Kong's and Sony's transcribers do the same). The treble is
//     softened by TrebleFactor.
//   - Its damper lifts about 30 ms late and goes down about 15 ms early
//     (both CDs, 58 pieces). Lifts are moved LiftEarlierMs earlier and
//     presses PressLaterMs later, which agrees best with Zenph's damper.
// Missed repeated notes (a key struck again while it still sounds) cannot
// be put back here.

// AudioFix switches the corrections off one by one (each is on unless
// switched off). It is kept with the loudness maps (loudness.json).
type AudioFix struct {
	SoftKept   bool `json:"soft_kept,omitempty"`   // play Transkun's soft pedal
	TrebleKept bool `json:"treble_kept,omitempty"` // play the treble as transcribed
	DamperKept bool `json:"damper_kept,omitempty"` // play the damper's timing as transcribed
}

// Any says whether any correction is on.
func (f AudioFix) Any() bool { return !f.SoftKept || !f.TrebleKept || !f.DamperKept }

// The damper's timing: lifts earlier, presses later, and no press left
// shorter than MinPressMs (a shorter one keeps its middle).
const (
	LiftEarlierMs = 40
	PressLaterMs  = 10
	MinPressMs    = 60
)

// TrebleFactor is how much softer a key's notes are made, as a factor on
// the SE velocity (bigger is softer): 1 below C5, a short ramp into C5,
// about 9% from C5 to C6, then about 1.5% more a key, at most 39%.
// Measured key by key on the Rachmaninoff CD (recorded on this piano) and
// Gould's Goldberg, ln(Zenph velocity / Transkun velocity) against the
// middle octave: +0.08 to +0.11 from C5 to B5 on both, +0.11 at C6, +0.16,
// +0.19, +0.23, +0.27 by thirds up to D7.
func TrebleFactor(key int) float64 {
	var l float64
	switch {
	case key < 71:
		return 1
	case key == 71:
		l = 0.03
	case key == 72:
		l = 0.06
	case key <= 84:
		l = 0.09
	default:
		l = min(0.09+0.015*float64(key-84), 0.33)
	}
	return math.Exp(l)
}

// AudioFixed says what FixTranscription changed.
type AudioFixed struct {
	Soft   int // soft pedal samples let up
	Treble int // notes softened
	Damper int // damper samples changed
}

// Changed says whether anything changed.
func (r AudioFixed) Changed() bool { return r.Soft+r.Treble+r.Damper > 0 }

// FixTranscription applies the corrections that are on to perf, a piece
// Transkun transcribed. Silent presses stay silent and audible notes stay
// audible.
func FixTranscription(perf *se.Performance, f AudioFix) AudioFixed {
	var r AudioFixed
	if perf == nil {
		return r
	}
	if !f.SoftKept && perf.Soft != nil {
		for i, s := range perf.Soft.Samples {
			if s != 0 {
				perf.Soft.Samples[i] = 0
				r.Soft++
			}
		}
	}
	if !f.TrebleKept && perf.KB != nil {
		for i, e := range perf.KB.Events {
			if !e.On || e.Filler() || e.Vel == 0 || e.Vel >= SilentVelocity {
				continue
			}
			fac := TrebleFactor(int(e.Key))
			if fac == 1 {
				continue
			}
			v := uint16(min(math.Round(float64(e.Vel)*fac), SilentVelocity-1))
			if v != e.Vel {
				perf.KB.Events[i].Vel = v
				r.Treble++
			}
		}
	}
	if !f.DamperKept && perf.Damper != nil {
		r.Damper = retimeDamper(perf.Damper.Samples)
	}
	return r
}

// retimeDamper moves each press of an on-or-off damper (every sample 0 or
// one depth, as Transkun's are) later and each lift earlier, keeping
// every press at least MinPressMs long. A damper with depths in between
// (drawn by hand, say) is left alone. It returns the samples changed.
func retimeDamper(s []byte) int {
	var down byte
	for _, x := range s {
		if x == 0 {
			continue
		}
		if down != 0 && x != down {
			return 0
		}
		down = x
	}
	if down == 0 {
		return 0
	}
	ms := float64(se.DamperPeriod) * 1000 / se.TicksPerSecond
	late := int(math.Round(PressLaterMs / ms))
	early := int(math.Round(LiftEarlierMs / ms))
	least := int(math.Ceil(MinPressMs / ms))
	out := make([]byte, len(s))
	for i := 0; i < len(s); {
		if s[i] == 0 {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] != 0 {
			j++
		}
		a, b := i+late, j-early
		if j == len(s) {
			b = j // a pedal still down at the end lifts there (GentleEnding sees to it)
		}
		if n := j - i; b-a < least {
			keep := min(n, least)
			mid := (i + j) / 2
			a, b = mid-keep/2, mid-keep/2+keep
		}
		for k := max(a, 0); k < min(b, len(s)); k++ {
			out[k] = down
		}
		i = j
	}
	changed := 0
	for i := range s {
		if s[i] != out[i] {
			changed++
		}
	}
	copy(s, out)
	return changed
}
