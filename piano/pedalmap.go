package piano

import (
	"math"

	"sepiano/se"
)

// The pedal map (docs/LIBRARIES.md, "Pedal depth"): converted MIDI's pedals
// brought to the depths the Zenph files use on SE pianos, piece by piece,
// as they play. The files never change.
//
// What the measurements showed (sepianod pedals, 2026-11-29):
//   - The Zenph files' damper rests either lightly (16 to 95) or well down
//     (PedalFull and deeper; most of it 240 to 255), and almost never
//     between: there the dampers are part lifted and damp the notes they
//     should let ring.
//   - Transcriptions from audio (ATEPP) give the damper as flat steps at
//     arbitrary depths, 120 to 186 for Arrau's Chopin: in that band. Each
//     pedal change is a single 10 ms drop to 0; the speed limit for the
//     mechanism (SafePedals) then turns it into a dip only part way up, so
//     the dampers never reach the strings and the change is lost. The
//     Zenph files' lifts between presses last 40 ms at the least (a tenth
//     of them), 120 ms typically.
//
// So the map changes a pedal of a piece of converted MIDI only when it is
// drawn in steps (most of its lifts SegmentLiftMs or shorter): its depths
// are then a transcription's numbers, not a foot's. 8,535 of ATEPP's 8,545
// dampers are (and 8,005 soft pedals); no recorded performance (MAESTRO,
// ASAP, the e-Competition), roll or other transcription is. Such a pedal:
//   - damper: a pedal change the transcription split in two (a press
//     shorter than SplitPressMs between two such lifts) becomes one lift,
//     and each other such lift is made MinLiftMs long, by putting the next
//     press down later, so the dampers reach the strings;
//   - soft pedal: its brief lifts are filled (the soft pedal shifts the
//     action; lifting it for 20 ms does nothing but move it);
//   - both are deepened in proportion until they rest, held down, at the
//     target (0 stays 0, the order of depths stays), at most MaxPedalGain
//     times, never made shallower.
// A recorded pedal plays as it is, part-way holds included: 2 to 5% of the
// Disklavier performances hold the damper mostly part way (sepianod
// pedals), which may well be the pianist's. A collection's fit adjusts any
// of it by ear, and SafePedals limits the speed.

// Targets: the Zenph files' resting depths when down (DownRest), measured
// on the owner's 305 Zenph Steinway files: the damper 248, the soft
// pedal 255 (the Disklavier performances' soft pedal rests at 255 too).
const (
	DamperTarget = 248
	SoftTarget   = 250
)

// MaxPedalGain is the most a pedal is deepened (a piece resting at 125 or
// deeper reaches the target).
const MaxPedalGain = 2.0

// SegmentLiftMs: a lift this short or shorter is a transcription's mark of
// a pedal change, not a lift a foot makes. MinLiftMs is how long such a
// lift is made: down to the strings and back, at the mechanism's speed
// limit, with some 30 ms resting on them.
const (
	SegmentLiftMs = 20
	MinLiftMs     = 80
)

// SplitPressMs: in a damper drawn in steps, a press shorter than this with
// a lift of SegmentLiftMs or less on each side is one pedal change that the
// transcription split in two, and is lifted with them. A third of the
// presses in ATEPP's Chopin are such; 0.1% of the Zenph files' and none of
// MAESTRO's are (2026-11-29). The lift then lasts some 110 to 160 ms, as
// the Zenph files' typically do (120 ms).
const SplitPressMs = 150

// downFrom is the shallowest resting depth counted as "down" when working
// out a piece's depth: below it the foot rests on the pedal with the
// dampers still on the strings.
const downFrom = 96

// Segmented says whether the pedal is drawn in steps: most of its lifts
// (and at least 8) last SegmentLiftMs or less.
func (s PedalStats) Segmented() bool {
	return s.Lifts >= 8 && s.ShortLifts*2 >= s.Lifts
}

// DownRest is the median depth the pedal rests at when down (downFrom or
// deeper); 0 if it never rests there.
func (s PedalStats) DownRest() int {
	var h pedalHist
	copy(h[downFrom:], s.holds[downFrom:])
	return h.pct(0.5)[0]
}

