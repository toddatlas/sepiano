package piano

import (
	"slices"

	"sepiano/se"
)

// How pieces use the pedals (docs/LIBRARIES.md, "Pedal depth"). The owner
// heard the damper pedal of converted MIDI (ATEPP, Arrau's Chopin) go only
// part way at 100%: the dampers half lifted and cut notes short that the
// pianist held (2026-11-29). The Zenph files, made for SE pianos, are the
// reference for how deep a pedal goes; MeasurePedal describes a piece's
// pedal so that sources can be compared with them, piece by piece.

// PedalUp is the deepest a pedal sample can be and still count as up: MIDI
// transcriptions leave small values while the foot is off, and the
// recorder here reads the soft pedal at rest as 13.
const PedalUp = 16

// A pedal is resting (held still) when it stays within holdBand of where
// the stretch began for holdMs or more.
const (
	holdMs   = 200
	holdBand = 4
)

// pedalHist counts samples (or presses) by depth.
type pedalHist [256]int

func (h *pedalHist) total() int {
	n := 0
	for _, c := range h {
		n += c
	}
	return n
}

// pct gives the depths at the fractions ps of the count (0.5: the median).
func (h *pedalHist) pct(ps ...float64) []int {
	out := make([]int, len(ps))
	n := h.total()
	if n == 0 {
		return out
	}
	for i, p := range ps {
		want := min(n-1, int(p*float64(n)))
		seen := 0
		for v, c := range h {
			if seen+c > want {
				out[i] = v
				break
			}
			seen += c
		}
	}
	return out
}

func (h *pedalHist) add(o *pedalHist) {
	for i, c := range o {
		h[i] += c
	}
}

// PedalStats describes one pedal of one piece, or of many (PedalPool).
type PedalStats struct {
	Samples  int     `json:"samples"`
	PeriodMs int     `json:"period_ms"`
	Down     float64 `json:"down"`    // share of the time pressed (above PedalUp)
	Presses  int     `json:"presses"` // times pressed from up
	OnOff    bool    `json:"on_off"`  // only ever 0 or 255
	Max      int     `json:"max"`
	// Pressed is the depth while pressed, by time: the 10th, 25th, 50th,
	// 75th and 90th percentiles.
	Pressed [5]int `json:"pressed"`
	// Peak is the deepest point of each press, over the presses: the 25th,
	// 50th and 75th percentiles.
	Peak [3]int `json:"peak"`
	// Hold is the depth the pedal rests at while held still (holdMs or
	// more within holdBand), by time: the 25th, 50th and 75th percentiles;
	// HoldShare the share of the pressed time spent resting.
	Hold      [3]int  `json:"hold"`
	HoldShare float64 `json:"hold_share"`
	// Length is how long each press lasts, in ms: the 25th, 50th and 75th
	// percentiles (in steps of the sample period; 2.5 s or longer counts as
	// 2.5 s).
	Length [3]int `json:"length_ms"`
	// Lifts is how many times the pedal came up between two presses;
	// ShortLifts how many of those lasted SegmentLiftMs or less.
	Lifts      int `json:"lifts"`
	ShortLifts int `json:"short_lifts"`

	pressed, peaks, holds pedalHist
	lengths               pedalHist // press lengths in samples (at most 255)
}

// PressesPerMinute is how often the pedal is pressed.
func (s PedalStats) PressesPerMinute() float64 {
	if s.Samples == 0 || s.PeriodMs == 0 {
		return 0
	}
	return float64(s.Presses) / (float64(s.Samples*s.PeriodMs) / 60000)
}

