package listen

import (
	"math"
	"sort"
)

// A pair looked at in depth (docs/LISTEN.md, "In depth"): what was worked
// out by hand from the first listening test (2026-12-08), now for every
// pair of every recording. The first track is the original (Zenph's file),
// the second its transcription; "missing" and "extra" are the second's.

// PairDepth is a pair's figures beyond loudness note by note.
type PairDepth struct {
	// The first's notes the second lacks; the share of them that repeat a
	// key within 0.2 s (a key struck again while it still sounds, which
	// transcribers hear as one); how much softer they were asked than the
	// first's notes overall (hammer speed, %); the second's notes the
	// first lacks.
	Missing        int     `json:"missing"`
	MissingRepeats float64 `json:"missing_repeats"`
	MissingSofter  float64 `json:"missing_softer_pct"`
	Extra          int     `json:"extra"`
	// Timing: half the matched notes start within OnsetMs of each other,
	// nine in ten within Onset90Ms; chords (three notes or more struck
	// within 30 ms) spread over ChordMs from first to last, in each.
	OnsetMs   float64 `json:"onset_ms"`
	Onset90Ms float64 `json:"onset90_ms"`
	ChordMsA  float64 `json:"chord_ms_a"`
	ChordMsB  float64 `json:"chord_ms_b"`
	// Loudness by register: heard (the second against the first, beyond
	// their overall difference) and asked for (hammer speed).
	Registers []RegisterDepth `json:"registers"`
	// Balance within chords: how far a chord's notes are from their
	// chord's level (dB, the spread), and its top note over the rest.
	BalanceA float64 `json:"balance_a_db"`
	BalanceB float64 `json:"balance_b_db"`
	TopA     float64 `json:"top_a_db"`
	TopB     float64 `json:"top_b_db"`
	// Tone: the second against the first, upper partials against the
	// lower (dB; more is brighter), over the notes heard in both from C3 to
	// C6; again for the notes where the second's soft pedal was down.
	ToneDB     float64 `json:"tone_db"`
	ToneSoftDB float64 `json:"tone_soft_db"`
	ToneSoftN  int     `json:"tone_soft_n"`
	SoftA      float64 `json:"soft_a"` // share of the time each soft pedal was down, as played
	SoftB      float64 `json:"soft_b"`
	// The sound over time: how alike (correlation of the level, a value
	// every 20 ms), the quiet moments and the loud (each 2 s's lowest
	// fifth and loudest tenth, the second against the first, dB), and how
	// far the sound falls in the 0.3 s after the first's damper lifts
	// (where no note starts), in each.
	Sound   float64 `json:"sound"`
	QuietDB float64 `json:"quiet_db"`
	LoudDB  float64 `json:"loud_db"`
	FallA   float64 `json:"fall_a_db"`
	FallB   float64 `json:"fall_b_db"`
	Falls   int     `json:"falls"`
}

// RegisterDepth is a register's loudness, the second against the first.
type RegisterDepth struct {
	Name     string  `json:"name"`
	N        int     `json:"n"`
	LevelDB  float64 `json:"level_db"`  // heard, beyond the pair's overall difference
	SpeedPct float64 `json:"speed_pct"` // asked for: hammer speed, % (more: the second harder)
}

var depthRegisters = []struct {
	name   string
	lo, hi int
}{{"Below C4", 21, 59}, {"C4 to B4", 60, 71}, {"C5 to B5", 72, 83}, {"C6 up", 84, 108}}

