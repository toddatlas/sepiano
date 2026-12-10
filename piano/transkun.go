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
//   - Its loudness (SE velocity, through the Disklavier curve) is already
//     close to Zenph's, note by note: on the Rachmaninoff CD a note it
//     makes 86 Zenph's file has at 85, 115 at 108, 146 at 134; only its
//     loudest are louder (37 where Zenph has 48). A collection's loudness
//     map, which moves a collection's spread of loudness onto the Zenph
//     files' (loudness.go), is wrong for it: two quiet Jarrett ballads from
//     YouTube were pushed nearly twice as hard, their accents to the
//     piano's very loudest ("very jabby notes", the owner, 2026-12-09).
//     Its pieces take TranskunVelocity instead, the same for all of them,
//     so a quiet recording stays quiet.
// Missed repeated notes (a key struck again while it still sounds) cannot
// be put back here.

// AudioFix switches the corrections off one by one (each is on unless
// switched off). It is kept with the loudness maps (loudness.json).
type AudioFix struct {
	SoftKept   bool `json:"soft_kept,omitempty"`   // play Transkun's soft pedal
	TrebleKept bool `json:"treble_kept,omitempty"` // play the treble as transcribed
	DamperKept bool `json:"damper_kept,omitempty"` // play the damper's timing as transcribed
	// MapKept: the collection's loudness map, not TranskunVelocity.
	MapKept bool `json:"map_kept,omitempty"`
}

// Any says whether any correction is on.
func (f AudioFix) Any() bool { return !f.SoftKept || !f.TrebleKept || !f.DamperKept || !f.MapKept }

// transkunLoud is Transkun's SE velocity against Zenph's for the same
// notes: the median Zenph velocity of each band of Transkun's, on the
// Rachmaninoff CD (recorded on this piano; 57,590 notes matched). The ends
// carry on the same way, the loudest kept no louder than the guard allows
// and the softest audible.
var transkunLoud = [][2]float64{
	{10, 22}, {37, 48}, {48, 54}, {68, 67}, {86, 85}, {115, 108}, {146, 134},
	{187, 177}, {243, 230}, {311, 285}, {639, 600},
}

// TranskunVelocity is the velocity a note Transkun transcribed plays at on
// this piano: its own, moved onto Zenph's scale (transkunLoud, between its
// points on a log scale). Silent presses stay silent.
func TranskunVelocity(v uint16) uint16 {
	if v == 0 || v >= SilentVelocity {
		return v
	}
	x := math.Log(float64(v))
	pts := transkunLoud
	if x <= math.Log(pts[0][0]) {
		return uint16(pts[0][1])
	}
	for i := 1; i < len(pts); i++ {
		a, b := math.Log(pts[i-1][0]), math.Log(pts[i][0])
		if x <= b {
			ya, yb := math.Log(pts[i-1][1]), math.Log(pts[i][1])
			y := ya + (yb-ya)*(x-a)/(b-a)
			return uint16(min(math.Round(math.Exp(y)), SilentVelocity-1))
		}
	}
	return uint16(pts[len(pts)-1][1])
}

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
	Soft     int // soft pedal samples let up
	Loudness int // notes moved onto Zenph's scale
	Treble   int // notes softened
	Damper   int // damper samples changed
}

// Changed says whether anything changed.
func (r AudioFixed) Changed() bool { return r.Soft+r.Loudness+r.Treble+r.Damper > 0 }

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
	if !f.MapKept && perf.KB != nil {
		for i, e := range perf.KB.Events {
			if !e.On || e.Filler() {
				continue
			}
			if v := TranskunVelocity(e.Vel); v != e.Vel {
				perf.KB.Events[i].Vel = v
				r.Loudness++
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
