package listen

import (
	"math"
	"slices"
	"sort"
	"time"

	"sepiano/edit"
	"sepiano/se"
)

// ResultVersion changes when the analysis does, so older results are
// analysed again.
const ResultVersion = 3

// Note is one note the file asked for, on the performance's clock.
type Note struct {
	Track   int
	Key     int // MIDI
	On, Off float64
	Vel     int // SE velocity: smaller is louder
}

// Track is one piece of what played (a single piece is one track).
type Track struct {
	Title   string  `json:"title"`
	PieceID string  `json:"piece_id"`
	Start   float64 `json:"start_s"` // on the performance's clock
	End     float64 `json:"end_s"`
}

// Expected is what the piano was told to play.
type Expected struct {
	Notes  []Note
	Damper []byte // a sample every 10 ms
	Soft   []byte // a sample every 20 ms
	Tracks []Track
}

// FromPerformance turns a performance (one piece, or an album or play list
// joined as it plays) into what is expected of a recording of it. tracks
// give the pieces' places in it; none: one track, the whole.
func FromPerformance(perf *se.Performance, tracks []Track) Expected {
	d := edit.FromPerformance(perf)
	end := float64(d.End) / se.TicksPerSecond
	if len(tracks) == 0 {
		tracks = []Track{{Title: "", Start: 0, End: end}}
	}
	ex := Expected{Damper: d.Damper, Soft: d.Soft, Tracks: tracks}
	for _, n := range d.Notes {
		if n.Vel == 0 || n.Vel >= 640 || n.Key < lowKey || n.Key >= lowKey+keys {
			continue
		}
		on := float64(n.On) / se.TicksPerSecond
		t := 0
		for i, tr := range tracks {
			if on >= tr.Start {
				t = i
			}
		}
		ex.Notes = append(ex.Notes, Note{Track: t, Key: int(n.Key), On: on, Off: float64(n.Off) / se.TicksPerSecond, Vel: int(n.Vel)})
	}
	sort.Slice(ex.Notes, func(i, j int) bool { return ex.Notes[i].On < ex.Notes[j].On })
	return ex
}

// damperAt is the damper's depth at t seconds (0 to 255).
func (ex *Expected) damperAt(t float64) int {
	i := int(t * 100)
	if i < 0 || i >= len(ex.Damper) {
		return 0
	}
	return int(ex.Damper[i])
}

// loud is a note's loudness on a scale that grows with it.
func loud(vel int) float64 { return math.Log(640 / float64(max(vel, 1))) }

// TrackResult is one piece's result.
type TrackResult struct {
	Track
	Found      bool    `json:"found"`
	AudioStart float64 `json:"audio_start_s"` // where it starts in the recording
	Offset     float64 `json:"offset_s"`      // recording time minus performance time, at the start
	DriftPPM   float64 `json:"drift_ppm"`     // how much faster the recording runs (parts per million)
	Strength   float64 `json:"strength"`      // how clearly it was found (above about 6: clearly)
	Notes      int     `json:"notes"`
	Heard      int     `json:"heard"`
	// Loudness: how the notes' measured levels follow the file's loudness
	// (correlation, over the notes heard).
	Loudness  float64 `json:"loudness"`
	StrikeMs  float64 `json:"strike_ms"`  // median strike delay (against the recording's own median)
	ReleaseMs float64 `json:"release_ms"` // median: from the file's release to the sound stopping
	Releases  int     `json:"releases"`
	LandingMs float64 `json:"landing_ms"` // median: from the damper pedal's lift in the file to the ringing stopping
	Landings  int     `json:"landings"`
	Lifts     []Lift  `json:"lifts,omitempty"` // each lift measured
}

// Lift is one damper pedal lift measured: when (performance time, s) and
// how long until the ringing it let go dropped 10 dB (ms).
type Lift struct {
	At float64 `json:"at"`
	Ms float64 `json:"ms"`
}

