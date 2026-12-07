// Package align finds where a piece plays inside a longer recording: a
// recording of a whole set ("24 Preludes, Op. 28" as one file), and a
// performance of one of its pieces alone (the owner, 2026-12-06: "Holds
// No. 15" should play from there).
//
// The two are different performances: other tempi, rubato, a few wrong or
// missed notes. So the notes are aligned, in two passes:
//
//  1. Coarse: the pitch classes sounding in short frames (chroma), and a
//     subsequence dynamic time warping (DTW) of the piece's frames against
//     the whole set's. Every end in the set gets its cheapest match; the
//     best few that do not overlap are candidates.
//  2. Fine: around each candidate, the notes struck together (chords) of
//     the two, aligned again by DTW within a band about the coarse path.
//     The piece's notes are then looked for in the set, each where the
//     path puts it; the share found both ways (recall and precision, as an
//     F-score) is the confidence.
//
// The start is the first chord matched; the end is where its last chord
// stops sounding (its keys and the damper up), and never past the next
// piece's first note.
package align

import (
	"math"
	"math/bits"
	"sort"

	"sepiano/edit"
	"sepiano/se"
)

// Note is one sounding key press, in milliseconds from the start.
type Note struct {
	On, Off int32
	Key     uint8
}

// Piece is a performance as the aligner reads it.
type Piece struct {
	Notes  []Note // by onset, then key
	Damper []byte // the damper pedal, one sample every DamperMs (0 up, 255 down)
	End    int32  // the end of the performance, in ms
}

// DamperMs is the damper's sample period (se.DamperPeriod ticks).
const DamperMs = se.DamperPeriod * 1000 / se.TicksPerSecond

// MinConfidence is the confidence below which a match is not offered: about
// one note in three of either performance has no partner in the other.
const MinConfidence = 0.6

// silentVel: velocity 0 and 640 or more press a key without sounding it
// (play.exe 1044H; docs/SE-FILE-FORMAT.md).
const silentVel = 640

func ticksMs(t uint32) int32 { return int32(int64(t) * 1000 / se.TicksPerSecond) }

// FromPerformance reads the notes that sound, and the damper.
func FromPerformance(p *se.Performance) *Piece {
	d := edit.FromPerformance(p)
	pc := &Piece{End: ticksMs(d.End)}
	for _, n := range d.Notes {
		if n.Vel == 0 || n.Vel >= silentVel {
			continue
		}
		pc.Notes = append(pc.Notes, Note{On: ticksMs(n.On), Off: ticksMs(n.Off), Key: n.Key})
	}
	sortNotes(pc.Notes)
	if p.Damper != nil {
		pc.Damper = p.Damper.Samples
	}
	return pc
}

func sortNotes(ns []Note) {
	sort.SliceStable(ns, func(i, j int) bool {
		if ns[i].On != ns[j].On {
			return ns[i].On < ns[j].On
		}
		return ns[i].Key < ns[j].Key
	})
}

// Match is where a piece plays inside a set's recording.
type Match struct {
	StartMs int32 `json:"start_ms"` // its first note
	EndMs   int32 `json:"end_ms"`   // where its last notes stop sounding
	LastMs  int32 `json:"last_ms"`  // its last note's onset
	// Confidence is the F-score of the notes found (0 to 1): how many of
	// the piece's notes the set plays where the alignment puts them
	// (Recall), and how many of the set's notes there the piece has
	// (Precision).
	Confidence float64 `json:"confidence"`
	Recall     float64 `json:"recall"`
	Precision  float64 `json:"precision"`

	first, last int32 // the set's first and last notes of it
}

// Candidates is how many places in the set the fine pass checks.
const Candidates = 3

// Find finds where ref plays inside set. ok is false when the piece was
// not found there with at least MinConfidence; the best match is still
// returned, for diagnosis.
func Find(set, ref *Piece) (Match, bool) {
	m, ok := find(set, ref)
	if ok {
		m = extend(set, ref, m)
	}
	return m, ok
}

