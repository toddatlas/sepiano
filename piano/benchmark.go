package piano

import "math"

// The loudness check (docs/LIBRARIES.md, "The loudness check"; the owner,
// 2026-12-23: "any album should be checked against a benchmark upon import
// and conversion, to ensure that nothing is too loud"). An album converted
// from a CD or YouTube is as loud as its recording was mastered, so some
// come out louder than anything this piano's own recordings do. The check
// compares an album, as it plays, with Zenph's recordings for a Steinway
// (one rendering of each of the owner's 250 performances, 415,525 notes),
// in steps of the volume (6% hammer speed):
//
//	steps = the mean of how much louder its middle note (the median) and
//	        its loud notes (the loudest tenth) are than theirs
//
// The owner's own setting for the Köln Concert, by ear, was −5: it measures
// 4.9. The two CDs with an exact answer key (Zenph's own files of the same
// performances) measure within 0.6 and 0.1 of Zenph's.
//
// How loud is too loud depends on the length: single pieces differ far more
// than whole albums, and a loud piece is not a fault. The limits are what 19
// in 20 of Zenph's own stay under: single pieces and stretches of one
// pianist under 40 minutes 4.8, longer stretches 2.8.
//
// How far down depends on it too. Over a long album loud and quiet music
// even out, so what is left over is the recording's level: it is brought to
// Zenph's middle, as the owner did with Köln. A single loud piece is mostly
// loud music (Horowitz's Stars and Stripes, 5.9): it is brought only to the
// loud end of Zenph's, where 9 in 10 of theirs are softer.

// Zenph's figures the check compares with, in SE velocity (smaller is
// louder).
const (
	BenchMedian   = 94 // half of the notes are louder
	BenchLoudest  = 60 // a tenth of the notes are this loud or louder
	benchLongMin  = 40 // minutes: from here an album is held to benchLong
	minBenchNotes = 100
)

// benchLimits are Zenph's range for a length: louder than 19 in 20 of
// theirs, louder than 9 in 10, and quieter than 19 in 20; and where one too
// loud is brought to.
type benchLimits struct{ tooLoud, loud, quiet, to float64 }

var (
	benchShort = benchLimits{4.8, 3.2, -8.2, 3.2}
	benchLong  = benchLimits{2.8, 2.5, -4.6, 0}
)

// Verdicts of a LoudnessCheck.
const (
	LoudnessOK      = "ok"       // within Zenph's range
	LoudnessLoud    = "loud"     // at its loud end: left as it is, worth a listen
	LoudnessTooLoud = "too_loud" // louder than 19 in 20 of Zenph's: turned down
	LoudnessQuiet   = "quiet"    // quieter than 19 in 20: left, a quiet recording stays quiet
	LoudnessUnknown = "unknown"  // too few notes to say
)

// LoudnessCheck is how an album's loudness compares with Zenph's
// recordings.
type LoudnessCheck struct {
	Steps   float64 `json:"steps"`   // louder than Zenph's (+) or quieter (−), in volume steps
	Limit   float64 `json:"limit"`   // too loud above this, for its length
	Minutes float64 `json:"minutes"` // music measured
	Notes   int     `json:"notes"`
	Verdict string  `json:"verdict"`
	// Suggest is the album loudness (Shape.Loudness) that brings it to
	// Zenph's middle, or a shorter one to their loud end: 0 unless it is
	// loud or too loud.
	Suggest int `json:"suggest"`
}

// CheckLoudness compares notes, as they play before the album's shaping
// and the level, with Zenph's recordings.
func CheckLoudness(h *Histogram, minutes float64) LoudnessCheck {
	lim := benchShort
	if minutes >= benchLongMin {
		lim = benchLong
	}
	c := LoudnessCheck{Limit: lim.tooLoud, Minutes: math.Round(minutes*10) / 10, Notes: h.Notes, Verdict: LoudnessUnknown}
	if h.Notes < minBenchNotes {
		return c
	}
	step := math.Log(ShapeStep)
	louder := func(bench float64, v uint16) float64 { return math.Log(bench/float64(v)) / step }
	c.Steps = math.Round(10*(louder(BenchMedian, h.At(0.5))+louder(BenchLoudest, h.At(0.1)))/2) / 10
	switch {
	case c.Steps > lim.tooLoud:
		c.Verdict = LoudnessTooLoud
	case c.Steps >= lim.loud:
		c.Verdict = LoudnessLoud
	case c.Steps < lim.quiet:
		c.Verdict = LoudnessQuiet
	default:
		c.Verdict = LoudnessOK
	}
	if c.Verdict == LoudnessTooLoud || c.Verdict == LoudnessLoud {
		c.Suggest = max(-max(int(math.Round(c.Steps-lim.to)), 1), MinShapeLoudness)
	}
	return c
}