// pairDepth works out a pair's figures.
func pairDepth(res *Result, ex *Expected, sp *Spectrum, maps []trackMap, p PairResult) *PairDepth {
	a, b := res.TrackNotes(p.A), res.TrackNotes(p.B)
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	shift, pairs := matchNotes(a, b)
	d := &PairDepth{Registers: []RegisterDepth{}}
	inA, inB := make([]bool, len(a)), make([]bool, len(b))
	partner := make([]int, len(a))
	for i := range partner {
		partner[i] = -1
	}
	for _, m := range pairs {
		inA[m[0]], inB[m[1]] = true, true
		partner[m[0]] = m[1]
	}

	// Missing and extra.
	lastOn := map[int]float64{}
	repeat := make([]bool, len(a))
	order := make([]int, len(a))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(x, y int) bool { return a[order[x]].On < a[order[y]].On })
	for _, i := range order {
		if t, ok := lastOn[a[i].K]; ok && a[i].On-t < 0.2 {
			repeat[i] = true
		}
		lastOn[a[i].K] = a[i].On
	}
	var missV, allV []float64
	reps := 0
	for i, n := range a {
		allV = append(allV, float64(n.V))
		if !inA[i] {
			d.Missing++
			missV = append(missV, float64(n.V))
			if repeat[i] {
				reps++
			}
		}
	}
	for j := range b {
		if !inB[j] {
			d.Extra++
		}
	}
	if d.Missing > 0 {
		d.MissingRepeats = float64(reps) / float64(d.Missing)
		if mv, av := median(missV), median(allV); mv > 0 {
			d.MissingSofter = (mv/av - 1) * 100 // velocity: bigger is softer
		}
	}

	// Timing.
	var on []float64
	for _, m := range pairs {
		on = append(on, b[m[1]].On-a[m[0]].On-shift)
	}
	if c := median(on); len(on) > 0 {
		dev := make([]float64, len(on))
		for i, x := range on {
			dev[i] = math.Abs(x-c) * 1000
		}
		sort.Float64s(dev)
		d.OnsetMs, d.Onset90Ms = dev[len(dev)/2], dev[len(dev)*9/10]
	}

	// Chords of the first, with their partners.
	var spreadA, spreadB, devA, devB, topA, topB []float64
	for g := 0; g < len(order); {
		h := g + 1
		for h < len(order) && a[order[h]].On-a[order[g]].On <= 0.03 {
			h++
		}
		var both []int
		for _, i := range order[g:h] {
			if partner[i] >= 0 {
				both = append(both, i)
			}
		}
		g = h
		if len(both) < 3 {
			continue
		}
		minA, maxA, minB, maxB := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		var heard []int
		for _, i := range both {
			ta, tb := a[i].On, b[partner[i]].On
			minA, maxA, minB, maxB = math.Min(minA, ta), math.Max(maxA, ta), math.Min(minB, tb), math.Max(maxB, tb)
			if a[i].H && b[partner[i]].H {
				heard = append(heard, i)
			}
		}
		spreadA, spreadB = append(spreadA, (maxA-minA)*1000), append(spreadB, (maxB-minB)*1000)
		if len(heard) < 3 {
			continue
		}
		var ma, mb float64
		top := heard[0]
		for _, i := range heard {
			ma += a[i].L
			mb += b[partner[i]].L
			if a[i].K > a[top].K {
				top = i
			}
		}
		ma /= float64(len(heard))
		mb /= float64(len(heard))
		var ra, rb float64
		for _, i := range heard {
			devA = append(devA, a[i].L-ma)
			devB = append(devB, b[partner[i]].L-mb)
			if i != top {
				ra += a[i].L
				rb += b[partner[i]].L
			}
		}
		k := float64(len(heard) - 1)
		topA = append(topA, a[top].L-ra/k)
		topB = append(topB, b[partner[top]].L-rb/k)
	}
	d.ChordMsA, d.ChordMsB = median(spreadA), median(spreadB)
	d.BalanceA, d.BalanceB = sd(devA), sd(devB)
	d.TopA, d.TopB = mean(topA), mean(topB)

	// Loudness by register, and tone.
	var overall []float64
	for _, m := range pairs {
		if a[m[0]].H && b[m[1]].H {
			overall = append(overall, b[m[1]].L-a[m[0]].L)
		}
	}
	base := median(overall)
	for _, rg := range depthRegisters {
		var lv, sv []float64
		for _, m := range pairs {
			x, y := a[m[0]], b[m[1]]
			if x.K < rg.lo || x.K > rg.hi {
				continue
			}
			sv = append(sv, float64(x.V)/float64(max(y.V, 1)))
			if x.H && y.H {
				lv = append(lv, y.L-x.L-base)
			}
		}
		if len(sv) < 10 {
			continue
		}
		d.Registers = append(d.Registers, RegisterDepth{Name: rg.name, N: len(sv), LevelDB: median(lv), SpeedPct: (median(sv) - 1) * 100})
	}
	startA, startB := ex.Tracks[p.A].Start, ex.Tracks[p.B].Start
	var tone, toneSoft []float64
	for _, m := range pairs {
		x, y := a[m[0]], b[m[1]]
		if !x.H || !y.H || x.B == notMeasured || y.B == notMeasured || x.K < 48 || x.K > 84 {
			continue
		}
		t := y.B - x.B
		tone = append(tone, t)
		if ex.softAt(startB+y.On) >= 128 {
			toneSoft = append(toneSoft, t)
		}
	}
	d.ToneDB = median(tone)
	if len(toneSoft) >= 20 {
		d.ToneSoftDB, d.ToneSoftN = median(toneSoft), len(toneSoft)
	}
	d.SoftA = ex.softShare(startA, ex.Tracks[p.A].End)
	d.SoftB = ex.softShare(startB, ex.Tracks[p.B].End)

	// The sound over time.
	ma, mb := maps[p.A], maps[p.B]
	level := func(m trackMap, t float64) (float64, bool) {
		f := int(math.Round(frameOf(m.audio(t))))
		if f < 1 || f+1 >= sp.Frames() {
			return 0, false
		}
		e := 0.0
		for j := f - 1; j <= f+1; j++ {
			e += math.Pow(10, float64(sp.Total[j])/10)
		}
		return db(e / 3), true
	}
	length := math.Min(ex.Tracks[p.A].End-startA, ex.Tracks[p.B].End-startB-shift)
	var ea, eb []float64
	for t := 0.0; t < length; t += 0.02 {
		x, ok1 := level(ma, startA+t)
		y, ok2 := level(mb, startB+t+shift)
		if ok1 && ok2 {
			ea, eb = append(ea, x), append(eb, y)
		}
	}
	d.Sound = corr(ea, eb)
	var quiet, loudd []float64
	for s := 0; s+100 <= len(ea); s += 100 {
		qa, qb := quantile(ea[s:s+100], 0.2), quantile(eb[s:s+100], 0.2)
		la, lb := quantile(ea[s:s+100], 0.9), quantile(eb[s:s+100], 0.9)
		quiet, loudd = append(quiet, qb-qa), append(loudd, lb-la)
	}
	d.QuietDB, d.LoudDB = median(quiet), median(loudd)
	var fa, fb []float64
	for i := int(startA*100) + 1; i < min(len(ex.Damper), int(ex.Tracks[p.A].End*100)); i++ {
		if !(ex.Damper[i-1] >= 128 && ex.Damper[i] < 128) {
			continue
		}
		lift := float64(i) / 100
		clean := true
		for _, n := range a {
			if t := startA + n.On; t > lift-0.05 && t < lift+0.35 {
				clean = false
				break
			}
		}
		if !clean {
			continue
		}
		rel := lift - startA
		a0, ok1 := level(ma, lift-0.06)
		a1, ok2 := level(ma, lift+0.3)
		b0, ok3 := level(mb, startB+rel+shift-0.06)
		b1, ok4 := level(mb, startB+rel+shift+0.3)
		if ok1 && ok2 && ok3 && ok4 {
			fa, fb = append(fa, a0-a1), append(fb, b0-b1)
		}
	}
	d.FallA, d.FallB, d.Falls = median(fa), median(fb), len(fa)
	return d
}