func find(set, ref *Piece) (best Match, ok bool) {
	if len(ref.Notes) < 8 || len(set.Notes) < len(ref.Notes)/4 {
		return Match{}, false
	}
	r0, r1 := ref.Notes[0].On, lastOnset(ref.Notes)
	s0, s1 := set.Notes[0].On, lastOnset(set.Notes)
	hop := frameHop(r1 - r0)
	rf := makeFrames(ref.Notes, r0, r1, hop)
	sf := makeFrames(set.Notes, s0, s1, hop)
	ends, starts := coarse(sf, rf)
	rev := chords(ref.Notes)
	sev := chords(set.Notes)
	for _, c := range candidates(ends, starts, rf.n) {
		path := coarsePath(sf, rf, c)
		if len(path) == 0 {
			continue
		}
		m, ok := fine(set, ref, sf, rf, path, sev, rev)
		if ok && m.Confidence > best.Confidence {
			best = m
		}
	}
	return best, best.Confidence >= MinConfidence
}

func lastOnset(ns []Note) int32 {
	t := int32(0)
	for _, n := range ns {
		t = max(t, n.On)
	}
	return t
}

// frameHop is the coarse frame length for a piece of this length: about
// 200 frames, between 0.2 and 1 s.
func frameHop(dur int32) int32 {
	h := dur / 200
	h = (h + 25) / 50 * 50
	return min(max(h, 200), 1000)
}

// frames are chroma vectors: the twelve pitch classes struck (and, more
// lightly, held) in each frame, then a thirteenth for silence, each frame
// of unit length, so that 1 - the dot product of two is their distance.
type frames struct {
	t0, hop int32
	n       int
	v       []float32 // n × dims
}

const dims = 13

func makeFrames(ns []Note, from, to, hop int32) frames {
	f := frames{t0: from, hop: hop, n: int((to-from)/hop) + 1}
	f.v = make([]float32, f.n*dims)
	const held, heldFrames = 0.25, 8
	for _, x := range ns {
		if x.On < from || x.On > to {
			continue
		}
		i := int((x.On - from) / hop)
		pc := int(x.Key % 12)
		f.v[i*dims+pc]++
		for g := i + 1; g < f.n && g <= i+heldFrames && from+int32(g)*hop < x.Off; g++ {
			f.v[g*dims+pc] += held
		}
	}
	for i := 0; i < f.n; i++ {
		v := f.v[i*dims : i*dims+dims]
		var sum float32
		for k := 0; k < 12; k++ {
			v[k] = float32(math.Sqrt(float64(v[k])))
			sum += v[k] * v[k]
		}
		if sum == 0 {
			v[12] = 1
			continue
		}
		inv := float32(1 / math.Sqrt(float64(sum)))
		for k := 0; k < 12; k++ {
			v[k] *= inv
		}
	}
	return f
}

func dist(a, b []float32) float32 {
	a, b = a[:dims], b[:dims]
	var d float32
	for k := range a {
		d += a[k] * b[k]
	}
	return 1 - d
}

// coarse is the subsequence DTW of ref's frames against set's: for each
// set frame i, the cost of the cheapest alignment of the whole of ref that
// ends there, and the frame where that alignment starts. Steps: both on,
// the set on, or ref on, each adding the cost of the cell reached.
func coarse(set, ref frames) (ends []float32, starts []int32) {
	n, m := set.n, ref.n
	prev, cur := make([]float32, m), make([]float32, m)
	ps, cs := make([]int32, m), make([]int32, m)
	ends, starts = make([]float32, n), make([]int32, n)
	for i := 0; i < n; i++ {
		sv := set.v[i*dims : i*dims+dims]
		cur[0], cs[0] = dist(sv, ref.v[:dims]), int32(i)
		for j := 1; j < m; j++ {
			best, s := cur[j-1], cs[j-1]
			if i > 0 {
				if prev[j-1] <= best {
					best, s = prev[j-1], ps[j-1]
				}
				if prev[j] < best {
					best, s = prev[j], ps[j]
				}
			}
			cur[j], cs[j] = dist(sv, ref.v[j*dims:j*dims+dims])+best, s
		}
		ends[i], starts[i] = cur[m-1], cs[m-1]
		prev, cur = cur, prev
		ps, cs = cs, ps
	}
	return ends, starts
}

// span is a stretch of set frames, from and to inclusive.
type span struct{ from, to int }

// candidates are the best few ends that do not overlap, the cheapest first.
// An end far costlier than the best is no candidate.
func candidates(ends []float32, starts []int32, m int) []span {
	order := make([]int, len(ends))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return ends[order[a]] < ends[order[b]] })
	var out []span
	for _, i := range order {
		if len(out) == Candidates {
			break
		}
		if len(out) > 0 && ends[i] > 2*ends[order[0]]+0.1*float32(m) {
			break
		}
		s := span{int(starts[i]), i}
		clash := false
		for _, o := range out {
			if s.from <= o.to && o.from <= s.to {
				clash = true
				break
			}
		}
		if !clash {
			out = append(out, s)
		}
	}
	return out
}

