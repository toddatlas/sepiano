package api

import (
	"encoding/json"
	"fmt"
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
