package align

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"sepiano/se"
)

// Real performances: MAESTRO v3's whole sets and single pieces of the same
// works (MAESTRO_ZIP=…/maestro-v3.0.0-midi.zip; never committed). The test
// skips without it.

type maestro struct {
	zr    *zip.ReadCloser
	mu    sync.Mutex
	cache map[string]*Piece
}

func openMaestro(t *testing.T) *maestro {
	path := os.Getenv("MAESTRO_ZIP")
	if path == "" {
		t.Skip("MAESTRO_ZIP not set")
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { zr.Close() })
	return &maestro{zr: zr, cache: map[string]*Piece{}}
}

func (m *maestro) piece(t *testing.T, name string) *Piece {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.cache[name]; p != nil {
		return p
	}
	for _, f := range m.zr.File {
		if strings.HasSuffix(f.Name, "/"+name) {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(r)
			r.Close()
			if err != nil {
				t.Fatal(err)
			}
			perf, err := se.FromMIDI(data, se.Curves["disklavier"], time.Second, "")
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			p := FromPerformance(perf)
			m.cache[name] = p
			return p
		}
	}
	t.Fatalf("%s not in the zip", name)
	return nil
}

// The sets, and pieces played alone. num orders a set's pieces; in says
// whether the set holds it (-1: not known beforehand).
type mSet struct{ label, file string }
type mRef struct {
	label, file string
	num         int
}
type mCase struct {
	set  mSet
	refs []mRef
	in   []int // for each ref: 1 held, 0 not, -1 not known
}