// KeyResult is one key's result over the whole recording.
type KeyResult struct {
	Key        int      `json:"key"`
	Notes      int      `json:"notes"`
	Heard      int      `json:"heard"`
	Level      float64  `json:"level_db"`  // its notes' level against the recording's loudness fit (median)
	LevelOff   float64  `json:"level_off"` // the same against its neighbours (dB)
	Strike     float64  `json:"strike_ms"` // its median strike delay
	StrikeOff  float64  `json:"strike_off"`
	Release    float64  `json:"release_ms"` // its median release delay
	ReleaseOff float64  `json:"release_off"`
	Releases   int      `json:"releases"`
	Flags      []string `json:"flags,omitempty"`
}

// NoteResult is one note as heard. Times in ms; Strike and Release are
// NaN-free: -1000 means not measured.
type NoteResult struct {
	T  int     `json:"t"`  // track
	K  int     `json:"k"`  // key
	On float64 `json:"on"` // seconds from the track's start
	V  int     `json:"v"`  // the file's velocity
	L  float64 `json:"l"`  // the level heard (dB)
	R  float64 `json:"r"`  // its rise over what was sounding before (dB)
	S  float64 `json:"s"`  // strike delay (ms)
	Re float64 `json:"re"` // release delay (ms)
	H  bool    `json:"h"`  // heard
	B  float64 `json:"b"`  // tone: upper partials against the lower (dB; notMeasured: none)
}

const notMeasured = -1000

// Result is a recording's analysis.
type Result struct {
	Version  int           `json:"version"`
	Analysed time.Time     `json:"analysed"`
	Seconds  float64       `json:"seconds"` // the recording's length
	Tracks   []TrackResult `json:"tracks"`
	Keys     []KeyResult   `json:"keys"`
	Notes    []NoteResult  `json:"notes"`
	Curve    [][2]float64  `json:"curve"` // [recording seconds, dB], about every quarter second
	Pairs    []PairResult  `json:"pairs,omitempty"`
	Heard    float64       `json:"heard"`    // share of the notes heard
	Loudness float64       `json:"loudness"` // median over the tracks found
	// Calibration: for a recording of the calibration test, its figures
	// key by key and since the last test (calibration.go).
	Calibration *Calibration `json:"calibration,omitempty"`
}

// Analyze checks a recording (mono, SampleRate) against what played.
func Analyze(samples []float32, ex Expected) Result {
	sp := Analyse(samples)
	res := Result{Version: ResultVersion, Analysed: time.Now().UTC().Truncate(time.Second),
		Seconds: float64(len(samples)) / SampleRate, Keys: []KeyResult{}, Notes: []NoteResult{}, Curve: [][2]float64{}}
	maps := alignTracks(sp, ex)
	floor := keyFloors(sp)

	byTrack := make([][]int, len(ex.Tracks))
	for i, n := range ex.Notes {
		byTrack[n.Track] = append(byTrack[n.Track], i)
	}
	measured := make([]NoteResult, len(ex.Notes))
	for i := range measured {
		measured[i] = NoteResult{S: notMeasured, Re: notMeasured, B: notMeasured}
	}
	for t, tr := range ex.Tracks {
		m := maps[t]
		r := TrackResult{Track: tr, Found: m.found, AudioStart: m.audio(tr.Start), Offset: m.offset, DriftPPM: m.drift * 1e6, Strength: m.strength}
		var lv, ld, strikes, rels []float64
		var lk []int
		for _, i := range byTrack[t] {
			n := ex.Notes[i]
			nr := NoteResult{T: t, K: n.Key, On: n.On - tr.Start, V: n.Vel, S: notMeasured, Re: notMeasured, B: notMeasured}
			r.Notes++
			if m.found {
				measureNote(sp, floor, &ex, i, m, &nr)
				if nr.H {
					nr.B = noteTone(samples, m.audio(n.On), n.Key)
				}
			}
			measured[i] = nr
			if nr.H {
				r.Heard++
				lv = append(lv, nr.L)
				ld = append(ld, loud(n.Vel))
				lk = append(lk, n.Key)
				if nr.S != notMeasured {
					strikes = append(strikes, nr.S)
				}
			}
			if nr.Re != notMeasured {
				rels = append(rels, nr.Re)
			}
		}
		r.Loudness = keyCorr(lk, lv, ld)
		r.StrikeMs = median(strikes)
		r.ReleaseMs, r.Releases = median(rels), len(rels)
		if m.found {
			r.Lifts = landings(sp, floor, &ex, t, m)
			ms := make([]float64, len(r.Lifts))
			for i, l := range r.Lifts {
				ms[i] = l.Ms
			}
			r.LandingMs, r.Landings = median(ms), len(ms)
		}
		res.Tracks = append(res.Tracks, r)
	}
	// Strike delays against the recording's own median: the sound's travel
	// and the analysis's latency are the same for every note.
	var all []float64
	for _, nr := range measured {
		if nr.H && nr.S != notMeasured {
			all = append(all, nr.S)
		}
	}
	base := median(all)
	for i := range measured {
		if measured[i].S != notMeasured {
			measured[i].S -= base
		}
	}
	for i := range res.Tracks {
		res.Tracks[i].StrikeMs -= base
	}
	res.Notes = measured
	res.Keys = keySummary(measured)
	res.Curve = curve(sp)
	heard, total := 0, 0
	var louds []float64
	for _, tr := range res.Tracks {
		heard += tr.Heard
		total += tr.Notes
		if tr.Found && tr.Heard >= 20 {
			louds = append(louds, tr.Loudness)
		}
	}
	if total > 0 {
		res.Heard = float64(heard) / float64(total)
	}
	res.Loudness = median(louds)
	res.Pairs = findPairs(res)
	for i := range res.Pairs {
		res.Pairs[i].Depth = pairDepth(&res, &ex, sp, maps, res.Pairs[i])
	}
	return res
}