// coarsePath aligns ref again on the set's frames about a candidate, and
// returns the path: for each of ref's frames, the set frames it meets.
func coarsePath(set, ref frames, c span) []span {
	m := ref.n
	pad := max(m/10, int(4000/set.hop))
	a, b := max(0, c.from-pad), min(set.n-1, c.to+pad)
	w := b - a + 1
	d := make([]float32, w*m)
	at := func(i, j int) float32 { return d[i*m+j] }
	for i := 0; i < w; i++ {
		sv := set.v[(a+i)*dims : (a+i)*dims+dims]
		for j := 0; j < m; j++ {
			c := dist(sv, ref.v[j*dims:j*dims+dims])
			switch {
			case j == 0:
				d[i*m] = c
			case i == 0:
				d[j] = c + at(0, j-1)
			default:
				d[i*m+j] = c + min(at(i-1, j-1), at(i-1, j), at(i, j-1))
			}
		}
	}
	end := 0
	for i := 1; i < w; i++ {
		if at(i, m-1) < at(end, m-1) {
			end = i
		}
	}
	path := make([]span, m)
	for j := range path {
		path[j] = span{math.MaxInt32, -1}
	}
	i, j := end, m-1
	for {
		path[j].from = min(path[j].from, a+i)
		path[j].to = max(path[j].to, a+i)
		if j == 0 {
			break
		}
		switch {
		case i == 0:
			j--
		default:
			diag, up, left := at(i-1, j-1), at(i-1, j), at(i, j-1)
			switch {
			case diag <= up && diag <= left:
				i, j = i-1, j-1
			case up <= left:
				i--
			default:
				j--
			}
		}
	}
	return path
}

// chord is the notes struck together: within chordMs of the first.
type chord struct {
	t      int32     // the first onset
	keys   [2]uint64 // keys struck, key-21 as the bit
	pcs    uint16    // their pitch classes
	nk, np float32   // how many keys, pitch classes
	first  int32     // the first note's index
	n      int32     // how many notes
}

const chordMs = 50

func chords(ns []Note) []chord {
	var out []chord
	for i, x := range ns {
		if len(out) == 0 || x.On-out[len(out)-1].t > chordMs {
			out = append(out, chord{t: x.On, first: int32(i)})
		}
		c := &out[len(out)-1]
		k := int(x.Key) - edit.Lowest
		c.keys[k>>6] |= 1 << (k & 63)
		c.pcs |= 1 << (x.Key % 12)
		c.n++
	}
	for i := range out {
		c := &out[i]
		c.nk = float32(bits.OnesCount64(c.keys[0]) + bits.OnesCount64(c.keys[1]))
		c.np = float32(bits.OnesCount16(c.pcs))
	}
	return out
}

// chordDist is 1 - how much two chords share: the keys they have in common
// as a share of each, averaged; the same pitch class in another octave
// counts half.
func chordDist(a, b *chord) float32 {
	k := float32(bits.OnesCount64(a.keys[0]&b.keys[0]) + bits.OnesCount64(a.keys[1]&b.keys[1]))
	s := (k/a.nk + k/b.nk) / 2
	p := float32(bits.OnesCount16(a.pcs & b.pcs))
	if sp := (p/a.np + p/b.np) / 4; sp > s {
		s = sp
	}
	return 1 - s
}

// edgeMs: the fine pass looks this far about the coarse path near the
// piece's first and last notes.
const edgeMs = 6000

// goodChord: chords this close (chordDist) are the same chord played.
const goodChord = 0.5

