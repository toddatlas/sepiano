package listen

import (
	"math"
	"sort"

	"sepiano/se"
)

// The calibration test (docs/LISTEN.md, "The calibration test"): a piece
// the app makes, played and recorded the same way every month or so. Every
// key alone, at five loudnesses, held and let go with the pedal up; then
// chords held by the damper pedal and let go by its lift. Single notes, so
// the room and the partials notes share cannot blur a key's figures the
// way they do in music; the same test each time, so a key's figures can be
// followed from one month to the next.

// CalibrationCollection is the library collection the test is kept in
// (hidden: the Listen tab plays it).
const CalibrationCollection = "Calibration tests"

// CalibrationVersion changes when the test does; results compare only with
// the same version.
const CalibrationVersion = 1

// CalibrationLevels are the loudnesses the test asks for (SE velocity,
// smaller is louder), loudest first: about this piano's own Zenph files'
// loudest 0.1%, a forte, their middle, a piano and a pianissimo near their
// softest 1% (piano.Native: 35, 43, 91, 288).
var CalibrationLevels = []int{35, 60, 100, 170, 280}

// CalibrationLevelNames name them for people.
var CalibrationLevelNames = []string{"ff", "f", "mf", "p", "pp"}

// The timing of the single notes: held calHold, the next one calStep to
// calStep+calJitter later (uneven, so the recording lines up one way only).
const (
	calLead   = 2.0
	calHold   = 0.40
	calStep   = 0.70
	calJitter = 0.12
	calSweep  = 2.0 // between the sweeps
)

// CalibrationChord is a chord of the pedal part.
type CalibrationChord struct {
	Register string `json:"register"`
	Keys     []int  `json:"keys"`
}

// calibrationChords, played twice: each register's dampers measured as the
// pedal lifts (keys with dampers only: below F6).
var calibrationChords = []CalibrationChord{
	{"Bass", []int{28, 35, 40}},
	{"Tenor", []int{43, 47, 50}},
	{"Middle", []int{60, 64, 67}},
	{"Upper", []int{72, 76, 79}},
	{"Treble", []int{81, 84, 88}},
}

// The pedal part: the damper down (calRamp samples of 10 ms), the chord
// calChordAt later, its keys let go at calChordUp, the lift centred at
// calLiftAt, the next chord calEvent after.
const (
	calRamp    = 8 // 80 ms a stroke: the speed the app gives on-or-off pedals
	calChordAt = 0.30
	calChordUp = 0.70
	calLiftAt  = 1.80
	calEvent   = 3.20
	calChordV  = 60
)

// calNote is a note of the test and its part in it.
type calNote struct {
	key     int
	on, off float64
	vel     int
	level   int // index in CalibrationLevels; -1: a chord's note
	chord   int // index of its chord event; -1: a single note
}

// calibrationNotes is the test's notes and the times the damper lifts
// (centred), in time order. limit gives a key's loudest velocity (0: no
// limit): a note asked louder plays at it.
func calibrationNotes(limit func(key int) int) ([]calNote, []float64, float64) {
	var notes []calNote
	t := calLead
	r := uint32(12345)
	jitter := func() float64 { // the same uneven steps every time
		r = r*1103515245 + 12345
		return float64(r>>16&0x7fff) / 0x7fff * calJitter
	}
	vel := func(k, v int) int {
		if limit != nil {
			if m := limit(k); m > 0 && v < m {
				return m
			}
		}
		return v
	}
	for li, lv := range CalibrationLevels {
		for k := lowKey; k < lowKey+keys; k++ {
			notes = append(notes, calNote{key: k, on: t, off: t + calHold, vel: vel(k, lv), level: li, chord: -1})
			t += calStep + jitter()
		}
		t += calSweep
	}
	var lifts []float64
	ci := 0
	for round := 0; round < 2; round++ {
		for _, c := range calibrationChords {
			for _, k := range c.Keys {
				notes = append(notes, calNote{key: k, on: t + calChordAt, off: t + calChordUp, vel: vel(k, calChordV), level: -1, chord: ci})
			}
			lifts = append(lifts, t+calLiftAt)
			t += calEvent
			ci++
		}
	}
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].on < notes[j].on })
	return notes, lifts, t + 1
}