// trackMap maps a track's performance time to recording time.
type trackMap struct {
	found    bool
	start    float64 // the track's start, performance time
	offset   float64 // recording minus performance, at start
	drift    float64 // extra seconds per second
	strength float64
}

func (m trackMap) audio(t float64) float64 { return t + m.offset + m.drift*(t-m.start) }

// frameOf is the frame centred on recording time t (fractional);
// perfFrame, the frame of performance time t in the expected onsets.
func frameOf(t float64) float64   { return (t - winCenter) / FrameSec }
func perfFrame(t float64) float64 { return t / FrameSec }

// alignTracks finds each track in the recording: the whole first, then
// track by track from where the one before ended (a recording may pause
// between pieces, or a piece run a little differently), then any drift
// within each.
func alignTracks(sp *Spectrum, ex Expected) []trackMap {
	R := sp.onsets()
	for i, v := range R {
		R[i] = math.Log1p(v)
	}
	// Smoothed by a frame either side, so a lag one frame off still counts.
	Rs := make([]float64, len(R))
	for i := range R {
		v := R[i]
		if i > 0 {
			v = math.Max(v, R[i-1])
		}
		if i+1 < len(R) {
			v = math.Max(v, R[i+1])
		}
		Rs[i] = v
	}
	end := 0.0
	for _, n := range ex.Notes {
		end = math.Max(end, n.On)
	}
	E := make([]float64, int(perfFrame(end))+2)
	for _, n := range ex.Notes {
		E[int(perfFrame(n.On))] += loud(n.Vel)
	}
	maps := make([]trackMap, len(ex.Tracks))
	if len(R) == 0 || len(ex.Notes) == 0 {
		return maps
	}
	// The whole: the lag of the recording against the performance.
	lo, hi := -len(E)+1, len(R)-1
	c := correlate(E, Rs, lo, hi)
	best := 0
	for i := range c {
		if c[i] > c[best] {
			best = i
		}
	}
	pred := float64(best+lo)*FrameSec + winCenter // recording minus performance
	for t, tr := range ex.Tracks {
		var idx []int
		for i, n := range ex.Notes {
			if n.Track == t {
				idx = append(idx, i)
			}
		}
		m := trackMap{start: tr.Start, offset: pred}
		if len(idx) < 5 {
			maps[t] = m
			continue
		}
		// Search within 15 s of the prediction.
		win := int(math.Round(15 / FrameSec))
		center := int(math.Round((pred - winCenter) / FrameSec))
		lag, z := bestLag(ex.Notes, idx, Rs, center-win, center+win)
		m.offset, m.strength = float64(lag)*FrameSec+winCenter, z
		// Found: the place stands out, or (music that repeats itself, so
		// other places score nearly as well) most of the notes land on
		// attacks in the recording.
		m.found = z >= 5 || hitShare(ex.Notes, idx, Rs, lag, attackLevel(Rs)) >= 0.6
		if m.found {
			m.offset, m.drift = refine(ex.Notes, idx, Rs, lag, tr.Start)
			pred = m.offset + m.drift*(tr.End-tr.Start)
		}
		maps[t] = m
	}
	return maps
}