// fine aligns the chords of ref on the set's within a band about the coarse
// path, then finds the piece's notes in the set.
func fine(set, ref *Piece, sf, rf frames, path []span, sev, rev []chord) (Match, bool) {
	band := max(2*sf.hop, 2000)
	// For each of ref's chords, the set's chords it may meet: [lo, hi].
	lo, hi := make([]int, len(rev)), make([]int, len(rev))
	setAt := func(t int32) int { // the first set chord at or after t
		return sort.Search(len(sev), func(i int) bool { return sev[i].t >= t })
	}
	r1 := rev[len(rev)-1].t
	for j, c := range rev {
		f := min(max(int((c.t-rf.t0)/rf.hop), 0), len(path)-1)
		p := path[f]
		// Wider at either end, where the coarse path may have started late
		// or stopped early.
		b := band
		if c.t-rf.t0 < edgeMs || r1-c.t < edgeMs {
			b = max(band, edgeMs)
		}
		lo[j] = setAt(sf.t0 + int32(p.from)*sf.hop - b)
		hi[j] = setAt(sf.t0+int32(p.to+1)*sf.hop+b) - 1
	}
	for j := 1; j < len(rev); j++ {
		lo[j] = max(lo[j], lo[j-1])
		hi[j] = max(hi[j], hi[j-1])
	}
	for j := len(rev) - 2; j >= 0; j-- {
		hi[j] = min(hi[j], hi[j+1])
	}
	for j := 1; j < len(rev); j++ {
		lo[j] = min(lo[j], hi[j-1]) // reachable from the row before
	}
	off := make([]int, len(rev)+1)
	for j := range rev {
		if hi[j] < lo[j] {
			return Match{}, false
		}
		off[j+1] = off[j] + hi[j] - lo[j] + 1
	}
	inf := float32(math.Inf(1))
	d := make([]float32, off[len(rev)])
	at := func(j, l int) float32 {
		if j < 0 || l < lo[j] || l > hi[j] {
			return inf
		}
		return d[off[j]+l-lo[j]]
	}
	for j := range rev {
		for l := lo[j]; l <= hi[j]; l++ {
			c := chordDist(&rev[j], &sev[l])
			if j == 0 {
				d[l-lo[0]] = c // the set may start anywhere
				continue
			}
			d[off[j]+l-lo[j]] = c + min(at(j-1, l-1), at(j-1, l), at(j, l-1))
		}
	}
	last := len(rev) - 1
	end := lo[last]
	for l := lo[last]; l <= hi[last]; l++ {
		if at(last, l) < at(last, end) {
			end = l
		}
	}
	// Back along the path: each ref chord's set chord (the closest match
	// where it meets several).
	match := make([]int, len(rev))
	cost := make([]float32, len(rev))
	for j := range cost {
		cost[j] = inf
	}
	j, l := last, end
	for {
		if c := chordDist(&rev[j], &sev[l]); c < cost[j] {
			match[j], cost[j] = l, c
		}
		if j == 0 {
			break
		}
		diag, up, left := at(j-1, l-1), at(j-1, l), at(j, l-1)
		switch {
		case diag <= up && diag <= left:
			j, l = j-1, l-1
		case up <= left:
			j--
		default:
			l--
		}
	}
	m := Match{}
	// The start and end: the first and last of ref's chords that the set
	// plays well, not a stray note at either end of ref (a file cut a
	// moment late: MAESTRO's Prelude No. 15 ends with two notes of No. 24).
	jf, jl := 0, last
	for jf < last && cost[jf] > goodChord {
		jf++
	}
	for jl > jf && cost[jl] > goodChord {
		jl--
	}
	// The first chord, and any struck just before it (a spread chord's
	// first notes).
	first := match[jf]
	f := first
	for f > 0 && sev[f].t-sev[f-1].t < 200 && sev[first].t-sev[f-1].t < 1000 {
		f--
	}
	m.StartMs = sev[f].t
	// The last chord, and any struck just after it.
	end = match[jl]
	e := end
	for e+1 < len(sev) && sev[e+1].t-sev[e].t < 200 && sev[e+1].t-sev[end].t < 1000 {
		e++
	}
	lastNote := sev[e].first + sev[e].n - 1
	m.first, m.last = sev[f].first, lastNote
	m.LastMs = set.Notes[lastNote].On
	m.EndMs = soundEnd(set, int(set.Notes[sev[f].first].On), int(lastNote))
	m.Recall, m.Precision = noteMatch(set, ref, sev, rev, match, sev[f].first, lastNote)
	if m.Recall+m.Precision > 0 {
		m.Confidence = 2 * m.Recall * m.Precision / (m.Recall + m.Precision)
	}
	return m, true
}

// soundEnd is where the set's notes up to its note last stop sounding:
// every key struck since start up, and the damper up after them; never
// past the next note struck (the next piece), nor ten seconds past the last.
func soundEnd(set *Piece, start, last int) int32 {
	lastOn := set.Notes[last].On
	next := set.End
	if last+1 < len(set.Notes) {
		next = set.Notes[last+1].On
	}
	limit := min(next, lastOn+10000, set.End)
	end := lastOn
	for i := last; i >= 0 && set.Notes[i].On >= int32(start); i-- {
		end = max(end, set.Notes[i].Off)
	}
	end = min(end, limit)
	// The damper holds the strings: wait for it to come up.
	const up = 64
	for k := int(end / DamperMs); k < len(set.Damper) && int32(k)*DamperMs < limit; k++ {
		if set.Damper[k] <= up {
			return max(end, int32(k)*DamperMs)
		}
	}
	if int(end/DamperMs) >= len(set.Damper) {
		return end
	}
	return limit
}

