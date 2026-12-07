package api

import (
	"encoding/json"
	"math/rand/v2"
	"net/url"
	"testing"
	"time"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
	"sepiano/sim"
)

// tone is a note of made-up music, in ms.
type tone struct {
	on, off int64
	key     uint8
}

// tune makes up music: chords of a low and a high note, a beat of 200 to
// 500 ms apart.
func tune(seed uint64, chords int) []tone {
	rng := rand.New(rand.NewPCG(seed, seed+1))
	var out []tone
	t := int64(0)
	for range chords {
		beat := int64(200 + rng.IntN(300))
		out = append(out, tone{t, t + beat, uint8(48 + rng.IntN(12))}, tone{t, t + beat, uint8(64 + rng.IntN(12))})
		t += beat
	}
	return out
}

// played plays ts from at (ms), tempo times as slow.
func played(ts []tone, at int64, tempo float64) []tone {
	out := make([]tone, len(ts))
	for i, x := range ts {
		out[i] = tone{at + int64(tempo*float64(x.on)), at + int64(tempo*float64(x.off)), x.key}
	}
	return out
}

func uploadTones(e *env, name string, ts []tone, endMs int64) string {
	e.t.Helper()
	ms := func(t int64) uint32 { return uint32(t * se.TicksPerSecond / 1000) }
	kb := &se.KB{Format: 0x0F, Model: 0x11, End: ms(endMs)}
	for _, x := range ts {
		kb.Events = append(kb.Events, se.Event{Tick: ms(x.on), Key: x.key, On: true, Vel: 300}, se.Event{Tick: ms(x.off), Key: x.key})
	}
	perf := &se.Performance{KB: kb,
		Damper: &se.Pedal{Samples: make([]byte, kb.End/se.DamperPeriod+1)},
		Soft:   &se.Pedal{Samples: make([]byte, kb.End/se.SoftPeriod+1)}}
	k, lp, sp, err := perf.Encode()
	if err != nil {
		e.t.Fatal(err)
	}
	r := e.upload(map[string][]byte{name + ".kb": k, name + ".lp": lp, name + ".sp": sp})
	if len(r.Added) != 1 {
		e.t.Fatalf("upload %s: %+v", name, r)
	}
	return r.Added[0].ID
}