// bestLag scores lags in [lo, hi] (frames, recording minus performance)
// for the notes idx, and returns the best and how far it stands out (in
// standard deviations of the other lags' scores).
func bestLag(notes []Note, idx []int, R []float64, lo, hi int) (int, float64) {
	scores := make([]float64, hi-lo+1)
	for _, i := range idx {
		f := int(perfFrame(notes[i].On))
		w := loud(notes[i].Vel)
		for lag := lo; lag <= hi; lag++ {
			if j := f + lag; j >= 0 && j < len(R) {
				scores[lag-lo] += w * R[j]
			}
		}
	}
	b := 0
	for i := range scores {
		if scores[i] > scores[b] {
			b = i
		}
	}
	// Spread of the scores away from the peak.
	var s, ss float64
	n := 0
	for i, v := range scores {
		if i < b-20 || i > b+20 {
			s += v
			ss += v * v
			n++
		}
	}
	if n < 10 {
		return b + lo, 0
	}
	mean := s / float64(n)
	sd := math.Sqrt(math.Max(ss/float64(n)-mean*mean, 1e-12))
	return b + lo, (scores[b] - mean) / sd
}

// attackLevel is the attack strength that only a quarter of the frames
// reach.
func attackLevel(R []float64) float64 {
	step := max(1, len(R)/20000)
	var v []float64
	for i := 0; i < len(R); i += step {
		v = append(v, R[i])
	}
	sort.Float64s(v)
	if len(v) == 0 {
		return 0
	}
	return v[len(v)*3/4]
}

// hitShare is the share of the notes (weighted by loudness) that land on
// an attack of at least level at lag.
func hitShare(notes []Note, idx []int, R []float64, lag int, level float64) float64 {
	var hit, all float64
	for _, i := range idx {
		w := loud(notes[i].Vel)
		all += w
		if j := int(perfFrame(notes[i].On)) + lag; j >= 0 && j < len(R) && R[j] >= level {
			hit += w
		}
	}
	if all == 0 {
		return 0
	}
	return hit / all
}

// refine fits offset and drift over 20-second windows of the track, each
// lined up within 150 ms of lag.
func refine(notes []Note, idx []int, R []float64, lag int, start float64) (offset, drift float64) {
	first, last := notes[idx[0]].On, notes[idx[len(idx)-1]].On
	var xs, ys []float64
	for w := first; w < last; w += 10 {
		var sel []int
		for _, i := range idx {
			if notes[i].On >= w && notes[i].On < w+20 {
				sel = append(sel, i)
			}
		}
		if len(sel) < 8 {
			continue
		}
		l, z := bestLag(notes, sel, R, lag-13, lag+13)
		if z < 3 {
			continue
		}
		xs = append(xs, w+10-start)
		ys = append(ys, float64(l)*FrameSec+winCenter)
	}
	if len(xs) < 3 {
		return float64(lag)*FrameSec + winCenter, 0
	}
	// A straight line, then once more without the points far from it.
	slope, icpt := fit(xs, ys)
	var xs2, ys2 []float64
	for i := range xs {
		if math.Abs(ys[i]-(icpt+slope*xs[i])) <= 0.03 {
			xs2 = append(xs2, xs[i])
			ys2 = append(ys2, ys[i])
		}
	}
	if len(xs2) >= 3 {
		slope, icpt = fit(xs2, ys2)
	}
	if math.Abs(slope) > 0.01 { // not a drift a clock makes
		return float64(lag)*FrameSec + winCenter, 0
	}
	return icpt, slope
}

func fit(xs, ys []float64) (slope, icpt float64) {
	n := float64(len(xs))
	var mx, my float64
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx /= n
	my /= n
	var sxy, sxx float64
	for i := range xs {
		sxy += (xs[i] - mx) * (ys[i] - my)
		sxx += (xs[i] - mx) * (xs[i] - mx)
	}
	if sxx == 0 {
		return 0, my
	}
	slope = sxy / sxx
	return slope, my - slope*mx
}

