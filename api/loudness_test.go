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