// PedalChange is what the map did to one pedal of a piece.
type PedalChange struct {
	Gain      float64 `json:"gain"`      // depth × this (1: unchanged)
	Rest      int     `json:"rest"`      // where it rested when down, before
	Segmented bool    `json:"segmented"` // drawn in steps
	Lifts     int     `json:"lifts"`     // lifts made longer (damper) or filled (soft)
	Samples   int     `json:"samples"`   // samples changed
}

// PedalMapResult is what MapPedals did to a piece.
type PedalMapResult struct {
	Damper PedalChange `json:"damper"`
	Soft   PedalChange `json:"soft"`
}

// Changed says whether the map changed anything.
func (r PedalMapResult) Changed() bool { return r.Damper.Samples+r.Soft.Samples > 0 }

// MapPedals maps a converted piece's pedals in place (see above).
func MapPedals(p *se.Performance) PedalMapResult {
	var r PedalMapResult
	if p.Damper != nil {
		st := PieceDamper(p)
		r.Damper = mapPedal(p.Damper, st, DamperTarget, false)
	}
	if p.Soft != nil {
		st := PieceSoft(p)
		r.Soft = mapPedal(p.Soft, st, SoftTarget, true)
	}
	return r
}

func mapPedal(ped *se.Pedal, st PedalStats, target int, soft bool) PedalChange {
	c := PedalChange{Gain: 1, Rest: st.DownRest(), Segmented: st.Segmented()}
	// Only a pedal drawn in steps: its depths are a transcription's, not a
	// foot's. A recorded pedal (a Disklavier's, a roll's) plays as it is,
	// part-way holds included; the fit adjusts it by ear.
	if st.OnOff || st.Presses == 0 || !c.Segmented {
		return c
	}
	before := append([]byte(nil), ped.Samples...)
	short := max(1, SegmentLiftMs/st.PeriodMs)
	if soft {
		c.Lifts = fillLifts(ped.Samples, short)
	} else {
		c.Lifts = joinSplitChanges(ped.Samples, short, SplitPressMs/st.PeriodMs)
		c.Lifts += widenLifts(ped.Samples, short, MinLiftMs/st.PeriodMs)
	}
	if c.Rest > 0 && c.Rest < target {
		c.Gain = math.Min(MaxPedalGain, float64(target)/float64(c.Rest))
		for i, v := range ped.Samples {
			if v > PedalUp {
				ped.Samples[i] = byte(math.Min(255, math.Round(float64(v)*c.Gain)))
			}
		}
	}
	for i := range before {
		if before[i] != ped.Samples[i] {
			c.Samples++
		}
	}
	return c
}

// lifts finds the lifts between presses: [start, end) of each run of
// samples at PedalUp or less with a press on both sides.
func lifts(s []byte) [][2]int {
	var out [][2]int
	pressed := false
	start := -1
	for i, v := range s {
		if v > PedalUp {
			if pressed && start >= 0 {
				out = append(out, [2]int{start, i})
			}
			pressed, start = true, -1
			continue
		}
		if pressed && start < 0 {
			start = i
		}
	}
	return out
}

// widenLifts makes each lift of at most short samples last long samples,
// by putting the next press down later, but never taking more than half
// of that press. It returns how many lifts it widened.
func widenLifts(s []byte, short, long int) int {
	n := 0
	for _, l := range lifts(s) {
		a, b := l[0], l[1]
		if b-a > short {
			continue
		}
		next := b // the next press: b up to the next lift or the end
		for next < len(s) && s[next] > PedalUp {
			next++
		}
		ext := min(long-(b-a), (next-b)/2)
		if ext <= 0 {
			continue
		}
		for i := b; i < b+ext; i++ {
			s[i] = 0
		}
		n++
	}
	return n
}

// joinSplitChanges lifts each press shorter than press samples that has a
// lift of at most short samples on each side, joining the three into one
// lift. It returns how many presses it lifted.
func joinSplitChanges(s []byte, short, press int) int {
	n := 0
	ls := lifts(s)
	for k := 0; k+1 < len(ls); k++ {
		a, b := ls[k][1], ls[k+1][0] // the press between two lifts
		if b-a >= press || ls[k][1]-ls[k][0] > short || ls[k+1][1]-ls[k+1][0] > short {
			continue
		}
		for i := a; i < b; i++ {
			s[i] = 0
		}
		n++
		k++ // the joined lift is not the start of another
	}
	return n
}