// keyFloors is each key's quiet level: the 10th percentile of its energy.
func keyFloors(sp *Spectrum) [keys]float64 {
	var out [keys]float64
	n := sp.Frames()
	if n == 0 {
		return out
	}
	step := max(1, n/20000)
	col := make([]float64, 0, n/step+1)
	for k := range keys {
		col = col[:0]
		for f := 0; f < n; f += step {
			col = append(col, float64(sp.Key[f][k]))
		}
		sort.Float64s(col)
		out[k] = col[len(col)/10]
	}
	return out
}

// partialKin says whether two keys share partials (octaves, twelfths, two
// octaves): one's sound hides the other's ending.
func partialKin(a, b int) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d == 0 || d == 12 || d == 19 || d == 24 || d == 28 || d == 31
}

// measureNote measures note i where the map puts it.
func measureNote(sp *Spectrum, floor [keys]float64, ex *Expected, i int, m trackMap, nr *NoteResult) {
	n := ex.Notes[i]
	k := n.Key - lowKey
	fa := frameOf(m.audio(n.On))
	fi := int(math.Round(fa))
	nf := sp.Frames()
	if fi-14 < 0 || fi+12 >= nf {
		return
	}
	at := func(f int) float64 { return float64(sp.Key[f][k]) }
	var before []float64
	for f := fi - 14; f <= fi-6; f++ {
		before = append(before, at(f))
	}
	b := median(before)
	peak := -1e9
	for f := fi - 3; f <= fi+10; f++ {
		peak = math.Max(peak, at(f))
	}
	// The note's level is the energy it adds at its harmonics, over what
	// was sounding there before (a chord's other notes, the pedal's
	// ringing, a neighbouring key's sound spilling into its bands). Heard
	// when that is well above the key's quiet level and the energy rises.
	added := math.Pow(10, peak/10) - math.Pow(10, b/10)
	nr.L, nr.R = db(math.Max(added, 1e-12)), peak-b
	nr.H = nr.R >= 1 && nr.L >= floor[k]+6
	if !nr.H {
		return
	}
	// Strike: the steepest rise, to a fraction of a frame.
	bd, bf := -1e9, fi
	for f := fi - 6; f <= fi+8; f++ {
		if d := at(f) - at(f-1); d > bd {
			bd, bf = d, f
		}
	}
	frac := 0.0
	if bf-1 >= 1 && bf+1 < nf {
		dm, d0, dp := at(bf-1)-at(bf-2), bd, at(bf+1)-at(bf)
		if den := dm - 2*d0 + dp; den < 0 {
			frac = 0.5 * (dm - dp) / den
		}
	}
	nr.S = (float64(bf) + frac - fa) * FrameSec * 1000
	nr.Re = releaseDelay(sp, floor, ex, i, m)
}

// releaseDelay is how long after the file's release the note's sound
// drops 12 dB, where that can be heard: a key with a damper (below F6),
// the damper pedal up, the note long enough and still sounding, no other
// note of the key or one sharing its partials around it.
func releaseDelay(sp *Spectrum, floor [keys]float64, ex *Expected, i int, m trackMap) float64 {
	n := ex.Notes[i]
	k := n.Key - lowKey
	if n.Key >= 89 || n.Off-n.On < 0.15 {
		return notMeasured
	}
	for t := n.Off - 0.05; t <= n.Off+0.45; t += 0.01 {
		if ex.damperAt(t) >= 96 {
			return notMeasured
		}
	}
	for j := max(0, i-200); j < min(len(ex.Notes), i+400); j++ {
		o := ex.Notes[j]
		if j == i || !partialKin(o.Key, n.Key) {
			continue
		}
		if o.On < n.Off+0.6 && o.Off > n.Off-0.05 {
			return notMeasured
		}
	}
	fr := int(math.Round(frameOf(m.audio(n.Off))))
	if fr-6 < 0 || fr+52 >= sp.Frames() {
		return notMeasured
	}
	var lv []float64
	for f := fr - 5; f <= fr-1; f++ {
		lv = append(lv, float64(sp.Key[f][k]))
	}
	level := median(lv)
	if level < floor[k]+12 {
		return notMeasured // already died away
	}
	for f := fr; f <= fr+52; f++ {
		if float64(sp.Key[f][k]) <= level-12 {
			return (float64(f) - frameOf(m.audio(n.Off))) * FrameSec * 1000
		}
	}
	return notMeasured
}