// CalibrationTest is the test as a performance for the piano. limit gives
// each key's loudest velocity (piano.StrikeLimits; 0 or nil: none), so no
// note asks more of a key than it can strike.
func CalibrationTest(limit func(key int) int) *se.Performance {
	notes, lifts, end := calibrationNotes(limit)
	tick := func(s float64) uint32 { return uint32(math.Round(s * se.TicksPerSecond)) }
	kb := &se.KB{Format: 0x0F, Model: 0x11, Text: "Calibration test\r\n"}
	for _, n := range notes {
		kb.Events = append(kb.Events,
			se.Event{Tick: tick(n.on), Key: uint8(n.key), On: true, Vel: uint16(n.vel)},
			se.Event{Tick: tick(n.off), Key: uint8(n.key)})
	}
	sort.SliceStable(kb.Events, func(i, j int) bool {
		a, b := kb.Events[i], kb.Events[j]
		if a.Tick != b.Tick {
			return a.Tick < b.Tick
		}
		return !a.On && b.On
	})
	kb.End = tick(end)
	// The damper: down in a ramp before each chord, lifted in a ramp
	// centred on the lift, so it crosses half way at the moment measured.
	d := make([]byte, int(end*100)+1)
	for _, lift := range lifts {
		down := int(math.Round((lift - calLiftAt) * 100))
		up := int(math.Round(lift * 100))
		for i := down; i < up+calRamp/2 && i < len(d); i++ {
			var v float64
			switch {
			case i < down+calRamp:
				v = float64(i-down+1) / calRamp
			case i >= up-calRamp/2:
				v = float64(up+calRamp/2-i) / (calRamp + 1)
			default:
				v = 1
			}
			d[i] = byte(math.Round(255 * math.Min(1, math.Max(0, v))))
		}
	}
	soft := make([]byte, int(end*50)+1)
	return &se.Performance{KB: kb, Damper: &se.Pedal{Samples: d}, Soft: &se.Pedal{Samples: soft}}
}

// Calibration is what a recording of the calibration test says, key by
// key, and since the last test.
type Calibration struct {
	Version int      `json:"version"`
	Levels  []int    `json:"levels"` // the velocities asked for
	Names   []string `json:"names"`
	Keys    []CalKey `json:"keys"` // the 88 keys, A0 first
	// Registers: the median level heard at each loudness, for the bass
	// (A0 to B2), the middle (C3 to B4) and the treble (C5 up).
	Registers []CalRegister `json:"registers"`
	// Pedal: each register's dampers, from the pedal's lift to the chord's
	// ringing dropping 10 dB (both rounds).
	Pedal []CalPedal `json:"pedal"`
	// The test before this one, and the keys that moved since.
	Previous string      `json:"previous,omitempty"` // its recording
	Changes  []CalChange `json:"changes"`
	Flagged  int         `json:"flagged"` // keys with a flag
}

// CalKey is one key's figures.
type CalKey struct {
	Key    int       `json:"key"`
	Heard  []bool    `json:"heard"`   // at each loudness
	Level  []float64 `json:"level"`   // dB heard at each loudness (0 if not heard)
	Even   []float64 `json:"even"`    // against its neighbours at each loudness (dB)
	EvenDB float64   `json:"even_db"` // the median of those
	// Slope: dB for each doubling of the hammer speed asked for (from the
	// loudest heard to the softest): how much the key's loudness answers.
	Slope     float64   `json:"slope"`
	Strike    []float64 `json:"strike"`    // ms against the recording's median, at each loudness (notMeasured: none)
	StrikeMs  float64   `json:"strike_ms"` // the median
	StrikeOff float64   `json:"strike_off"`
	ReleaseMs float64   `json:"release_ms"` // from the release to the sound 12 dB down (notMeasured: none)
	RelOff    float64   `json:"release_off"`
	// Trim is a software voicing trim (piano.Voicing steps: +1 adds 5 to
	// the hammer speed) that would bring the key to its neighbours at
	// mezzo-forte, when it is out of line by 2 dB or more at most
	// loudnesses; 0 otherwise.
	Trim  int      `json:"trim"`
	Flags []string `json:"flags"` // "uneven", "strike", "release", "silent"
}

// CalRegister is one register's loudness curve.
type CalRegister struct {
	Name  string    `json:"name"`
	Level []float64 `json:"level"` // median dB at each loudness
}

// CalPedal is a register's dampers as the pedal lifts.
type CalPedal struct {
	Register string    `json:"register"`
	Ms       []float64 `json:"ms"` // each lift measured
}