// softAt is the soft pedal's depth at t seconds (0 to 255).
func (ex *Expected) softAt(t float64) int {
	i := int(t * 50)
	if i < 0 || i >= len(ex.Soft) {
		return 0
	}
	return int(ex.Soft[i])
}

// softShare is the share of the time from t0 to t1 the soft pedal is down
// (half way or more).
func (ex *Expected) softShare(t0, t1 float64) float64 {
	down, all := 0, 0
	for i := int(t0 * 50); i < int(t1*50); i++ {
		all++
		if i >= 0 && i < len(ex.Soft) && ex.Soft[i] >= 128 {
			down++
		}
	}
	if all == 0 {
		return 0
	}
	return float64(down) / float64(all)
}

// noteTone is how bright a note sounds as it starts: the energy at its
// partials 4 to 10 against 1 to 3, in dB, over 93 ms from 20 ms after the
// strike (at, recording seconds); notMeasured where too few upper partials
// fit below half the sample rate.
func noteTone(samples []float32, at float64, key int) float64 {
	const n = 2048
	i0 := int((at + 0.02) * SampleRate)
	if i0 < 0 || i0+n > len(samples) {
		return notMeasured
	}
	f0 := 440 * math.Pow(2, float64(key-69)/12)
	energy := func(f float64) float64 {
		c := 2 * math.Cos(2*math.Pi*f/SampleRate)
		var s1, s2 float64
		for k := 0; k < n; k++ {
			w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(k)/(n-1))
			s := float64(samples[i0+k])*w + c*s1 - s2
			s2, s1 = s1, s
		}
		return s1*s1 + s2*s2 - c*s1*s2
	}
	var low, high float64
	highs := 0
	for h := 1; h <= 10; h++ {
		f := float64(h) * f0 * math.Sqrt(1+0.0004*float64(h*h))
		if f > SampleRate/2-300 {
			break
		}
		if h <= 3 {
			low += energy(f)
		} else {
			high += energy(f)
			highs++
		}
	}
	if highs < 2 || low <= 0 {
		return notMeasured
	}
	return db(high) - db(low)
}

func sd(v []float64) float64 {
	if len(v) < 2 {
		return 0
	}
	m := mean(v)
	s := 0.0
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(v)-1))
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func quantile(v []float64, q float64) float64 {
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c[int(q*float64(len(c)-1))]
}