// gapMs: a silence this long between notes struck may part two pieces.
const gapMs = 1000

// extend takes the match back to the silence before it, and on to the
// silence after it, when the music between is the piece's own: the
// alignment may start freely anywhere, so where the piece opens with a bar
// played again and again (Prelude No. 24's left hand), or the set's
// pianist takes a repeat the other did not, it started late. Each step
// goes to the silence before (or after), and only if the notes on the way
// are found in the piece's opening (or ending), at most four steps and no
// further than the piece is long.
func extend(set, ref *Piece, m Match) Match {
	reach := max(10000, m.LastMs-m.StartMs)
	for range 4 {
		i := int(m.first)
		q := i
		for q > 0 && set.Notes[q].On-set.Notes[q-1].On < gapMs {
			q--
		}
		if q == i || m.StartMs-set.Notes[q].On > reach || !ownMusic(set.Notes[q:i], ref.Notes, true) {
			break
		}
		m.first, m.StartMs = int32(q), set.Notes[q].On
	}
	moved := false
	for range 4 {
		i := int(m.last)
		q := i
		for q+1 < len(set.Notes) && set.Notes[q+1].On-set.Notes[q].On < gapMs {
			q++
		}
		if q == i || set.Notes[q].On-m.LastMs > reach || !ownMusic(set.Notes[i+1:q+1], ref.Notes, false) {
			break
		}
		m.last, m.LastMs, moved = int32(q), set.Notes[q].On, true
	}
	if moved {
		m.EndMs = soundEnd(set, int(m.first), int(m.last))
	}
	return m
}

// ownMusic says whether a stretch of the set is found in the piece's
// opening (or its ending): its first (last) half, or more for a short
// piece. A few notes within a second and a half (an upbeat, a last
// chord spread out) are its own.
func ownMusic(stretch, ref []Note, opening bool) bool {
	dur := stretch[len(stretch)-1].On - stretch[0].On
	if len(stretch) < 12 {
		return dur <= 1500
	}
	r0, r1 := ref[0].On, lastOnset(ref)
	win := max(2*dur+5000, (r1-r0)/2)
	var part []Note
	for _, n := range ref {
		if opening && n.On <= r0+win || !opening && n.On >= r1-win {
			part = append(part, n)
		}
	}
	if len(part) == 0 {
		return false
	}
	_, ok := find(&Piece{Notes: part, End: lastOnset(part) + 1}, &Piece{Notes: stretch, End: stretch[len(stretch)-1].On + 1})
	return ok
}

// noteMatch finds ref's notes in the set, each near where the chord path
// puts its chord: recall is the share of ref's notes found, precision the
// share of the set's notes from first to last that were.
func noteMatch(set, ref *Piece, sev, rev []chord, match []int, first, last int32) (recall, precision float64) {
	const tol = 150
	// The set's notes in the stretch, by key, in order of onset.
	byKey := map[uint8][]int32{}
	for i := first; i <= last; i++ {
		k := set.Notes[i].Key
		byKey[k] = append(byKey[k], i)
	}
	used := make([]bool, last-first+1)
	found := 0
	for j, c := range rev {
		shift := sev[match[j]].t - c.t
		for i := c.first; i < c.first+c.n; i++ {
			x := ref.Notes[i]
			want := x.On + shift
			cands := byKey[x.Key]
			k := sort.Search(len(cands), func(k int) bool { return set.Notes[cands[k]].On >= want-tol })
			bestK, bestD := -1, int32(tol+1)
			for ; k < len(cands); k++ {
				s := cands[k]
				dt := set.Notes[s].On - want
				if dt > tol {
					break
				}
				if used[s-first] {
					continue
				}
				if dt < 0 {
					dt = -dt
				}
				if dt < bestD {
					bestK, bestD = k, dt
				}
			}
			if bestK >= 0 {
				used[cands[bestK]-first] = true
				found++
			}
		}
	}
	return float64(found) / float64(len(ref.Notes)), float64(found) / float64(last-first+1)
}