var (
	op28a = mSet{"Chopin, 24 Preludes Op. 28 (2004)", "2004/MIDI-Unprocessed_XP_06_R1_2004_01_ORIG_MID--AUDIO_06_R1_2004_01_Track01_wav.midi"}
	op28b = mSet{"Chopin, Preludes Op. 28 (2009)", "2009/MIDI-Unprocessed_17_R1_2009_04_ORIG_MID--AUDIO_17_R1_2009_17_R1_2009_04_WAV.midi"}
	op25a = mSet{"Chopin, 12 Etudes Op. 25 (2004, part 1)", "2004/MIDI-Unprocessed_SMF_05_R1_2004_01_ORIG_MID--AUDIO_05_R1_2004_02_Track02_wav.midi"}
	op25b = mSet{"Chopin, 12 Etudes Op. 25 (2004, part 2)", "2004/MIDI-Unprocessed_SMF_05_R1_2004_01_ORIG_MID--AUDIO_05_R1_2004_03_Track03_wav.midi"}
	op25c = mSet{"Chopin, Complete Etudes Op. 25 (2004 b, part 1)", "2004/MIDI-Unprocessed_SMF_17_R1_2004_04_ORIG_MID--AUDIO_17_R1_2004_09_Track09_wav.midi"}
	op25d = mSet{"Chopin, Complete Etudes Op. 25 (2004 b, part 2)", "2004/MIDI-Unprocessed_SMF_17_R1_2004_04_ORIG_MID--AUDIO_17_R1_2004_11_Track11_wav.midi"}
	op25e = mSet{"Chopin, Etudes Op. 25 Nos. 1-5 (2013)", "2013/ORIG-MIDI_01_7_8_13_Group__MID--AUDIO_03_R2_2013_wav--1.midi"}
	mm16  = mSet{"Rachmaninoff, Moments musicaux Op. 16 (2006)", "2006/MIDI-Unprocessed_22_R1_2006_01-04_ORIG_MID--AUDIO_22_R1_2006_04_Track04_wav.midi"}
	op23  = mSet{"Rachmaninoff, Preludes Op. 23 Nos. 2, 4, 5 (2018)", "2018/MIDI-Unprocessed_Recital17-19_MID--AUDIO_19_R1_2018_wav--6.midi"}
	s141  = mSet{"Liszt, Paganini Etudes S. 141 (2018)", "2018/MIDI-Unprocessed_Recital1-3_MID--AUDIO_01_R1_2018_wav--3.midi"}
	op118 = mSet{"Brahms, Six Pieces Op. 118 (2013)", "2013/ORIG-MIDI_03_7_10_13_Group_MID--AUDIO_17_R3_2013_wav--3.midi"}
	op33  = mSet{"Rachmaninoff, Etudes-tableaux Op. 33 (2018)", "2018/MIDI-Unprocessed_Recital5-7_MID--AUDIO_05_R1_2018_wav--3.midi"}
	op90  = mSet{"Schubert, Impromptus Op. 90 (2018)", "2018/MIDI-Unprocessed_Recital12_MID--AUDIO_12_R1_2018_wav--3.midi"}

	p15 = mRef{"Prelude Op. 28 No. 15 (2011)", "2011/MIDI-Unprocessed_11_R1_2011_MID--AUDIO_R1-D4_10_Track10_wav.midi", 15}
	p24 = mRef{"Prelude Op. 28 No. 24 (2011)", "2011/MIDI-Unprocessed_11_R1_2011_MID--AUDIO_R1-D4_11_Track11_wav.midi", 24}

	e1  = mRef{"Etude Op. 25 No. 1 (2013)", "2013/ORIG-MIDI_03_7_6_13_Group__MID--AUDIO_10_R1_2013_wav--3.midi", 1}
	e5  = mRef{"Etude Op. 25 No. 5 (2008)", "2008/MIDI-Unprocessed_09_R2_2008_01-05_ORIG_MID--AUDIO_09_R2_2008_wav--2.midi", 5}
	e6  = mRef{"Etude Op. 25 No. 6 (2013)", "2013/ORIG-MIDI_01_7_6_13_Group__MID--AUDIO_03_R1_2013_wav--3.midi", 6}
	e10 = mRef{"Etude Op. 25 No. 10 (2013)", "2013/ORIG-MIDI_02_7_7_13_Group__MID--AUDIO_18_R1_2013_wav--5.midi", 10}
	e11 = mRef{"Etude Op. 25 No. 11 (2015)", "2015/MIDI-Unprocessed_R1_D1-1-8_mid--AUDIO-from_mp3_08_R1_2015_wav--3.midi", 11}
	e12 = mRef{"Etude Op. 25 No. 12 (2015)", "2015/MIDI-Unprocessed_R1_D1-1-8_mid--AUDIO-from_mp3_04_R1_2015_wav--4.midi", 12}
	e8  = mRef{"Etude Op. 10 No. 8 (2015)", "2015/MIDI-Unprocessed_R1_D1-9-12_mid--AUDIO-from_mp3_09_R1_2015_wav--3.midi", 0}

	mm1  = mRef{"Moment musical Op. 16 No. 1 (2011)", "2011/MIDI-Unprocessed_17_R3_2011_MID--AUDIO_R3-D6_03_Track03_wav.midi", 1}
	mm2  = mRef{"Moment musical Op. 16 No. 2 (2011)", "2011/MIDI-Unprocessed_17_R3_2011_MID--AUDIO_R3-D6_04_Track04_wav.midi", 2}
	mm3  = mRef{"Moment musical Op. 16 No. 3 (2011)", "2011/MIDI-Unprocessed_17_R3_2011_MID--AUDIO_R3-D6_05_Track05_wav.midi", 3}
	mm4  = mRef{"Moment musical Op. 16 No. 4 (2011)", "2011/MIDI-Unprocessed_17_R3_2011_MID--AUDIO_R3-D6_06_Track06_wav.midi", 4}
	mm5  = mRef{"Moment musical Op. 16 No. 5 (2011)", "2011/MIDI-Unprocessed_17_R3_2011_MID--AUDIO_R3-D6_07_Track07_wav.midi", 5}
	mm6  = mRef{"Moment musical Op. 16 No. 6 (2011)", "2011/MIDI-Unprocessed_17_R3_2011_MID--AUDIO_R3-D6_08_Track08_wav.midi", 6}
	mm3b = mRef{"Moment musical Op. 16 No. 3 (2018)", "2018/MIDI-Unprocessed_Recital1-3_MID--AUDIO_03_R1_2018_wav--4.midi", 3}
	mm4b = mRef{"Moment musical Op. 16 No. 4 (2004)", "2004/MIDI-Unprocessed_XP_08_R1_2004_04-06_ORIG_MID--AUDIO_08_R1_2004_05_Track05_wav--2.midi", 4}
	mm5b = mRef{"Moment musical Op. 16 No. 5 (2013)", "2013/ORIG-MIDI_01_7_6_13_Group__MID--AUDIO_02_R1_2013_wav--4.midi", 5}

	r2  = mRef{"Prelude Op. 23 No. 2 (2004)", "2004/MIDI-Unprocessed_XP_08_R1_2004_04-06_ORIG_MID--AUDIO_08_R1_2004_04_Track04_wav.midi", 2}
	r4  = mRef{"Prelude Op. 23 No. 4 (2015)", "2015/MIDI-Unprocessed_R1_D1-9-12_mid--AUDIO-from_mp3_11_R1_2015_wav--4.midi", 4}
	r4b = mRef{"Prelude Op. 23 No. 4 (2006)", "2006/MIDI-Unprocessed_12_R1_2006_01-08_ORIG_MID--AUDIO_12_R1_2006_05_Track05_wav.midi", 4}
	r6  = mRef{"Prelude Op. 23 No. 6 (2008)", "2008/MIDI-Unprocessed_12_R3_2008_01-04_ORIG_MID--AUDIO_12_R3_2008_wav--3.midi", 6}

	camp = mRef{"Paganini Etude No. 3 La campanella (2017)", "2017/MIDI-Unprocessed_046_PIANO046_MID--AUDIO-split_07-06-17_Piano-e_2-02_wav--3.midi", 3}
	b6   = mRef{"Intermezzo Op. 118 No. 6 (2008)", "2008/MIDI-Unprocessed_11_R1_2008_01-04_ORIG_MID--AUDIO_11_R1_2008_wav--3.midi", 6}
	et3  = mRef{"Etude-tableau Op. 33 No. 3 (2004)", "2004/MIDI-Unprocessed_SMF_02_R1_2004_01-05_ORIG_MID--AUDIO_02_R1_2004_06_Track06_wav.midi", 3}

	i1 = mRef{"Impromptu Op. 90 No. 1 (2013)", "2013/ORIG-MIDI_01_7_8_13_Group__MID--AUDIO_04_R2_2013_wav--1.midi", 1}
	i2 = mRef{"Impromptu Op. 90 No. 2 (2013)", "2013/ORIG-MIDI_01_7_8_13_Group__MID--AUDIO_03_R2_2013_wav--2.midi", 2}
	i3 = mRef{"Impromptu Op. 90 No. 3 (2013)", "2013/ORIG-MIDI_03_7_8_13_Group__MID--AUDIO_17_R2_2013_wav--2.midi", 3}
)

