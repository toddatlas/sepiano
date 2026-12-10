package listen

import (
	"math"
	"sort"
)

// CompareResult compares two pieces as heard (two tracks of recordings,
// or two tracks of one): their notes matched one to one (the same key at
// the same moment, once the two files are lined up), and each matched
// pair's levels compared. For a Zenph original and its transcription it
// says how alike the two sound, note by note, on this piano.
type CompareResult struct {
	NotesA  int     `json:"notes_a"`
	NotesB  int     `json:"notes_b"`
	Matched int     `json:"matched"`
	ShiftS  float64 `json:"shift_s"` // B's file runs this much later than A's
	// FilesAlike: how alike the two files' loudness is (correlation over
	// the matched notes); Level: how alike they sounded (the levels heard).
	FilesAlike float64 `json:"files_alike"`
	Level      float64 `json:"level"`
	LevelDiff  float64 `json:"level_diff_db"` // B against A, median
	Spread     float64 `json:"spread_db"`     // half the notes within this of LevelDiff
	RangeA     float64 `json:"range_a_db"`    // loudest 5% to softest 5% of the notes heard
	RangeB     float64 `json:"range_b_db"`
	// Keys: each key's difference (B against A, beyond LevelDiff), for keys
	// with at least three matched notes heard in both.
	Keys []KeyDiff `json:"keys"`
}

// KeyDiff is one key's level difference in a comparison.
type KeyDiff struct {
	Key  int     `json:"key"`
	N    int     `json:"n"`
	Diff float64 `json:"diff_db"`
}

// PairResult is two tracks of one recording found to be the same piece
// (an original and its conversion, say), compared.
type PairResult struct {
	A       int           `json:"a"`
	B       int           `json:"b"`
	Compare CompareResult `json:"compare"`
	Depth   *PairDepth    `json:"depth,omitempty"` // depth.go
}

// Compare matches and compares two tracks' notes.
func Compare(a, b []NoteResult) CompareResult {
	r := CompareResult{NotesA: len(a), NotesB: len(b), Keys: []KeyDiff{}}
	if len(a) == 0 || len(b) == 0 {
		return r
	}
	shift, pairs := matchNotes(a, b)
	r.ShiftS = shift
	var la, lb, va, vb, diffs []float64
	perKey := map[int][]float64{}
	for _, m := range pairs {
		i, j := m[0], m[1]
		r.Matched++
		va = append(va, loud(a[i].V))
		vb = append(vb, loud(b[j].V))
		if a[i].H && b[j].H {
			la = append(la, a[i].L)
			lb = append(lb, b[j].L)
			d := b[j].L - a[i].L
			diffs = append(diffs, d)
			perKey[a[i].K] = append(perKey[a[i].K], d)
		}
	}
	r.FilesAlike = corr(va, vb)
	r.Level = corr(la, lb)
	r.LevelDiff = median(diffs)
	var dev []float64
	for _, d := range diffs {
		dev = append(dev, math.Abs(d-r.LevelDiff))
	}
	r.Spread = median(dev)
	r.RangeA, r.RangeB = spread(heardLevels(a)), spread(heardLevels(b))
	for k := lowKey; k < lowKey+keys; k++ {
		if d := perKey[k]; len(d) >= 3 {
			r.Keys = append(r.Keys, KeyDiff{Key: k, N: len(d), Diff: median(d) - r.LevelDiff})
		}
	}
	return r
}

// matchNotes lines two tracks' notes up: the shift (how much later b's
// file runs) and the matched pairs (index in a, index in b), each note in
// one pair at most, nearest first within 60 ms.
func matchNotes(a, b []NoteResult) (float64, [][2]int) {
	byKey := map[int][]int{}
	for j, n := range b {
		byKey[n.K] = append(byKey[n.K], j)
	}
	// The shift: the commonest onset difference of same-key notes, in
	// 20 ms bins, within 5 s.
	hist := map[int]int{}
	for _, n := range a {
		for _, j := range byKey[n.K] {
			if d := b[j].On - n.On; math.Abs(d) <= 5 {
				hist[int(math.Round(d*50))]++
			}
		}
	}
	bestBin, bestN := 0, -1
	for k, c := range hist {
		s := c + hist[k-1] + hist[k+1]
		if s > bestN || s == bestN && abs(k) < abs(bestBin) {
			bestBin, bestN = k, s
		}
	}
	shift := float64(bestBin) / 50
	// Refine: the median difference of pairs within 40 ms of it.
	var ds []float64
	for _, n := range a {
		for _, j := range byKey[n.K] {
			if d := b[j].On - n.On - shift; math.Abs(d) <= 0.04 {
				ds = append(ds, d)
			}
		}
	}
	shift += median(ds)
	// Match nearest first within 60 ms.
	type cand struct {
		i, j int
		d    float64
	}
	var cs []cand
	for i, n := range a {
		for _, j := range byKey[n.K] {
			if d := math.Abs(b[j].On - n.On - shift); d <= 0.06 {
				cs = append(cs, cand{i, j, d})
			}
		}
	}
	sort.Slice(cs, func(x, y int) bool { return cs[x].d < cs[y].d })
	usedA, usedB := make([]bool, len(a)), make([]bool, len(b))
	var pairs [][2]int
	for _, c := range cs {
		if usedA[c.i] || usedB[c.j] {
			continue
		}
		usedA[c.i], usedB[c.j] = true, true
		pairs = append(pairs, [2]int{c.i, c.j})
	}
	return shift, pairs
}

func heardLevels(ns []NoteResult) []float64 {
	var out []float64
	for _, n := range ns {
		if n.H {
			out = append(out, n.L)
		}
	}
	return out
}

// spread is the loudest 5% to the softest 5%.
func spread(v []float64) float64 {
	if len(v) < 20 {
		return 0
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c[len(c)*95/100] - c[len(c)*5/100]
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// TrackNotes is one track's notes of a result.
func (r *Result) TrackNotes(t int) []NoteResult {
	var out []NoteResult
	for _, n := range r.Notes {
		if n.T == t {
			out = append(out, n)
		}
	}
	return out
}

// findPairs compares each track with the next; the two are a pair when
// most of their notes match (the same piece, the same performance).
func findPairs(res Result) []PairResult {
	var out []PairResult
	for t := 0; t+1 < len(res.Tracks); t++ {
		if !res.Tracks[t].Found || !res.Tracks[t+1].Found {
			continue
		}
		c := Compare(res.TrackNotes(t), res.TrackNotes(t+1))
		if fewer := min(c.NotesA, c.NotesB); fewer >= 20 && float64(c.Matched) >= 0.6*float64(fewer) {
			out = append(out, PairResult{A: t, B: t + 1, Compare: c})
			t++ // a track belongs to one pair
		}
	}
	return out
}