// MeasurePedal describes a pedal sampled every periodMs.
func MeasurePedal(p *se.Pedal, periodMs int) PedalStats {
	st := PedalStats{PeriodMs: periodMs}
	if p == nil || len(p.Samples) == 0 {
		return st
	}
	s := p.Samples
	st.Samples = len(s)
	st.OnOff = p.OnOff()
	hold := max(1, holdMs/periodMs)
	inPress, peak, pressStart := false, byte(0), 0
	lastEnd := -1         // where the last press ended (its first sample up)
	run, runStart := 0, 0 // the current still stretch: its length and start
	flushRun := func(end int) {
		if run >= hold {
			for _, v := range s[runStart:end] {
				st.holds[v]++
			}
		}
		run = 0
	}
	for i, v := range s {
		st.Max = max(st.Max, int(v))
		if v > PedalUp {
			st.pressed[v]++
			if !inPress {
				inPress, peak = true, 0
				if lastEnd >= 0 {
					st.Lifts++
					if (i-lastEnd)*periodMs <= SegmentLiftMs {
						st.ShortLifts++
					}
				}
				pressStart = i
				st.Presses++
			}
			peak = max(peak, v)
			if run > 0 && absInt(int(v)-int(s[runStart])) <= holdBand {
				run++
			} else {
				flushRun(i)
				run, runStart = 1, i
			}
			continue
		}
		flushRun(i)
		if inPress {
			st.peaks[peak]++
			st.lengths[min(255, i-pressStart, 2500/periodMs)]++
			lastEnd = i
			inPress = false
		}
	}
	flushRun(len(s))
	if inPress {
		st.peaks[peak]++
		st.lengths[min(255, len(s)-pressStart, 2500/periodMs)]++
	}
	st.finish()
	return st
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// finish works out the shares and percentiles from the counts.
func (st *PedalStats) finish() {
	pressed := st.pressed.total()
	if st.Samples > 0 {
		st.Down = float64(pressed) / float64(st.Samples)
	}
	if pressed > 0 {
		st.HoldShare = float64(st.holds.total()) / float64(pressed)
	}
	copy(st.Pressed[:], st.pressed.pct(0.1, 0.25, 0.5, 0.75, 0.9))
	copy(st.Peak[:], st.peaks.pct(0.25, 0.5, 0.75))
	copy(st.Hold[:], st.holds.pct(0.25, 0.5, 0.75))
	for i, n := range st.lengths.pct(0.25, 0.5, 0.75) {
		st.Length[i] = n * st.PeriodMs
	}
}

// PedalPool gathers many pieces' pedals into one description (a
// collection's, say): every sample and press counts once. It also keeps
// each piece's own typical depth, to show how much pieces differ.
type PedalPool struct {
	st     PedalStats
	pieces int
	onOff  int
	depths []int // each piece's Depth
}

// Add adds one piece's pedal.
func (pp *PedalPool) Add(s PedalStats) {
	if s.Samples == 0 {
		return
	}
	pp.pieces++
	if s.OnOff {
		pp.onOff++
	}
	pp.st.PeriodMs = s.PeriodMs
	pp.st.Samples += s.Samples
	pp.st.Presses += s.Presses
	pp.st.Lifts += s.Lifts
	pp.st.ShortLifts += s.ShortLifts
	pp.st.Max = max(pp.st.Max, s.Max)
	pp.st.pressed.add(&s.pressed)
	pp.st.peaks.add(&s.peaks)
	pp.st.holds.add(&s.holds)
	pp.st.lengths.add(&s.lengths)
	if d := s.Depth(); d > 0 {
		pp.depths = append(pp.depths, d)
	}
}

// Stats is the pool's description; Pieces how many pieces, OnOff how many
// of them have an on/off pedal.
func (pp *PedalPool) Stats() (st PedalStats, pieces, onOff int) {
	st = pp.st
	st.finish()
	return st, pp.pieces, pp.onOff
}

// Spread is how the pieces' own depths (Depth) vary: the 10th, 50th and
// 90th percentiles over the pieces.
func (pp *PedalPool) Spread() [3]int {
	var out [3]int
	if len(pp.depths) == 0 {
		return out
	}
	d := slices.Clone(pp.depths)
	slices.Sort(d)
	for i, p := range []float64{0.1, 0.5, 0.9} {
		out[i] = d[min(len(d)-1, int(p*float64(len(d))))]
	}
	return out
}

// Histogram is the share of the pressed time (resting time with rest)
// spent at each depth, in bins of 16 (0–15, 16–31, …, 240–255).
func (s PedalStats) Histogram(rest bool) [16]float64 {
	h := &s.pressed
	if rest {
		h = &s.holds
	}
	var out [16]float64
	n := h.total()
	if n == 0 {
		return out
	}
	for v, c := range h {
		out[v/16] += float64(c) / float64(n)
	}
	return out
}

// PedalFull is where the Zenph files' damper rests when it is down: they
// rest either lightly (16 to 95: the foot on the pedal, the dampers still
// on the strings) or at PedalFull and deeper, and almost never between
// (96 to 159: the dampers part lifted, damping the notes they should let
// ring). docs/LIBRARIES.md, "Pedal depth".
const PedalFull = 160

// FullRest is the median depth the pedal rests at when it rests at
// PedalFull or deeper (0 if it never does).
func (s PedalStats) FullRest() int {
	var h pedalHist
	copy(h[PedalFull:], s.holds[PedalFull:])
	return h.pct(0.5)[0]
}

// HalfShare is the share of the resting time spent between the light and
// the full rest (96 to PedalFull−1), where the dampers part lift.
func (s PedalStats) HalfShare() float64 {
	n := s.holds.total()
	if n == 0 {
		return 0
	}
	half := 0
	for v := 96; v < PedalFull; v++ {
		half += s.holds[v]
	}
	return float64(half) / float64(n)
}

// Depth is how far the pedal typically goes down in this piece: the median
// of each press's deepest point. 0 when it is never pressed.
func (s PedalStats) Depth() int {
	if s.peaks.total() == 0 {
		return 0
	}
	return s.Peak[1]
}

// PieceDamper and PieceSoft describe a piece's two pedals.
func PieceDamper(p *se.Performance) PedalStats {
	return MeasurePedal(p.Damper, se.DamperPeriod*1000/se.TicksPerSecond)
}
func PieceSoft(p *se.Performance) PedalStats {
	return MeasurePedal(p.Soft, se.SoftPeriod*1000/se.TicksPerSecond)
}
