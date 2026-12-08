package main

// sepianod compare: how close one album's performances are to another's,
// track by track (docs/AUDIO.md, "Gould 1955: the converter against
// Zenph"). Made to measure the audio converter against Zenph's
// re-performance of the same recording: both are read from the piano
// service (the editor's view of a piece: notes, damper, soft pedal),
// lined up in time, and matched note by note.

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"sepiano/edit"
	"sepiano/piano"
	"sepiano/se"
)

// perfDoc is GET /pieces/{id}/performance, the parts compared.
type perfDoc struct {
	TickHz       int         `json:"tick_hz"`
	End          uint32      `json:"end"`
	Notes        [][4]uint32 `json:"notes"` // key, on, off, velocity
	Damper       []int       `json:"damper"`
	DamperPeriod int         `json:"damper_period"`
}

type cmpNote struct {
	key      int
	on, off  float64 // seconds
	vel      int     // SE velocity: smaller is louder
	matched  int     // index of the matched note in the other list, or -1
	duration float64
}

// cmpResult is one track's comparison.
type cmpResult struct {
	Track                 int
	Title                 string
	Ref, Test, Matched    int
	Precision, Recall, F1 float64
	OnsetMedMs, OnsetP90  float64
	ReleaseMedMs          float64
	VelCorr               float64 // correlation of log velocities, matched notes
	VelRatio              float64 // median test/reference SE velocity (above 1: the test softer)
	Octave                int     // extra notes an octave from a missed one, at its time
	Shift                 float64 // seconds the test runs after the reference
	Scale                 float64 // the test's time per reference second
	PedalRef, PedalTest   float64 // share of the time the damper is down
	PedalAgree            float64 // share of the time both agree, down or up
	JitterRef, JitterTest float64 // median jump in loudness from note to note in a voice (piano.JitterSurvey)
	// Damper changes (pedalChanges): the share of the reference's found in
	// the test, the median offset of presses and releases (ms, above 0
	// late), the median size of the offsets.
	PedalFound, PedalPressMs, PedalReleaseMs, PedalAbsMs, PedalExtra float64
	velPairs                                                         [][2]int
	ref, test                                                        []cmpNote // the notes, matched (for -notes)
}