// A recording of a whole set holds a piece; the piece alone is in the
// library too: where it starts and ends is found, and that stretch plays
// alone, asking first while the piano plays.
func TestInsideAPI(t *testing.T) {
	e := newEnv(t)
	plays := make(chan *se.KB, 4)
	e.in.Played = func(kb *se.KB) { plays <- kb }
	a, b, c := tune(1, 50), tune(2, 70), tune(3, 50)
	pa := played(a, 1000, 1)
	at := pa[len(pa)-1].off + 3000
	pb := played(b, at, 1.15) // the set's pianist plays it more slowly
	at = pb[len(pb)-1].off + 3000
	pc := played(c, at, 1)
	end := pc[len(pc)-1].off + 2000
	set := uploadTones(e, "set", append(append(append([]tone{}, pa...), pb...), pc...), end)
	// Another recording of the set, without that piece.
	pc2 := played(c, pa[len(pa)-1].off+3000, 1)
	set2 := uploadTones(e, "set2", append(append([]tone{}, pa...), pc2...), pc2[len(pc2)-1].off+2000)
	alone := uploadTones(e, "alone", played(b, 1000, 1), b[len(b)-1].off+2000)
	// A recording whose title names the piece, but far too short to hold
	// it (an excerpt, as MAESTRO cuts some recitals).
	ps := played(c[:8], 1000, 1)
	short := uploadTones(e, "short", ps, ps[len(ps)-1].off+1000)
	for id, title := range map[string]string{set: "24 Preludes, Op. 28", set2: "Preludes, Op. 28", alone: "Prelude in D-flat major, Op. 28 No. 15",
		short: "Two Preludes from Op. 28, Nos. 15 and 24"} {
		if code, body := e.do("PATCH", "/api/v1/pieces/"+id, map[string]any{"composer": "Chopin", "title": title}); code != 200 {
			t.Fatalf("patch: %d %s", code, body)
		}
	}
	const work = "chopin|op28.15"
	path := func(id string) string { return "/api/v1/pieces/" + id + "/inside/" + url.PathEscape(work) }

	code, body := e.do("GET", "/api/v1/pieces/"+set+"/inside", nil)
	var list struct {
		Works []struct {
			ID string `json:"id"`
		} `json:"works"`
	}
	json.Unmarshal(body, &list)
	if code != 200 || len(list.Works) != 1 || list.Works[0].ID != work {
		t.Fatalf("the set's works: %d %s", code, body)
	}
	code, body = e.do("GET", path(set), nil)
	var in insideReply
	json.Unmarshal(body, &in)
	if code != 200 {
		t.Fatalf("inside: %d %s", code, body)
	}
	if d := in.StartMs - pb[0].on; d < -5 || d > 5 || in.EndMs < pb[len(pb)-1].on || in.EndMs > pb[len(pb)-1].off+100 ||
		in.Confidence < 0.9 || in.ReferenceID != alone || in.WorkID != work {
		t.Fatalf("inside: %+v; the piece is at %d-%d ms", in, pb[0].on, pb[len(pb)-1].off)
	}
	for _, c := range []struct {
		what, path string
	}{
		{"the piece itself", path(alone)},
		{"a recording without it", path(set2)},
		{"no such piece", "/api/v1/pieces/nosuch/inside/" + url.PathEscape(work)},
		{"no such work", "/api/v1/pieces/" + set + "/inside/chopin%7Cop28.99"},
	} {
		if code, body := e.do("GET", c.path, nil); code != 404 {
			t.Errorf("%s: %d %s", c.what, code, body)
		}
	}
	// Why, for the app to say: not in the recording; or nothing to
	// compare with (the piece alone hidden).
	reason := func(path string) string {
		_, body := e.do("GET", path, nil)
		var r struct{ Reason string }
		json.Unmarshal(body, &r)
		return r.Reason
	}
	if got := reason(path(set2)); got != "not_found" {
		t.Errorf("a recording without it: reason %q", got)
	}
	if got := reason(path(short)); got != "not_found" {
		t.Errorf("a recording too short to hold it: reason %q", got)
	}
	e.do("PATCH", "/api/v1/pieces/"+alone, map[string]any{"hidden": true})
	if got := reason(path(set)); got != "no_reference" {
		t.Errorf("nothing to compare with: reason %q", got)
	}
	e.do("PATCH", "/api/v1/pieces/"+alone, map[string]any{"hidden": false})

	// Play that stretch: a second of lead-in, the piece's notes only, a
	// second to ring off.
	if code, body := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": set, "from_ms": in.StartMs, "to_ms": in.EndMs}); code != 202 {
		t.Fatalf("play the stretch: %d %s", code, body)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && len(s.Tracks) == 1 && s.Tracks[0].FromMs == in.StartMs-1000
	})
	select {
	case kb := <-plays:
		notes := 0
		for _, ev := range kb.Events {
			if ev.On && !ev.Filler() {
				notes++
			}
		}
		if notes != len(pb) {
			t.Errorf("played %d notes, the piece has %d", notes, len(pb))
		}
		if d := se.TickDuration(kb.End).Milliseconds() - (in.EndMs - in.StartMs); d < 1900 || d > 2100 {
			t.Errorf("played %d ms for a stretch of %d ms", se.TickDuration(kb.End).Milliseconds(), in.EndMs-in.StartMs)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the piano read nothing")
	}
	// Nothing takes over without asking.
	if code, body := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": set, "from_ms": in.StartMs}); code != 409 {
		t.Errorf("play while playing: %d %s", code, body)
	}
	// Up next keeps the stretch.
	code, body = e.do("POST", "/api/v1/queue", map[string]any{"piece": set, "from_ms": in.StartMs, "to_ms": in.EndMs, "title": "Prelude No. 15"})
	var q struct {
		Items []upNextItem `json:"items"`
	}
	json.Unmarshal(body, &q)
	if code != 200 || len(q.Items) != 1 || q.Items[0].FromMs != in.StartMs || q.Items[0].ToMs != in.EndMs || q.Items[0].Title != "Prelude No. 15" {
		t.Errorf("up next: %d %s", code, body)
	}
	for _, bad := range []map[string]any{
		{"pieces": []string{set}, "from_ms": 5000, "interrupt": true},
		{"piece": set, "from_ms": 9000, "to_ms": 8000, "interrupt": true},
		{"piece": set, "from_ms": end + 1000, "interrupt": true},
		{"piece": set, "from_ms": -1, "interrupt": true},
	} {
		if code, body := e.do("POST", "/api/v1/deck/play", bad); code != 400 {
			t.Errorf("play %v: %d %s", bad, code, body)
		}
	}
}