// Which of Op. 25's études each part of the 2004 recordings holds, and which
// impromptus the 2018 "Impromptus Op. 90" holds, MAESTRO does not say; their
// lengths agree with what was found (part 1: Nos. 1 to 10, 23:31; part 2:
// Nos. 11 and 12, 5:29; the other's parts Nos. 1 to 9 and 10 to 12; Op. 90
// Nos. 2 and 3, 10:47).
var maestroCases = []mCase{
	{op28a, []mRef{p15, p24, e1, e12}, []int{1, 1, 0, 0}},
	{op28b, []mRef{p15, p24, e11, r2}, []int{1, 1, 0, 0}},
	{op25a, []mRef{e1, e5, e6, e10, e11, e12, e8, p15}, []int{1, 1, 1, 1, 0, 0, 0, 0}},
	{op25b, []mRef{e1, e5, e6, e10, e11, e12, e8}, []int{0, 0, 0, 0, 1, 1, 0}},
	{op25c, []mRef{e1, e5, e6, e10, e11, e12, e8}, []int{1, 1, 1, 0, 0, 0, 0}},
	{op25d, []mRef{e1, e5, e6, e10, e11, e12, e8}, []int{0, 0, 0, 1, 1, 1, 0}},
	{op25e, []mRef{e1, e5, e6, e10, e11, e12}, []int{1, 1, 0, 0, 0, 0}},
	{mm16, []mRef{mm1, mm2, mm3, mm4, mm5, mm6, mm3b, mm4b, mm5b, r2}, []int{1, 1, 1, 1, 1, 1, 1, 1, 1, 0}},
	{op23, []mRef{r2, r4, r4b, r6, mm4}, []int{1, 1, 1, 0, 0}},
	{s141, []mRef{camp, et3}, []int{1, 0}},
	{op118, []mRef{b6, i3}, []int{1, 0}},
	{op33, []mRef{et3, b6}, []int{1, 0}},
	{op90, []mRef{i1, i2, i3}, []int{0, 1, 1}},
}