// CalChange is a key that moved since the last test.
type CalChange struct {
	Key     int     `json:"key"`
	EvenDB  float64 `json:"even_db"`    // its evenness now minus then
	Strike  float64 `json:"strike_ms"`  // its strike now minus then
	Release float64 `json:"release_ms"` // its release now minus then
}

// Thresholds for the flags and changes.
const (
	calUneven  = 3.0  // dB from the neighbours at most loudnesses
	calStrike  = 15.0 // ms
	calRelease = 40.0 // ms
	calMoved   = 2.0  // dB since the last test
	calMovedMs = 10.0
)

// IsCalibration says whether a result's notes are the calibration test's:
// as many, the single notes (which come first, one at a time) the same
// keys in the same order.
func IsCalibration(res Result) bool {
	notes, _, _ := calibrationNotes(nil)
	if len(res.Notes) != len(notes) {
		return false
	}
	for i, n := range notes {
		if n.level >= 0 && res.Notes[i].K != n.key {
			return false
		}
	}
	return true
}

// Calibrate works out a calibration test's figures from its analysis, and
// what changed since prev (the last test's, or nil; prevID its recording).
func Calibrate(res Result, prev *Calibration, prevID string) *Calibration {
	if !IsCalibration(res) {
		return nil
	}
	notes, lifts, _ := calibrationNotes(nil)
	nl := len(CalibrationLevels)
	c := &Calibration{Version: CalibrationVersion, Levels: CalibrationLevels, Names: CalibrationLevelNames,
		Keys: make([]CalKey, keys), Changes: []CalChange{}}
	for k := range c.Keys {
		c.Keys[k] = CalKey{Key: k + lowKey, Heard: make([]bool, nl), Level: make([]float64, nl), Even: make([]float64, nl),
			Strike: make([]float64, nl), StrikeMs: notMeasured, StrikeOff: 0, ReleaseMs: notMeasured, Flags: []string{}}
		for li := range c.Keys[k].Strike {
			c.Keys[k].Strike[li] = notMeasured
		}
	}
	rels := make([][]float64, keys)
	for i, n := range notes {
		if n.level < 0 {
			continue
		}
		r := res.Notes[i]
		ck := &c.Keys[n.key-lowKey]
		if r.H {
			ck.Heard[n.level] = true
			ck.Level[n.level] = r.L
			if r.S != notMeasured {
				ck.Strike[n.level] = r.S
			}
		}
		if r.Re != notMeasured {
			rels[n.key-lowKey] = append(rels[n.key-lowKey], r.Re)
		}
	}
	// Each key against its neighbours (four either side heard at that
	// loudness), at each loudness.
	for li := range nl {
		for k := range keys {
			if !c.Keys[k].Heard[li] {
				continue
			}
			var nb []float64
			for j := max(0, k-4); j <= min(keys-1, k+4); j++ {
				if j != k && c.Keys[j].Heard[li] {
					nb = append(nb, c.Keys[j].Level[li])
				}
			}
			if len(nb) >= 3 {
				c.Keys[k].Even[li] = c.Keys[k].Level[li] - median(nb)
			}
		}
	}
	for k := range keys {
		ck := &c.Keys[k]
		var ev, st, lx, ly []float64
		for li := range nl {
			if ck.Heard[li] {
				ev = append(ev, ck.Even[li])
				lx = append(lx, math.Log2(640/float64(CalibrationLevels[li])))
				ly = append(ly, ck.Level[li])
			}
			if ck.Strike[li] != notMeasured {
				st = append(st, ck.Strike[li])
			}
		}
		ck.EvenDB = median(ev)
		if len(st) > 0 {
			ck.StrikeMs = median(st)
		}
		if len(lx) >= 3 {
			ck.Slope, _ = fit(lx, ly)
		}
		if len(rels[k]) > 0 {
			ck.ReleaseMs = median(rels[k])
		}
		// Out of line at most loudnesses, the same way.
		same := 0
		for _, e := range ev {
			if math.Abs(e) >= calUneven && (e > 0) == (ck.EvenDB > 0) {
				same++
			}
		}
		if len(ev) >= 3 && same*2 > len(ev) {
			ck.Flags = append(ck.Flags, "uneven")
		}
		if same*2 > len(ev) && math.Abs(ck.EvenDB) >= 2 && ck.Slope > 1 {
			ck.Trim = voicingTrim(ck.EvenDB, ck.Slope)
		}
		// Silent: not heard at a loudness both its neighbours were.
		for li := range nl {
			if ck.Heard[li] {
				continue
			}
			lo, hi := k > 0 && c.Keys[k-1].Heard[li], k < keys-1 && c.Keys[k+1].Heard[li]
			if (lo || k == 0) && (hi || k == keys-1) {
				ck.Flags = append(ck.Flags, "silent")
				break
			}
		}
	}
	// Strike and release against the neighbours.
	off := func(get func(CalKey) float64, k int) (float64, bool) {
		v := get(c.Keys[k])
		if v == notMeasured {
			return 0, false
		}
		var nb []float64
		for j := max(0, k-4); j <= min(keys-1, k+4); j++ {
			if x := get(c.Keys[j]); j != k && x != notMeasured {
				nb = append(nb, x)
			}
		}
		if len(nb) < 3 {
			return 0, false
		}
		return v - median(nb), true
	}
	for k := range keys {
		ck := &c.Keys[k]
		if o, ok := off(func(x CalKey) float64 { return x.StrikeMs }, k); ok {
			ck.StrikeOff = o
			if math.Abs(o) >= calStrike {
				ck.Flags = append(ck.Flags, "strike")
			}
		}
		if o, ok := off(func(x CalKey) float64 { return x.ReleaseMs }, k); ok {
			ck.RelOff = o
			if math.Abs(o) >= calRelease {
				ck.Flags = append(ck.Flags, "release")
			}
		}
		if len(ck.Flags) > 0 {
			c.Flagged++
		}
	}
	// The registers' curves.
	for _, rg := range []struct {
		name   string
		lo, hi int
	}{{"Bass", 21, 47}, {"Middle", 48, 71}, {"Treble", 72, 108}} {
		r := CalRegister{Name: rg.name, Level: make([]float64, nl)}
		for li := range nl {
			var v []float64
			for k := rg.lo; k <= rg.hi; k++ {
				if ck := c.Keys[k-lowKey]; ck.Heard[li] {
					v = append(v, ck.Level[li])
				}
			}
			r.Level[li] = median(v)
		}
		c.Registers = append(c.Registers, r)
	}
	// The pedal: each lift's landing, by its chord's register.
	byReg := map[string][]float64{}
	for _, tr := range res.Tracks {
		for _, l := range tr.Lifts {
			for i, at := range lifts {
				if math.Abs(at-l.At) < 0.3 {
					reg := calibrationChords[i%len(calibrationChords)].Register
					byReg[reg] = append(byReg[reg], l.Ms)
				}
			}
		}
	}
	for _, ch := range calibrationChords {
		c.Pedal = append(c.Pedal, CalPedal{Register: ch.Register, Ms: append([]float64{}, byReg[ch.Register]...)})
	}
	// Since the last test.
	if prev != nil && prev.Version == c.Version && len(prev.Keys) == keys {
		c.Previous = prevID
		for k := range keys {
			a, b := c.Keys[k], prev.Keys[k]
			ch := CalChange{Key: a.Key}
			moved := false
			if a.EvenDB != 0 && b.EvenDB != 0 {
				ch.EvenDB = a.EvenDB - b.EvenDB
				moved = moved || math.Abs(ch.EvenDB) >= calMoved
			}
			if a.StrikeMs != notMeasured && b.StrikeMs != notMeasured {
				ch.Strike = a.StrikeMs - b.StrikeMs
				moved = moved || math.Abs(ch.Strike) >= calMovedMs
			}
			if a.ReleaseMs != notMeasured && b.ReleaseMs != notMeasured {
				ch.Release = a.ReleaseMs - b.ReleaseMs
				moved = moved || math.Abs(ch.Release) >= 3*calMovedMs
			}
			if moved {
				c.Changes = append(c.Changes, ch)
			}
		}
	}
	return c
}

// voicingTrim is the software voicing trim (steps of 5 in hammer speed,
// 128000/velocity) that would move a key by -evenDB at mezzo-forte, given
// how many dB its loudness changes for each doubling of the hammer speed;
// within the voicing's bounds.
func voicingTrim(evenDB, slope float64) int {
	mf := float64(CalibrationLevels[2])
	speed := 128000 / mf
	want := speed * math.Pow(2, -evenDB/slope)
	t := math.Round((want - speed) / 5)
	return int(math.Max(-60, math.Min(60, t)))
}
