package api

import (
	"encoding/json"
	"testing"
	"time"

	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
	"sepiano/sim"
)

// A converted piece plays through its collection's loudness map and the
// guard; a native piece is never touched (docs/LIBRARIES.md, "The loudness
// map").
func TestLoudnessMapAtPlayback(t *testing.T) {
	e := newEnv(t)
	played := make(chan *se.KB, 4)
	e.in.Played = func(kb *se.KB) { played <- kb }

	vels := []uint16{12, 20, 27, 50, 98, 200, 338, 98, 98, 98}
	add := func(name string, origin, grade, collection string) string {
		perf := sim.Phrase(6 * se.TicksPerSecond)
		i := 0
		for j := range perf.KB.Events {
			if ev := &perf.KB.Events[j]; ev.On && !ev.Filler() {
				ev.Vel = vels[i%len(vels)]
				i++
			}
		}
		kb, lp, sp, _ := perf.Encode()
		p, _, err := e.lib.AddSet(name, kb, lp, sp, origin, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.lib.Update(p.ID, library.Patch{Grade: &grade, Collection: &collection}); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	midi := add("converted", library.OriginMIDI, library.GradePerformance, "Test MIDI")

	// Measured on request (the watcher waits for a quiet library otherwise).
	if code, b := e.do("POST", "/api/v1/loudness/measure?collection=Test%20MIDI", nil); code != 202 {
		t.Fatalf("measure: %d %s", code, b)
	}
	var view struct {
		On          bool
		Collections []loudnessView
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, b := e.do("GET", "/api/v1/loudness", nil)
		json.Unmarshal(b, &view)
		if len(view.Collections) == 1 && view.Collections[0].Measured != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not measured: %s", b)
		}
		time.Sleep(50 * time.Millisecond)
	}
	c := view.Collections[0]
	// So few notes that the loudest 1% are all at 12: it takes the softer
	// target, 43 (the top 1%).
	if !c.On || c.Anchors.Loudest != 12 || c.Anchors.Top1 != 12 || c.Anchors.Median != 98 || c.Map[0] != [2]int{12, 43} {
		t.Fatalf("collection: %+v", c)
	}

	play := func(id string) *se.KB {
		t.Helper()
		if code, b := e.do("POST", "/api/v1/deck/play", map[string]string{"piece": id}); code != 202 {
			t.Fatalf("play: %d %s", code, b)
		}
		var kb *se.KB
		select {
		case kb = <-played:
		case <-time.After(10 * time.Second):
			t.Fatal("nothing played")
		}
		e.do("POST", "/api/v1/deck/stop", nil)
		e.waitState("idle")
		return kb
	}
	velsOf := func(kb *se.KB) map[uint16]bool {
		out := map[uint16]bool{}
		for _, ev := range kb.Events {
			if ev.On && !ev.Filler() {
				out[ev.Vel] = true
			}
		}
		return out
	}

	// Mapped: 12 → 43, 98 (its median) → 91; nothing louder than 24.
	got := velsOf(play(midi))
	if !got[43] || !got[91] || got[12] || got[98] {
		t.Fatalf("mapped velocities: %v", got)
	}
	for v := range got {
		if v < piano.ConvertedLoudest {
			t.Fatalf("a note at %d", v)
		}
	}

	// The map off: the guard alone. 12 and 20 → 24; the rest as recorded.
	if code, b := e.do("PUT", "/api/v1/loudness", map[string]any{"collections": map[string]any{"Test MIDI": map[string]bool{"on": false}}}); code != 200 {
		t.Fatalf("switch off: %d %s", code, b)
	}
	got = velsOf(play(midi))
	if !got[24] || got[12] || got[20] || !got[27] || !got[98] || !got[338] {
		t.Fatalf("guarded velocities: %v", got)
	}

	// A native piece: as recorded, loud notes included.
	native := add("native", library.OriginUpload, library.GradeNative, "")
	got = velsOf(play(native))
	if !got[12] || !got[98] {
		t.Fatalf("native velocities: %v", got)
	}
}

// A converted piece's pedals reach the piano through the pedal map: a
// damper drawn in steps at part-lifted depths rests where the Zenph files'
// does, and each pedal change lifts the dampers to the strings. Switched
// off, and for a native piece, the pedals play as recorded
// (docs/LIBRARIES.md, "Pedal depth").
func TestPedalMapAtPlayback(t *testing.T) {
	e := newEnv(t)
	type pedals struct{ damper, soft *se.Pedal }
	played := make(chan pedals, 4)
	e.in.PlayedPedals = func(d, s *se.Pedal) { played <- pedals{d, s} }

	add := func(name, origin, grade, collection string) string {
		perf := sim.Phrase(20 * se.TicksPerSecond)
		n := int(perf.KB.End/se.DamperPeriod) + 1
		var d []byte
		for len(d) < n-1 { // steps of 0.6 to 1.4 s at 120 to 160, a 10 ms drop between
			depth := byte(120 + 10*(len(d)/100%5))
			for range 60 + 20*(len(d)/100%5) {
				d = append(d, depth)
			}
			d = append(d, 0)
		}
		perf.Damper = &se.Pedal{Samples: d[:n]}
		kb, lp, sp, err := perf.Encode()
		if err != nil {
			t.Fatal(err)
		}
		p, _, err := e.lib.AddSet(name, kb, lp, sp, origin, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.lib.Update(p.ID, library.Patch{Grade: &grade, Collection: &collection}); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	play := func(id string) piano.PedalStats {
		t.Helper()
		if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": id, "interrupt": true}); code != 202 {
			t.Fatalf("play: %d %s", code, b)
		}
		var got pedals
		select {
		case got = <-played:
		case <-time.After(10 * time.Second):
			t.Fatal("nothing played")
		}
		e.do("POST", "/api/v1/deck/stop", nil)
		e.waitState("idle")
		return piano.MeasurePedal(got.damper, 10)
	}
	midi := add("transcribed", library.OriginMIDI, library.GradeTranscribed, "Test transcriptions")

	st := play(midi)
	if st.DownRest() < piano.DamperTarget-12 || st.HalfShare() > 0.05 || st.ShortLifts > 0 {
		t.Fatalf("mapped: rests at %d, %.0f%% part lifted, %d of %d lifts short", st.DownRest(), st.HalfShare()*100, st.ShortLifts, st.Lifts)
	}
	if st.Lifts < 15 {
		t.Fatalf("mapped: only %d lifts reach the strings", st.Lifts)
	}

	// Measured with the loudness: as recorded, and as mapped.
	if code, b := e.do("POST", "/api/v1/loudness/measure?collection=Test%20transcriptions", nil); code != 202 {
		t.Fatalf("measure: %d %s", code, b)
	}
	var view struct {
		PedalsOn    bool `json:"pedals_on"`
		Collections []loudnessView
		Zenph       piano.PedalSummary `json:"zenph_pedals"`
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, b := e.do("GET", "/api/v1/loudness", nil)
		json.Unmarshal(b, &view)
		if len(view.Collections) == 1 && view.Collections[0].Pedals != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pedals not measured: %s", b)
		}
		time.Sleep(50 * time.Millisecond)
	}
	c := view.Collections[0]
	if !view.PedalsOn || !c.PedalsOn || c.Pedals.Damper.Rest > 160 || c.Pedals.Damper.ShortLifts < 0.9 ||
		c.Pedals.DamperMapped.Rest < piano.DamperTarget-12 || view.Zenph.Damper.Rest != 248 {
		t.Fatalf("view: %+v %+v", c, view.Zenph)
	}

	// Off for the collection: as recorded (the speed limit keeps the
	// dampers off the strings at each 10 ms drop).
	if code, b := e.do("PUT", "/api/v1/loudness", map[string]any{"collections": map[string]any{"Test transcriptions": map[string]bool{"pedals_on": false}}}); code != 200 {
		t.Fatalf("switch off: %d %s", code, b)
	}
	if st := play(midi); st.DownRest() > 165 || st.Lifts > 0 {
		t.Fatalf("off: rests at %d, %d lifts", st.DownRest(), st.Lifts)
	}
	e.do("PUT", "/api/v1/loudness", map[string]any{"collections": map[string]any{"Test transcriptions": map[string]bool{"pedals_on": true}}})

	// Off for all, then a native piece with the same pedal: as recorded.
	if code, _ := e.do("PUT", "/api/v1/loudness", map[string]any{"pedals_on": false}); code != 200 {
		t.Fatal("all off")
	}
	if st := play(midi); st.DownRest() > 165 {
		t.Fatalf("all off: rests at %d", st.DownRest())
	}
	e.do("PUT", "/api/v1/loudness", map[string]any{"pedals_on": true})
	native := add("native", library.OriginUpload, library.GradeNative, "")
	if st := play(native); st.DownRest() > 165 {
		t.Fatalf("native: rests at %d", st.DownRest())
	}
}

// A native SE file's pedals reach the piano exactly as recorded, even a
// pedal down at the first sample and jumps faster than any limit (the
// owner, 2026-12-07: Wayne Stahnke's files are not to be changed); the same
// pedal in converted MIDI starts from rest and moves in ramps. A point
// chosen in a native file starts its pedals from rest: that start is the
// app's, not the file's.
func TestNativePedalsAsRecorded(t *testing.T) {
	e := newEnv(t)
	type pedals struct{ damper, soft *se.Pedal }
	played := make(chan pedals, 4)
	e.in.PlayedPedals = func(d, s *se.Pedal) { played <- pedals{d, s} }

	perf := sim.Phrase(20 * se.TicksPerSecond)
	n := int(perf.KB.End/se.DamperPeriod) + 1
	damper := make([]byte, n)
	for i := range damper {
		if i < 300 || i >= 600 && i < 900 {
			damper[i] = 255 // down from the first sample; up and down in one sample
		}
	}
	perf.Damper = &se.Pedal{Samples: damper}
	kb, lp, sp, err := perf.Encode()
	if err != nil {
		t.Fatal(err)
	}
	add := func(name, grade string) string {
		p, _, err := e.lib.AddSet(name, kb, lp, sp, library.OriginUpload, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.lib.Update(p.ID, library.Patch{Grade: &grade}); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	play := func(req map[string]any) []byte {
		t.Helper()
		req["interrupt"] = true
		if code, b := e.do("POST", "/api/v1/deck/play", req); code != 202 {
			t.Fatalf("play: %d %s", code, b)
		}
		var got pedals
		select {
		case got = <-played:
		case <-time.After(10 * time.Second):
			t.Fatal("nothing played")
		}
		e.do("POST", "/api/v1/deck/stop", nil)
		e.waitState("idle")
		return got.damper.Samples
	}
	native := add("native", library.GradeNative)
	if got := play(map[string]any{"piece": native}); string(got[:len(damper)]) != string(damper) {
		t.Errorf("a native file's damper changed: starts %v, at 300 %v", got[:4], got[298:304])
	}
	// The same pedal as converted MIDI: ramps.
	conv := add("converted", library.GradePerformance)
	if got := play(map[string]any{"piece": conv}); got[0] > piano.OnOffPedalStep || got[300] == 0 || got[299] == 255 {
		t.Errorf("a converted damper: starts %v, at 300 %v", got[:4], got[298:304])
	}
	// From 5 s into the native file, its pedal held down there: from rest.
	if got := play(map[string]any{"piece": native, "from_ms": 5000}); got[0] > piano.OnOffPedalStep {
		t.Errorf("played from a point: the damper starts at %d", got[0])
	}
}

// A piece transcribed by Transkun on the owner's PC plays with its soft
// pedal dropped (piano/transkun.go), unless switched off; another
// transcription (a dataset's) keeps its soft pedal.
func TestTranskunFixAtPlayback(t *testing.T) {
	e := newEnv(t)
	played := make(chan *se.Pedal, 4)
	e.in.PlayedPedals = func(d, s *se.Pedal) { played <- s }
	add := func(name, notes string, seconds uint32) string {
		perf := sim.Phrase(seconds * se.TicksPerSecond) // different files: the library keeps one copy of the same
		n := int(perf.KB.End/se.SoftPeriod) + 1
		s := make([]byte, n)
		for i := 100; i < 300 && i < n; i++ {
			s[i] = 255
		}
		perf.Soft = &se.Pedal{Samples: s}
		kb, lp, sp, err := perf.Encode()
		if err != nil {
			t.Fatal(err)
		}
		p, _, err := e.lib.AddSet(name, kb, lp, sp, library.OriginMIDI, name)
		if err != nil {
			t.Fatal(err)
		}
		grade := library.GradeTranscribed
		if _, err := e.lib.Update(p.ID, library.Patch{Grade: &grade, Notes: &notes}); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	softDown := func(id string) int {
		t.Helper()
		if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": id, "interrupt": true}); code != 202 {
			t.Fatalf("play: %d %s", code, b)
		}
		var s *se.Pedal
		select {
		case s = <-played:
		case <-time.After(10 * time.Second):
			t.Fatal("nothing played")
		}
		e.do("POST", "/api/v1/deck/stop", nil)
		e.waitState("idle")
		n := 0
		for _, x := range s.Samples {
			if x >= 128 {
				n++
			}
		}
		return n
	}
	ours := add("ours", "Transcribed by Transkun on this PC from 01 - Liebesleid.wav (2026-12-08), straight to SE: no MIDI.", 10)
	other := add("dataset", "GiantMIDI-Piano: transcribed from a YouTube recording.", 11)
	if n := softDown(ours); n != 0 {
		t.Fatalf("Transkun's soft pedal played: %d samples down", n)
	}
	if n := softDown(other); n < 150 {
		t.Fatalf("a dataset's soft pedal dropped: %d samples down", n)
	}
	var view struct {
		Audio audioView `json:"audio"`
	}
	_, b := e.do("GET", "/api/v1/loudness", nil)
	json.Unmarshal(b, &view)
	if !view.Audio.Soft || !view.Audio.Treble || !view.Audio.Damper || view.Audio.Pieces != 1 {
		t.Fatalf("view: %s", b)
	}
	if code, b := e.do("PUT", "/api/v1/loudness", map[string]any{"audio": map[string]bool{"soft": false}}); code != 200 {
		t.Fatalf("switch off: %d %s", code, b)
	}
	if n := softDown(ours); n < 150 {
		t.Fatalf("switched off, the soft pedal still dropped: %d samples down", n)
	}
}