// landings measures, for each damper pedal lift in a track (from 128 or
// more to below, after at least 0.3 s down), how long until the notes it
// held ring 10 dB quieter.
func landings(sp *Spectrum, floor [keys]float64, ex *Expected, t int, m trackMap) []Lift {
	tr := ex.Tracks[t]
	var out []Lift
	d := ex.Damper
	for i := int(tr.Start*100) + 30; i < min(len(d), int(tr.End*100)); i++ {
		if !(d[i-1] >= 128 && d[i] < 128) {
			continue
		}
		down := true
		for j := i - 30; j < i; j++ {
			if d[j] < 128 {
				down = false
				break
			}
		}
		if !down {
			continue
		}
		tp := float64(i) / 100
		// The notes it held: let go before the lift, within 4 s, with dampers.
		held := map[int]bool{}
		clash := false
		for _, n := range ex.Notes {
			if n.Track != t || n.Key >= 89 {
				continue
			}
			if n.Off <= tp && n.Off >= tp-4 {
				held[n.Key-lowKey] = true
			}
		}
		for _, n := range ex.Notes {
			if n.Track == t && n.On >= tp-0.05 && n.On <= tp+0.6 {
				for k := range held {
					if partialKin(n.Key-lowKey, k) {
						clash = true
					}
				}
			}
			if n.Track == t && n.On <= tp && n.Off > tp && held[n.Key-lowKey] {
				clash = true // still held by the key
			}
		}
		if len(held) == 0 || clash {
			continue
		}
		fp := int(math.Round(frameOf(m.audio(tp))))
		if fp-6 < 0 || fp+52 >= sp.Frames() {
			continue
		}
		sum := func(f int) float64 {
			s := 0.0
			for k := range held {
				s += math.Pow(10, float64(sp.Key[f][k])/10)
			}
			return db(s)
		}
		var lv []float64
		quiet := 0.0
		for k := range held {
			quiet += math.Pow(10, (floor[k]+12)/10)
		}
		for f := fp - 5; f <= fp-1; f++ {
			lv = append(lv, sum(f))
		}
		level := median(lv)
		if level < db(quiet) {
			continue
		}
		for f := fp; f <= fp+52; f++ {
			if sum(f) <= level-10 {
				out = append(out, Lift{At: tp, Ms: (float64(f) - frameOf(m.audio(tp))) * FrameSec * 1000})
				break
			}
		}
	}
	return out
}