// fillLifts fills each lift of at most short samples with the depth the
// pedal goes back down to, joining the two presses. It returns how many
// lifts it filled.
func fillLifts(s []byte, short int) int {
	n := 0
	for _, l := range lifts(s) {
		a, b := l[0], l[1]
		if b-a > short {
			continue
		}
		for i := a; i < b; i++ {
			s[i] = s[b]
		}
		n++
	}
	return n
}

// PedalFigures sum up one pedal of a collection (sepianod pedals has them
// all).
type PedalFigures struct {
	Down       float64 `json:"down"`        // share of the time pressed
	PerMinute  float64 `json:"per_minute"`  // presses a minute
	Rest       int     `json:"rest"`        // where it rests when down (DownRest)
	Half       float64 `json:"half"`        // share of the resting time part lifted (HalfShare)
	ShortLifts float64 `json:"short_lifts"` // share of the lifts SegmentLiftMs or shorter
	Depth      [3]int  `json:"depth"`       // the pieces' own depths: 10th, 50th, 90th percentiles
}

func figures(pp *PedalPool) PedalFigures {
	st, _, _ := pp.Stats()
	f := PedalFigures{Down: st.Down, PerMinute: st.PressesPerMinute(), Rest: st.DownRest(), Half: st.HalfShare(), Depth: pp.Spread()}
	if st.Lifts > 0 {
		f.ShortLifts = float64(st.ShortLifts) / float64(st.Lifts)
	}
	return f
}

// PedalSummary is a collection's pedals, as recorded and as the map plays
// them, for the Fits screen.
type PedalSummary struct {
	Pieces       int          `json:"pieces"`
	Damper       PedalFigures `json:"damper"`
	Soft         PedalFigures `json:"soft"`
	DamperMapped PedalFigures `json:"damper_mapped"`
	SoftMapped   PedalFigures `json:"soft_mapped"`
}

// ZenphPedals are the owner's 305 Zenph Steinway files' figures (sepianod
// pedals, 2026-11-29), the reference shown beside each collection's.
var ZenphPedals = PedalSummary{
	Pieces: 305,
	Damper: PedalFigures{Down: 0.67, PerMinute: 28.9, Rest: 248, Half: 0.03, ShortLifts: 0.05, Depth: [3]int{160, 224, 254}},
	Soft:   PedalFigures{Down: 0.05, PerMinute: 0.3, Rest: 255, Half: 0.16, ShortLifts: 0.06, Depth: [3]int{84, 160, 255}},
}

// PedalSurvey gathers pieces' pedals into a PedalSummary.
type PedalSurvey struct {
	pieces                   int
	damper, soft, dMap, sMap PedalPool
}

// Add measures one piece's pedals, as recorded and as mapped (on a copy),
// both before the speed limit: it would hide the 10 ms gaps the map makes
// into lifts (sepianod pedals -mapped shows the pedals as they play).
func (ps *PedalSurvey) Add(p *se.Performance) {
	ps.pieces++
	ps.damper.Add(PieceDamper(p))
	ps.soft.Add(PieceSoft(p))
	q := &se.Performance{}
	if p.Damper != nil {
		q.Damper = &se.Pedal{Samples: append([]byte(nil), p.Damper.Samples...)}
	}
	if p.Soft != nil {
		q.Soft = &se.Pedal{Samples: append([]byte(nil), p.Soft.Samples...)}
	}
	MapPedals(q)
	ps.dMap.Add(PieceDamper(q))
	ps.sMap.Add(PieceSoft(q))
}

// Summary is what the survey found.
func (ps *PedalSurvey) Summary() PedalSummary {
	return PedalSummary{Pieces: ps.pieces, Damper: figures(&ps.damper), Soft: figures(&ps.soft),
		DamperMapped: figures(&ps.dMap), SoftMapped: figures(&ps.sMap)}
}