func compareCmd(args []string) int {
	fl := flag.NewFlagSet("sepianod compare", flag.ExitOnError)
	server := fl.String("server", "http://raspberrypi.local", "the piano service")
	tol := fl.Float64("tolerance", 0.05, "onset tolerance for a match, in seconds (50 ms is the usual measure)")
	csvOut := fl.String("csv", "", "write each track's figures to this CSV file")
	pieces := fl.Bool("pieces", false, "compare pieces, by id: REFERENCE TEST [TEST …]")
	notesOut := fl.String("notes", "", "write every test note to this CSV file, with the reference note it matched (to study loudness)")
	pairsFile := fl.String("pairs", "", "compare files on this computer, not the piano's: a file of lines TRACK<tab>REFERENCE<tab>TEST, each an SE file (.kb) or a transcription's .notes.json (made into SE as sepianod audio does)")
	even := fl.Bool("even", false, "even out the test's loudness first, 30% toward the notes around it, to measure what that would do (piano.EvenVelocities; never applied to what plays)")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sepianod compare [-server URL] [-tolerance S] [-csv FILE] \"REFERENCE ALBUM\" \"TEST ALBUM\"\n       sepianod compare -pieces REFERENCE_ID TEST_ID [TEST_ID …]")
		fl.PrintDefaults()
	}
	fl.Parse(args)
	base := strings.TrimRight(*server, "/")
	if *pairsFile != "" {
		results, err := comparePairs(*pairsFile, *tol, *even)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		printComparison(results)
		if *csvOut != "" {
			if err := writeComparison(*csvOut, results); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		if *notesOut != "" {
			if err := writeNotes(*notesOut, results); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		return 0
	}
	if *pieces {
		// One reference against one or more versions of it (each its own
		// row: several transcriptions of the same recording, say).
		if fl.NArg() < 2 {
			fl.Usage()
			return 2
		}
		a, err := fetchPerf(base, fl.Arg(0))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		var results []cmpResult
		for i, id := range fl.Args()[1:] {
			b, err := fetchPerf(base, id)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
			r := comparePerfs(a, b, *tol, *even)
			r.Track, r.Title = i+1, id
			results = append(results, r)
		}
		if len(results) == 0 {
			return 1
		}
		printComparison(results)
		if *csvOut != "" {
			if err := writeComparison(*csvOut, results); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		if *notesOut != "" {
			if err := writeNotes(*notesOut, results); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		return 0
	}
	if fl.NArg() != 2 {
		fl.Usage()
		return 2
	}
	ref, err := albumTracks(base, fl.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	test, err := albumTracks(base, fl.Arg(1))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var results []cmpResult
	for _, n := range sortedKeys(ref) {
		t, ok := test[n]
		if !ok {
			continue
		}
		a, err := fetchPerf(base, ref[n].id)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		b, err := fetchPerf(base, t.id)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		r := comparePerfs(a, b, *tol, *even)
		r.Track, r.Title = n, ref[n].title
		results = append(results, r)
	}
	if len(results) == 0 {
		fmt.Fprintln(os.Stderr, "no tracks in common (by track number)")
		return 1
	}
	printComparison(results)
	if *csvOut != "" {
		if err := writeComparison(*csvOut, results); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if *notesOut != "" {
		if err := writeNotes(*notesOut, results); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return 0
}

type trackRef struct{ id, title string }

func albumTracks(base, name string) (map[int]trackRef, error) {
	var a struct {
		Tracks []struct {
			Track int `json:"track"`
			Piece struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"piece"`
		} `json:"tracks"`
	}
	if err := getJSON(base+"/api/v1/albums/"+url.PathEscape(name), &a); err != nil {
		return nil, fmt.Errorf("album %q: %w", name, err)
	}
	out := map[int]trackRef{}
	for i, t := range a.Tracks {
		n := t.Track
		if n == 0 {
			n = i + 1
		}
		out[n] = trackRef{t.Piece.ID, t.Piece.Title}
	}
	return out, nil
}

// comparePairs compares the pairs of files listed in a file (see -pairs).
func comparePairs(list string, tol float64, even bool) ([]cmpResult, error) {
	b, err := os.ReadFile(list)
	if err != nil {
		return nil, err
	}
	var out []cmpResult
	for i, line := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			return nil, fmt.Errorf("%s line %d: want TRACK<tab>REFERENCE<tab>TEST", list, i+1)
		}
		n, err := strconv.Atoi(strings.TrimSpace(f[0]))
		if err != nil {
			return nil, fmt.Errorf("%s line %d: track %q", list, i+1, f[0])
		}
		ref, err := localPerf(f[1])
		if err != nil {
			return nil, err
		}
		test, err := localPerf(f[2])
		if err != nil {
			return nil, err
		}
		r := comparePerfs(ref, test, tol, even)
		r.Track, r.Title = n, filepath.Base(f[2])
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no pairs", list)
	}
	return out, nil
}

// localPerf reads an SE file, or a transcription's notes made into SE as
// sepianod audio makes them (foundToSE), as the editor's view of it.
func localPerf(path string) (perfDoc, error) {
	var perf *se.Performance
	if strings.HasSuffix(path, ".notes.json") {
		found, err := readFound(path)
		if err != nil {
			return perfDoc{}, fmt.Errorf("%s: %w", path, err)
		}
		if perf, err = se.FromFound(found, se.Curves["disklavier"], time.Second, ""); err != nil {
			return perfDoc{}, fmt.Errorf("%s: %w", path, err)
		}
	} else {
		var err error
		if perf, err = se.Load(path); err != nil {
			return perfDoc{}, err
		}
	}
	d := edit.FromPerformance(perf)
	doc := perfDoc{TickHz: se.TicksPerSecond, End: d.End, DamperPeriod: se.DamperPeriod}
	for _, n := range d.Notes {
		doc.Notes = append(doc.Notes, [4]uint32{uint32(n.Key), n.On, n.Off, uint32(n.Vel)})
	}
	for _, v := range d.Damper {
		doc.Damper = append(doc.Damper, int(v))
	}
	return doc, nil
}

func fetchPerf(base, id string) (perfDoc, error) {
	var p perfDoc
	err := getJSON(base+"/api/v1/pieces/"+id+"/performance", &p)
	return p, err
}

func getJSON(u string, v any) error {
	c := http.Client{Timeout: 60 * time.Second}
	resp, err := c.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s", u, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func sortedKeys(m map[int]trackRef) []int {
	var k []int
	for n := range m {
		k = append(k, n)
	}
	sort.Ints(k)
	return k
}

func cmpNotesOf(p perfDoc) []cmpNote {
	hz := float64(p.TickHz)
	if hz == 0 {
		hz = 800
	}
	out := make([]cmpNote, 0, len(p.Notes))
	for _, n := range p.Notes {
		v := int(n[3])
		if v == 0 || v >= 640 { // silent presses
			continue
		}
		on, off := float64(n[1])/hz, float64(n[2])/hz
		out = append(out, cmpNote{key: int(n[0]), on: on, off: off, vel: v, matched: -1, duration: off - on})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].on < out[j].on })
	return out
}

// comparePerfs lines b up with a (a shift, then a shift and a scale fitted
// to the notes matched) and matches their notes. With even, b's loudness is
// evened out first (piano.EvenVelocities).
func comparePerfs(pa, pb perfDoc, tol float64, even bool) cmpResult {
	a, b := cmpNotesOf(pa), cmpNotesOf(pb)
	if even {
		ns := make([]piano.EvenNote, len(b))
		for i, n := range b {
			ns[i] = piano.EvenNote{At: n.on, Key: n.key, Vel: uint16(n.vel)}
		}
		for i, v := range piano.EvenVelocities(ns, piano.EvenStrength) {
			b[i].vel = int(v)
		}
	}
	r := cmpResult{Ref: len(a), Test: len(b), Scale: 1}
	if len(a) == 0 || len(b) == 0 {
		return r
	}
	// The shift: the most common onset difference between notes of the
	// same key, in 10 ms bins.
	byKey := map[int][]float64{}
	for _, n := range b {
		byKey[n.key] = append(byKey[n.key], n.on)
	}
	hist := map[int]int{}
	for _, n := range a {
		for _, t := range byKey[n.key] {
			if d := t - n.on; math.Abs(d) < 30 {
				hist[int(math.Round(d*100))]++
			}
		}
	}
	// The strongest peaks (three neighbouring bins together, so a peak
	// and not a lucky bin), at least 0.3 s apart; each is tried, and the
	// one matching the most notes wins. Music that repeats itself gives
	// several peaks; of two nearly as good, the smaller shift.
	type peak struct {
		k, n int
	}
	var peaks []peak
	for k, c := range hist {
		peaks = append(peaks, peak{k, c + hist[k-1] + hist[k+1]})
	}
	sort.Slice(peaks, func(i, j int) bool {
		if peaks[i].n != peaks[j].n {
			return peaks[i].n > peaks[j].n
		}
		return abs(peaks[i].k) < abs(peaks[j].k)
	})
	var tries []int
	for _, p := range peaks {
		far := true
		for _, k := range tries {
			if abs(p.k-k) < 30 {
				far = false
				break
			}
		}
		if far {
			tries = append(tries, p.k)
		}
		if len(tries) == 5 {
			break
		}
	}
	shift, scale := 0.0, 1.0
	bestN := -1
	for _, k := range tries {
		s := float64(k) / 100
		match(a, b, s, 1, 0.15)
		n := 0
		for _, x := range a {
			if x.matched >= 0 {
				n++
			}
		}
		if n > bestN*102/100 || (n*102/100 >= bestN && math.Abs(s) < math.Abs(shift)) {
			if n > bestN {
				bestN = n
			}
			shift = s
		}
	}
	// Match loosely, fit the line, then match at the tolerance.
	for _, w := range []float64{0.15, 0.08, tol} {
		match(a, b, shift, scale, w)
		var xs, ys []float64
		for _, n := range a {
			if n.matched >= 0 {
				xs = append(xs, n.on)
				ys = append(ys, b[n.matched].on)
			}
		}
		if len(xs) > 10 {
			scale, shift = fitLine(xs, ys)
		}
	}
	match(a, b, shift, scale, tol)
	r.Shift, r.Scale = shift, scale

	var onsetErr, relErr []float64
	var la, lb []float64
	var ratios []float64
	for _, n := range a {
		if n.matched < 0 {
			continue
		}
		m := b[n.matched]
		r.Matched++
		onsetErr = append(onsetErr, 1000*math.Abs(m.on-(n.on*scale+shift)))
		relErr = append(relErr, 1000*math.Abs(m.off-(n.off*scale+shift)))
		la = append(la, math.Log(float64(n.vel)))
		lb = append(lb, math.Log(float64(m.vel)))
		ratios = append(ratios, float64(m.vel)/float64(n.vel))
		r.velPairs = append(r.velPairs, [2]int{n.vel, m.vel})
	}
	if r.Matched > 0 {
		r.Precision = float64(r.Matched) / float64(len(b))
		r.Recall = float64(r.Matched) / float64(len(a))
		r.F1 = 2 * r.Precision * r.Recall / (r.Precision + r.Recall)
		r.OnsetMedMs, r.OnsetP90 = quantile(onsetErr, 0.5), quantile(onsetErr, 0.9)
		r.ReleaseMedMs = quantile(relErr, 0.5)
		r.VelCorr = correlation(la, lb)
		r.VelRatio = quantile(ratios, 0.5)
	}
	// Octave slips: an extra note 12 keys from a missed one, at its time.
	for _, m := range b {
		if m.matched >= 0 {
			continue
		}
		for _, n := range a {
			if n.matched < 0 && (n.key == m.key+12 || n.key == m.key-12) && math.Abs(m.on-(n.on*scale+shift)) <= tol {
				r.Octave++
				break
			}
		}
	}
	r.PedalRef, r.PedalTest, r.PedalAgree = pedalAgreement(pa, pb, shift, scale)
	r.PedalFound, r.PedalPressMs, r.PedalReleaseMs, r.PedalAbsMs, r.PedalExtra = pedalChanges(pa, pb, shift, scale)
	r.ref, r.test = a, b
	// How much loudness jumps from note to note, each side's matched notes.
	var ja, jb piano.JitterSurvey
	var na, nb []piano.EvenNote
	for _, n := range a {
		if n.matched >= 0 {
			na = append(na, piano.EvenNote{At: n.on, Key: n.key, Vel: uint16(n.vel)})
			m := b[n.matched]
			nb = append(nb, piano.EvenNote{At: m.on, Key: m.key, Vel: uint16(m.vel)})
		}
	}
	ja.AddNotes(na)
	jb.AddNotes(nb)
	r.JitterRef, r.JitterTest = ja.Median(), jb.Median()
	return r
}

// writeNotes writes each test note (key, onset and length in seconds, SE
// velocity) with the velocity of the reference note it matched, if any:
// the material for studying how the test's loudness differs.
func writeNotes(file string, rs []cmpResult) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	w.Write([]string{"track", "key", "on", "dur", "vel", "ref_vel", "ref_index", "ref_on"})
	for _, r := range rs {
		for _, n := range r.test {
			ref, refI, refOn := "", "", ""
			if n.matched >= 0 {
				ref = strconv.Itoa(r.ref[n.matched].vel)
				refI = strconv.Itoa(n.matched)
				refOn = strconv.FormatFloat(r.ref[n.matched].on, 'f', 4, 64)
			}
			w.Write([]string{strconv.Itoa(r.Track), strconv.Itoa(n.key), strconv.FormatFloat(n.on, 'f', 4, 64),
				strconv.FormatFloat(n.duration, 'f', 4, 64), strconv.Itoa(n.vel), ref, refI, refOn})
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// match pairs each reference note with the nearest unmatched test note of
// the same key within w seconds of where the line puts it.
func match(a, b []cmpNote, shift, scale, w float64) {
	for i := range a {
		a[i].matched = -1
	}
	for i := range b {
		b[i].matched = -1
	}
	byKey := map[int][]int{}
	for i, n := range b {
		byKey[n.key] = append(byKey[n.key], i)
	}
	// The closest pairs first, so a near note is not taken by a far one.
	type cand struct {
		i, j int
		d    float64
	}
	var cs []cand
	for i, n := range a {
		want := n.on*scale + shift
		for _, j := range byKey[n.key] {
			if d := math.Abs(b[j].on - want); d <= w {
				cs = append(cs, cand{i, j, d})
			}
		}
	}
	sort.Slice(cs, func(x, y int) bool { return cs[x].d < cs[y].d })
	for _, c := range cs {
		if a[c.i].matched < 0 && b[c.j].matched < 0 {
			a[c.i].matched, b[c.j].matched = c.j, c.i
		}
	}
}

func fitLine(xs, ys []float64) (slope, intercept float64) {
	var mx, my float64
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx /= float64(len(xs))
	my /= float64(len(ys))
	var sxy, sxx float64
	for i := range xs {
		sxy += (xs[i] - mx) * (ys[i] - my)
		sxx += (xs[i] - mx) * (xs[i] - mx)
	}
	if sxx == 0 {
		return 1, my - mx
	}
	slope = sxy / sxx
	return slope, my - slope*mx
}

func quantile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c[min(len(c)-1, int(q*float64(len(c))))]
}

func correlation(a, b []float64) float64 {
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

// pedalAgreement compares the dampers over the reference's span, every
// 10 ms: down is past the light rest (96 or more of 255).
func pedalAgreement(pa, pb perfDoc, shift, scale float64) (refDown, testDown, agree float64) {
	at := func(p perfDoc, t float64) bool {
		per := float64(p.DamperPeriod)
		if per == 0 {
			per = 8
		}
		hz := float64(p.TickHz)
		if hz == 0 {
			hz = 800
		}
		i := int(t * hz / per)
		return i >= 0 && i < len(p.Damper) && p.Damper[i] >= 96
	}
	notes := cmpNotesOf(pa)
	if len(notes) == 0 {
		return
	}
	start, end := notes[0].on, notes[len(notes)-1].off
	var n, ra, tb, ag float64
	for t := start; t <= end; t += 0.01 {
		x, y := at(pa, t), at(pb, t*scale+shift)
		n++
		if x {
			ra++
		}
		if y {
			tb++
		}
		if x == y {
			ag++
		}
	}
	if n == 0 {
		return
	}
	return ra / n, tb / n, ag / n
}

func printComparison(rs []cmpResult) {
	fmt.Println("track  ref notes  test notes  found  invented  F1    onset ms (median, 90%)  release ms  loudness r  test/ref  octave slips  pedal down ref/test  agree  shift s  title")
	var tot cmpResult
	var on, rel, corr, jr, jt, pf, pp, pr, pa, px, pg []float64
	for _, r := range rs {
		fmt.Printf("%5d  %9d  %10d  %4.0f%%  %7.0f%%  %.2f  %9.0f %9.0f  %10.0f  %10.2f  %8.2f  %12d  %8.0f%% /%4.0f%%  %4.0f%%  %7.2f  %s\n",
			r.Track, r.Ref, r.Test, 100*r.Recall, 100*(1-r.Precision), r.F1, r.OnsetMedMs, r.OnsetP90, r.ReleaseMedMs,
			r.VelCorr, r.VelRatio, r.Octave, 100*r.PedalRef, 100*r.PedalTest, 100*r.PedalAgree, r.Shift, r.Title)
		tot.Ref += r.Ref
		tot.Test += r.Test
		tot.Matched += r.Matched
		tot.Octave += r.Octave
		on = append(on, r.OnsetMedMs)
		rel = append(rel, r.ReleaseMedMs)
		corr = append(corr, r.VelCorr)
		jr = append(jr, r.JitterRef)
		jt = append(jt, r.JitterTest)
		if r.PedalFound > 0 {
			pf = append(pf, r.PedalFound)
			pp = append(pp, r.PedalPressMs)
			pr = append(pr, r.PedalReleaseMs)
			pa = append(pa, r.PedalAbsMs)
			px = append(px, r.PedalExtra)
			pg = append(pg, r.PedalAgree)
		}
		tot.velPairs = append(tot.velPairs, r.velPairs...)
	}
	p := float64(tot.Matched) / float64(tot.Test)
	rc := float64(tot.Matched) / float64(tot.Ref)
	fmt.Printf("\nAll %d tracks: %d reference notes, %d in the test; %.1f%% found, %.1f%% of the test's notes invented, F1 %.3f; octave slips %d.\n",
		len(rs), tot.Ref, tot.Test, 100*rc, 100*(1-p), 2*p*rc/(p+rc), tot.Octave)
	fmt.Printf("Median per track: onset error %.0f ms, release error %.0f ms, loudness correlation %.3f;\n"+
		"loudness jumps from note to note by %.1f%% in the reference, %.1f%% in the test.\n",
		quantile(on, 0.5), quantile(rel, 0.5), quantile(corr, 0.5), 100*quantile(jr, 0.5), 100*quantile(jt, 0.5))
	if len(pf) > 0 {
		fmt.Printf("Damper changes (median per track): %.0f%% of the reference's found within 300 ms; presses %+.0f ms, releases %+.0f ms (above 0: late); %.0f ms off typically.\n",
			100*quantile(pf, 0.5), quantile(pp, 0.5), quantile(pr, 0.5), quantile(pa, 0.5))
		fmt.Printf("  %.0f%% of the test's damper changes have none near in the reference; damper up or down alike %.0f%% of the time.\n",
			100*quantile(px, 0.5), 100*quantile(pg, 0.5))
	}
	// The loudness of matched notes, the test's against the reference's, by
	// the reference's percentiles: what a curve from the one to the other
	// would be.
	if len(tot.velPairs) > 20 {
		sort.Slice(tot.velPairs, func(i, j int) bool { return tot.velPairs[i][0] < tot.velPairs[j][0] })
		var refV, testV []float64
		for _, vp := range tot.velPairs {
			refV = append(refV, float64(vp[0]))
			testV = append(testV, float64(vp[1]))
		}
		fmt.Println("Loudness (SE velocity, smaller is louder), matched notes:")
		fmt.Println("  percentile   reference   test")
		for _, q := range []float64{0.01, 0.1, 0.25, 0.5, 0.75, 0.9, 0.99} {
			fmt.Printf("  %9.0f%%  %10.0f  %5.0f\n", 100*q, quantile(refV, q), quantile(testV, q))
		}
	}
}

func writeComparison(file string, rs []cmpResult) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"track", "title", "ref_notes", "test_notes", "matched", "precision", "recall", "f1", "onset_med_ms", "onset_p90_ms",
		"release_med_ms", "velocity_corr", "velocity_ratio", "octave_slips", "pedal_ref", "pedal_test", "pedal_agree", "shift_s", "scale"})
	f3 := func(x float64) string { return strconv.FormatFloat(x, 'f', 3, 64) }
	for _, r := range rs {
		w.Write([]string{strconv.Itoa(r.Track), r.Title, strconv.Itoa(r.Ref), strconv.Itoa(r.Test), strconv.Itoa(r.Matched),
			f3(r.Precision), f3(r.Recall), f3(r.F1), f3(r.OnsetMedMs), f3(r.OnsetP90), f3(r.ReleaseMedMs), f3(r.VelCorr), f3(r.VelRatio),
			strconv.Itoa(r.Octave), f3(r.PedalRef), f3(r.PedalTest), f3(r.PedalAgree), f3(r.Shift), strconv.FormatFloat(r.Scale, 'f', 5, 64)})
	}
	return nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// pedalChanges measures when the test's damper changes against the
// reference's: each time the reference's damper passes the middle (128 of
// 255, where the dampers leave or meet the strings), going down (a press)
// or up (a release), the test's nearest pass the same way within 300 ms,
// on the reference's timeline. It returns the share found and, in ms, the
// median offset of presses and of releases (above 0: the test is late)
// and the median size of the offsets; and extra, the share of the test's
// changes with no reference change the same way within 300 ms.
func pedalChanges(pa, pb perfDoc, shift, scale float64) (found, pressMs, releaseMs, absMs, extra float64) {
	cross := func(p perfDoc) (downs, ups []float64) {
		per := float64(p.DamperPeriod)
		if per == 0 {
			per = 8
		}
		hz := float64(p.TickHz)
		if hz == 0 {
			hz = 800
		}
		dt := per / hz
		for i := 1; i < len(p.Damper); i++ {
			a, b := float64(p.Damper[i-1]), float64(p.Damper[i])
			if (a < 128) == (b < 128) {
				continue
			}
			t := (float64(i-1) + (128-a)/(b-a)) * dt
			if b >= 128 {
				downs = append(downs, t)
			} else {
				ups = append(ups, t)
			}
		}
		return
	}
	rd, ru := cross(pa)
	td, tu := cross(pb)
	var press, release, abs []float64
	n := 0
	match := func(refs, tests []float64, out *[]float64) {
		for _, r := range refs {
			n++
			best, bd := 0.0, 1e9
			for _, t := range tests {
				d := (t-shift)/scale - r
				if math.Abs(d) < bd {
					best, bd = d, math.Abs(d)
				}
			}
			if bd <= 0.3 {
				*out = append(*out, 1000*best)
				abs = append(abs, 1000*bd)
			}
		}
	}
	match(rd, td, &press)
	match(ru, tu, &release)
	if n == 0 {
		return 0, 0, 0, 0, 0
	}
	// The test's changes with nothing near in the reference.
	lone, tn := 0, 0
	for _, x := range []struct{ tests, refs []float64 }{{td, rd}, {tu, ru}} {
		for _, t := range x.tests {
			tn++
			near := false
			for _, r := range x.refs {
				if math.Abs((t-shift)/scale-r) <= 0.3 {
					near = true
					break
				}
			}
			if !near {
				lone++
			}
		}
	}
	if tn > 0 {
		extra = float64(lone) / float64(tn)
	}
	return float64(len(press)+len(release)) / float64(n), quantile(press, 0.5), quantile(release, 0.5), quantile(abs, 0.5), extra
}