// keySummary works out each key's figures: its notes' levels against the
// recording's loudness fit, and against its neighbours'.
func keySummary(notes []NoteResult) []KeyResult {
	var xs, ys []float64
	for _, n := range notes {
		if n.H {
			xs = append(xs, loud(n.V))
			ys = append(ys, n.L)
		}
	}
	slope, icpt := 0.0, 0.0
	if len(xs) > 10 {
		slope, icpt = fit(xs, ys)
	}
	type acc struct{ level, strike, release []float64 }
	var a [keys]acc
	out := make([]KeyResult, keys)
	for k := range out {
		out[k].Key = k + lowKey
	}
	for _, n := range notes {
		k := n.K - lowKey
		out[k].Notes++
		if !n.H {
			continue
		}
		out[k].Heard++
		a[k].level = append(a[k].level, n.L-(icpt+slope*loud(n.V)))
		if n.S != notMeasured {
			a[k].strike = append(a[k].strike, n.S)
		}
		if n.Re != notMeasured {
			a[k].release = append(a[k].release, n.Re)
		}
	}
	for k := range out {
		out[k].Level = median(a[k].level)
		out[k].Strike = median(a[k].strike)
		out[k].Release = median(a[k].release)
		out[k].Releases = len(a[k].release)
	}
	// Against the neighbours: the median of the keys within four either
	// side that have enough notes.
	neigh := func(get func(KeyResult) (float64, bool), k int) (float64, bool) {
		var v []float64
		for j := k - 4; j <= k+4; j++ {
			if j == k || j < 0 || j >= keys {
				continue
			}
			if x, ok := get(out[j]); ok {
				v = append(v, x)
			}
		}
		if len(v) < 3 {
			return 0, false
		}
		return median(v), true
	}
	lvl := func(r KeyResult) (float64, bool) { return r.Level, r.Heard >= 8 }
	stk := func(r KeyResult) (float64, bool) { return r.Strike, r.Heard >= 8 }
	rel := func(r KeyResult) (float64, bool) { return r.Release, r.Releases >= 3 }
	for k := range out {
		r := &out[k]
		if m, ok := neigh(lvl, k); ok && r.Heard >= 8 {
			r.LevelOff = r.Level - m
			if math.Abs(r.LevelOff) >= 3 {
				r.Flags = append(r.Flags, "level")
			}
		}
		if m, ok := neigh(stk, k); ok && r.Heard >= 8 {
			r.StrikeOff = r.Strike - m
			if math.Abs(r.StrikeOff) >= 15 {
				r.Flags = append(r.Flags, "strike")
			}
		}
		if m, ok := neigh(rel, k); ok && r.Releases >= 3 {
			r.ReleaseOff = r.Release - m
			if math.Abs(r.ReleaseOff) >= 40 {
				r.Flags = append(r.Flags, "release")
			}
		}
		// Heard much less often than its neighbours (in a dense, pedalled
		// passage a soft note adds little, so the share alone says little).
		share := func(x KeyResult) (float64, bool) {
			return float64(x.Heard) / float64(max(1, x.Notes)), x.Notes >= 8
		}
		if m, ok := neigh(share, k); ok && r.Notes >= 8 {
			if s, _ := share(*r); s < m-0.3 {
				r.Flags = append(r.Flags, "unheard")
			}
		}
	}
	return out
}

// curve is the recording's loudness about every quarter second.
func curve(sp *Spectrum) [][2]float64 {
	per := max(1, int(math.Round(0.25/FrameSec)))
	out := [][2]float64{}
	for f := 0; f+per <= sp.Frames(); f += per {
		s := 0.0
		for j := f; j < f+per; j++ {
			s += math.Pow(10, float64(sp.Total[j])/10)
		}
		t := float64(f)*FrameSec + winCenter
		out = append(out, [2]float64{math.Round(t*100) / 100, math.Round(db(s/float64(per))*10) / 10})
	}
	return out
}

// keyCorr is the correlation of a and b within keys: each key's own mean
// taken out of both (keys with three notes or more), so the registers'
// different levels (the microphone, the piano's sound) do not count.
func keyCorr(keys []int, a, b []float64) float64 {
	type acc struct {
		sa, sb float64
		n      int
	}
	m := map[int]*acc{}
	for i, k := range keys {
		x := m[k]
		if x == nil {
			x = &acc{}
			m[k] = x
		}
		x.sa += a[i]
		x.sb += b[i]
		x.n++
	}
	var ca, cb []float64
	for i, k := range keys {
		if x := m[k]; x.n >= 3 {
			ca = append(ca, a[i]-x.sa/float64(x.n))
			cb = append(cb, b[i]-x.sb/float64(x.n))
		}
	}
	return corr(ca, cb)
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := slices.Clone(v)
	sort.Float64s(c)
	if len(c)%2 == 1 {
		return c[len(c)/2]
	}
	return (c[len(c)/2-1] + c[len(c)/2]) / 2
}

func corr(a, b []float64) float64 {
	n := float64(len(a))
	if n < 3 {
		return 0
	}
	var ma, mb float64
	for i := range a {
		ma += a[i]
		mb += b[i]
	}
	ma /= n
	mb /= n
	var sab, saa, sbb float64
	for i := range a {
		sab += (a[i] - ma) * (b[i] - mb)
		saa += (a[i] - ma) * (a[i] - ma)
		sbb += (b[i] - mb) * (b[i] - mb)
	}
	if saa == 0 || sbb == 0 {
		return 0
	}
	return sab / math.Sqrt(saa*sbb)
}