func TestPlayRange(t *testing.T) {
	kb := &se.KB{End: 20 * se.TicksPerSecond}
	for s := uint32(1); s < 19; s++ {
		kb.Events = append(kb.Events, se.Event{Tick: s * se.TicksPerSecond, Key: 60, On: true, Vel: 300}, se.Event{Tick: s*se.TicksPerSecond + 600, Key: 60})
	}
	damper := &se.Pedal{Samples: make([]byte, kb.End/se.DamperPeriod+1)}
	for i := range damper.Samples {
		damper.Samples[i] = 200 // down throughout
	}
	perf := &se.Performance{KB: kb, Damper: damper, Soft: &se.Pedal{Samples: make([]byte, kb.End/se.SoftPeriod+1)}}
	part, err := playRange(perf, 5000, 9500)
	if err != nil {
		t.Fatal(err)
	}
	var ons []uint32
	for _, ev := range part.KB.Events {
		if ev.On {
			ons = append(ons, ev.Tick)
		}
	}
	// The notes at 5, 6, 7, 8 and 9 s, a second in; the damper let up
	// gently after the cut, not at once.
	if len(ons) != 5 || ons[0] != se.TicksPerSecond {
		t.Errorf("notes at %v", ons)
	}
	cut := int((9500-5000)*se.TicksPerSecond/1000+se.TicksPerSecond) / se.DamperPeriod
	if s := part.Damper.Samples; s[cut] < 100 || s[len(s)-1] != 0 {
		t.Errorf("damper at the cut %d, at the end %d", s[cut], s[len(s)-1])
	}
	// From the beginning: no lead-in.
	part, _ = playRange(perf, 0, 3500)
	if ev := part.KB.Events[0]; ev.Tick != se.TicksPerSecond || len(part.KB.Events) != 6 {
		t.Errorf("from 0 to 3.5 s: %v", part.KB.Events)
	}
}

// "Play only" a part of a recording: the track carries the part (its name
// and where it lies), a seek stays inside it and plays on only to its end,
// and the history records the part, apart from the whole recording.
func TestPlayPart(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(30 * se.TicksPerSecond).Encode()
	p, _, err := e.lib.AddSet("set", kb, lp, sp, library.OriginUpload, "24 Preludes")
	if err != nil {
		t.Fatal(err)
	}
	part := func(s deck.Status) *deck.Part {
		if tr := s.Track(); tr != nil {
			return tr.Part
		}
		return nil
	}
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": p.ID, "from_ms": 10000, "to_ms": 20000, "title": "Raindrop"}); code != 202 {
		t.Fatalf("play the part: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		pt := part(s)
		return s.State == "playing" && pt != nil && pt.Title == "Raindrop" && pt.FromMs == 10000 && pt.ToMs == 20000 && s.Tracks[0].FromMs == 9000
	})
	for _, at := range []int64{5000, 20000, 25000} {
		if code, b := e.do("POST", "/api/v1/deck/seek", map[string]any{"piece": p.ID, "position_ms": at}); code != 400 {
			t.Errorf("seek to %d, outside the part: %d %s", at, code, b)
		}
	}
	if code, b := e.do("POST", "/api/v1/deck/seek", map[string]any{"piece": p.ID, "position_ms": 15000}); code != 202 {
		t.Fatalf("seek inside the part: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		pt := part(s)
		return s.State == "playing" && pt != nil && pt.Title == "Raindrop" && pt.FromMs == 10000 && s.Tracks[0].FromMs == 14000
	})
	// A second of lead-in, 5 s to the part's end, a second to ring off (and
	// a gentle pedal release): not on to the recording's end.
	if d := e.status().Tracks[0].DurationMs; d < 6500 || d > 7500+int64(piano.EndingRelease*1000)+200 {
		t.Errorf("after the seek the track lasts %d ms", d)
	}
	// Under a second into the part: from its start.
	if code, b := e.do("POST", "/api/v1/deck/seek", map[string]any{"piece": p.ID, "position_ms": 10400}); code != 202 {
		t.Fatalf("seek to the part's start: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && part(s) != nil && s.Tracks[0].FromMs == 9000 })

	// The whole recording, then: two entries, the part named as such.
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": p.ID, "interrupt": true}); code != 202 {
		t.Fatalf("play the whole: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && part(s) == nil && s.Piece != nil && s.Piece.ID == p.ID
	})
	var h struct {
		Entries []historyEntry `json:"entries"`
	}
	for range 50 {
		_, b := e.do("GET", "/api/v1/history", nil)
		json.Unmarshal(b, &h)
		if len(h.Entries) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(h.Entries) != 2 || h.Entries[0].Part != nil || h.Entries[1].Part == nil || h.Entries[1].Part.Title != "Raindrop" ||
		h.Entries[1].Part.FromMs != 10000 || h.Entries[1].Title != "24 Preludes" {
		t.Fatalf("history: %+v", h.Entries)
	}

	// Up next keeps the part's name for Now Playing.
	if code, b := e.do("POST", "/api/v1/queue", map[string]any{"piece": p.ID, "from_ms": 10000, "to_ms": 20000, "title": "Raindrop"}); code != 200 {
		t.Fatalf("queue the part: %d %s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/queue/0/play?interrupt=1", nil); code != 202 {
		t.Fatalf("play it from up next: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		pt := part(s)
		return s.State == "playing" && pt != nil && pt.Title == "Raindrop"
	})
}
