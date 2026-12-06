package api

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/se"
	"sepiano/sim"
)

// Next pressed three times quickly: the choice moves at once, the piece
// plays on, and the piano takes only the track chosen, once the presses
// stop. Stop drops a waiting choice.
func TestSkipSettles(t *testing.T) {
	e := newEnv(t)
	album := "Five"
	var ids []string
	for i := range 5 {
		kb, lp, sp, _ := sim.Phrase(uint32((200 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("s%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("S %d", i))
		if err != nil {
			t.Fatal(err)
		}
		title, track := fmt.Sprintf("Track %d", i+1), i+1
		if _, err := e.lib.Update(p.ID, library.Patch{Album: &album, Title: &title, Track: &track}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"album": album}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[0] })

	// Count the loads from here.
	ev, unsub := e.deck.Subscribe()
	defer unsub()
	loads := make(chan struct{}, 10)
	go func() {
		was := ""
		for x := range ev {
			if st, ok := x.Data.(deck.Status); ok && x.Type == "status" {
				if st.State == deck.Loading && was != string(deck.Loading) {
					loads <- struct{}{}
				}
				was = string(st.State)
			}
		}
	}()

	var reply struct{ Skip *skipView }
	for i := range 3 {
		code, b := e.do("POST", "/api/v1/deck/next", nil)
		if code != 202 || json.Unmarshal(b, &reply) != nil || reply.Skip == nil || reply.Skip.Track != i+2 || reply.Skip.Of != 5 || reply.Skip.Title != fmt.Sprintf("Track %d", i+2) {
			t.Fatalf("next %d: %d %s", i+1, code, b)
		}
	}
	if st := e.status(); st.Piece == nil || st.Piece.ID != ids[0] || st.State != deck.Playing {
		t.Fatalf("the first track should play on while choosing: %+v", st)
	}
	if _, b := e.do("GET", "/api/v1/queue", nil); !strings.Contains(string(b), `"track":4`) {
		t.Fatalf("queue shows no waiting choice: %s", b)
	}
	// Previous moves it back one.
	if code, b := e.do("POST", "/api/v1/deck/previous", nil); code != 202 || !strings.Contains(string(b), `"track":3`) {
		t.Fatalf("previous: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[2] })
	select {
	case <-loads:
	default:
		t.Fatal("no load seen")
	}
	select {
	case <-loads:
		t.Fatal("more than one load for one choice")
	case <-time.After(300 * time.Millisecond):
	}

	// A choice dropped by Stop: nothing starts after it.
	if code, b := e.do("POST", "/api/v1/deck/next", nil); code != 202 {
		t.Fatalf("next: %d %s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/deck/stop", nil); code != 200 {
		t.Fatalf("stop: %d %s", code, b)
	}
	e.waitState("idle")
	time.Sleep(SkipSettle + 500*time.Millisecond)
	if st := e.status(); st.State != deck.Idle {
		t.Fatalf("a dropped choice started: %+v", st)
	}
}

// The history keeps each thing played once, at its latest play: a piece on
// its own once, an album once (its latest play-through, each track once).
func TestHistoryLatestOnly(t *testing.T) {
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	mins := func(n int) time.Time { return at.Add(time.Duration(n) * time.Minute) }
	es := []historyEntry{
		{ID: "a", At: mins(0), Piece: "p1"},
		{ID: "b", At: mins(20), Piece: "p2"},
		{ID: "c", At: mins(40), Piece: "t1", FromKind: "album", FromID: "G", Group: "c"},
		{ID: "d", At: mins(45), Piece: "t2", FromKind: "album", FromID: "G", Group: "c"},
		{ID: "e", At: mins(60), Piece: "p1"},
		{ID: "f", At: mins(300), Piece: "t2", FromKind: "album", FromID: "G", Group: "f"},
		{ID: "g", At: mins(305), Piece: "t3", FromKind: "album", FromID: "G", Group: "f"},
		{ID: "h", At: mins(310), Piece: "t2", FromKind: "album", FromID: "G", Group: "f"}, // Previous
		{ID: "i", At: mins(330), Piece: "t3"},                                             // alone too
	}
	var got []string
	for _, e := range latestOnly(es) {
		got = append(got, e.ID)
	}
	if want := "b e g h i"; strings.Join(got, " ") != want {
		t.Fatalf("kept %v, want %s", got, want)
	}

	// A history file with repeats loses them when read, and is saved so.
	path := t.TempDir() + "/history.json"
	b, _ := json.Marshal(es)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	h := &history{path: path}
	if n := len(h.list()); n != 5 {
		t.Fatalf("read %d entries, want 5", n)
	}
	var saved []historyEntry
	b, _ = os.ReadFile(path)
	if json.Unmarshal(b, &saved) != nil || len(saved) != 5 {
		t.Fatalf("saved: %s", b)
	}
	if got := strings.Join(h.pieces(), " "); got != "p2 p1 t2 t3" {
		t.Fatalf("pieces oldest first: %s", got)
	}

	// Playing a piece again moves it to the top.
	h2 := &history{}
	h2.add(historyEntry{At: mins(0), Piece: "x"})
	h2.add(historyEntry{At: mins(20), Piece: "y"})
	h2.add(historyEntry{At: mins(40), Piece: "x"})
	if l := h2.list(); len(l) != 2 || l[0].Piece != "x" || l[1].Piece != "y" {
		t.Fatalf("after playing x again: %+v", l)
	}
}

// A piece played from the History page or from a list carries it: Next and
// Previous move through it (the history oldest first), one piece at a time,
// and nothing follows a piece by itself.
func TestPlayFromContext(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i := range 4 {
		kb, lp, sp, _ := sim.Phrase(uint32((30 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("c%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("C %d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	playing := func(id string) func(deck.Status) bool {
		return func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == id }
	}
	// Played one by one: the history is ids[0..2], oldest first.
	for _, id := range ids[:3] {
		e.do("POST", "/api/v1/deck/play", map[string]any{"piece": id, "interrupt": true})
		waitFor(t, e, playing(id))
	}
	time.Sleep(200 * time.Millisecond)

	// The middle one, from the History page.
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[1], "interrupt": true, "context": map[string]any{"kind": "history"}}); code != 202 {
		t.Fatalf("play from history: %d %s", code, b)
	}
	waitFor(t, e, playing(ids[1]))
	st := e.status()
	if c := st.Collection; c == nil || c.Kind != "history" || !c.OneByOne || c.Start != 1 || c.Count != 3 || len(st.Tracks) != 1 {
		t.Fatalf("status: %+v %+v", st.Collection, st.Tracks)
	}
	// Previous: the piece played before it.
	if code, b := e.do("POST", "/api/v1/deck/previous", nil); code != 202 || !strings.Contains(string(b), `"track":1`) {
		t.Fatalf("previous: %d %s", code, b)
	}
	waitFor(t, e, playing(ids[0]))
	if st := e.status(); st.Collection == nil || st.Collection.Start != 0 || len(st.Tracks) != 1 {
		t.Fatalf("after previous: %+v", st.Collection)
	}
	// Next twice: the one after it, then the latest.
	e.do("POST", "/api/v1/deck/next", nil)
	if code, b := e.do("POST", "/api/v1/deck/next", nil); code != 202 || !strings.Contains(string(b), `"track":3`) {
		t.Fatalf("next: %d %s", code, b)
	}
	waitFor(t, e, playing(ids[2]))
	// The last of the history, with nothing up next: no further.
	if code, _ := e.do("POST", "/api/v1/deck/next", nil); code != 409 {
		t.Fatalf("next past the end: %d", code)
	}

	// A list from the library, in the order shown; a piece not in the
	// library is left out.
	list := map[string]any{"kind": "list", "title": "Favorites", "pieces": []string{ids[3], "gone", ids[0], ids[2]}}
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[0], "interrupt": true, "context": list}); code != 202 {
		t.Fatalf("play from a list: %d %s", code, b)
	}
	waitFor(t, e, playing(ids[0]))
	if c := e.status().Collection; c == nil || c.Kind != "list" || c.Title != "Favorites" || c.Start != 1 || c.Count != 3 {
		t.Fatalf("list: %+v", c)
	}
	if code, b := e.do("POST", "/api/v1/deck/previous", nil); code != 202 || !strings.Contains(string(b), `"title":"C 3"`) {
		t.Fatalf("previous in the list: %d %s", code, b)
	}
	waitFor(t, e, playing(ids[3]))

	// Queued with a context, a piece plays on its own.
	e.do("POST", "/api/v1/deck/stop", nil)
	e.waitState("idle")
	if code, b := e.do("POST", "/api/v1/queue", map[string]any{"piece": ids[2], "context": list}); code != 202 {
		t.Fatalf("queue: %d %s", code, b)
	}
	waitFor(t, e, playing(ids[2]))
	if c := e.status().Collection; c != nil {
		t.Fatalf("a queued piece has a collection: %+v", c)
	}
}

// A short piece from a list ends by itself and nothing follows.
func TestContextNoAutoAdvance(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i := range 2 {
		kb, lp, sp, _ := sim.Phrase(uint32((3 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("n%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("N %d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	list := map[string]any{"kind": "list", "pieces": ids}
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[0], "context": list}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" })
	if c := e.status().Collection; c == nil || !c.OneByOne {
		t.Fatalf("no list: %+v", c)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		st := e.status()
		if st.Piece != nil && st.Piece.ID == ids[1] {
			t.Fatalf("the next piece followed by itself")
		}
		if st.State == deck.Idle {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never ended: %+v", st)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