// gaps is the time from the set's note before m to its first, and from its
// last to the set's next (to the set's end, if none).
func gaps(set *Piece, m Match) (before, after int32) {
	before, after = m.StartMs, set.End-m.LastMs
	for _, n := range set.Notes {
		if n.On < m.StartMs {
			before = m.StartMs - n.On
		} else if n.On > m.LastMs {
			after = n.On - m.LastMs
			break
		}
	}
	return before, after
}

func fmtMs(ms int32) string {
	s := (ms + 500) / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// Each piece is found in the sets that hold it and in no other; what is
// found is about as long as the piece alone, starts and ends in a silence
// (the gap between two pieces of the set), and a set's pieces come in the
// order of their numbers; two performances of one piece put it in the same
// place.
func TestMaestro(t *testing.T) {
	m := openMaestro(t)
	var slowest time.Duration
	var held, found, absent, offered int
	var lowest, highest float64 = 1, 0
	for _, c := range maestroCases {
		set := m.piece(t, c.set.file)
		t.Logf("%s: %s, %d notes", c.set.label, fmtMs(set.End), len(set.Notes))
		type place struct {
			ref mRef
			m   Match
		}
		var in []place
		for i, r := range c.refs {
			ref := m.piece(t, r.file)
			t0 := time.Now()
			got, ok := Find(set, ref)
			took := time.Since(t0)
			slowest = max(slowest, took)
			refDur := lastOnset(ref.Notes) - ref.Notes[0].On
			before, after := gaps(set, got)
			t.Logf("  %-44s %v  %s-%s (%s; alone %s)  conf %.2f (recall %.2f, precision %.2f)  silence %.1f s before, %.1f s after  %v",
				r.label, ok, fmtMs(got.StartMs), fmtMs(got.EndMs), fmtMs(got.LastMs-got.StartMs), fmtMs(refDur),
				got.Confidence, got.Recall, got.Precision, float64(before)/1000, float64(after)/1000, took.Round(time.Millisecond))
			switch {
			case c.in[i] == 1 && !ok:
				t.Errorf("%s: %s not found", c.set.label, r.label)
			case c.in[i] == 0 && ok:
				t.Errorf("%s: %s found, but the set does not hold it", c.set.label, r.label)
			}
			if c.in[i] == 1 {
				held++
				lowest = min(lowest, got.Confidence)
			} else {
				absent++
				highest = max(highest, got.Confidence)
			}
			if ok {
				if c.in[i] == 1 {
					found++
				} else {
					offered++
				}
				ratio := float64(got.LastMs-got.StartMs) / float64(refDur)
				if ratio < 0.6 || ratio > 1.6 {
					t.Errorf("%s: %s is %s long, alone %s", c.set.label, r.label, fmtMs(got.LastMs-got.StartMs), fmtMs(refDur))
				}
				if before < 1000 || after < 1000 {
					t.Errorf("%s: %s is not between silences (%d ms before, %d ms after)", c.set.label, r.label, before, after)
				}
				in = append(in, place{r, got})
			}
		}
		// In order of their numbers, one after another; one number in one place.
		sort.SliceStable(in, func(a, b int) bool { return in[a].ref.num < in[b].ref.num })
		for i := 1; i < len(in); i++ {
			a, b := in[i-1], in[i]
			if a.ref.num == b.ref.num {
				if d := a.m.StartMs - b.m.StartMs; d < -2000 || d > 2000 {
					t.Errorf("%s: %s at %s, %s at %s", c.set.label, a.ref.label, fmtMs(a.m.StartMs), b.ref.label, fmtMs(b.m.StartMs))
				}
				continue
			}
			if b.m.StartMs < a.m.LastMs {
				t.Errorf("%s: %s starts at %s, before %s ends at %s", c.set.label, b.ref.label, fmtMs(b.m.StartMs), a.ref.label, fmtMs(a.m.LastMs))
			}
		}
	}
	t.Logf("held: %d of %d found (lowest confidence %.2f); not held: %d of %d offered (highest confidence %.2f); slowest %v",
		found, held, lowest, offered, absent, highest, slowest)
}
