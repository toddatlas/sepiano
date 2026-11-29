package api

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/se"
	"sepiano/sim"
)

// The library a page at a time (docs/LIBRARY-SCALE.md).
func TestPiecePagesRelatedAndValues(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i, name := range []string{
		"Rachmaninoff19280404-Rachmaninoff_PreludeOp3_2-Steinway_SED133291",
		"Rachmaninoff19280404-Rachmaninoff_PreludeOp3_2-Yamaha_CFIIIS",
		"Gould19640319-Bach_07-Inv14-BflatMaj-Steinway_SED519960-SE",
	} {
		kb, lp, sp, _ := sim.Phrase(uint32((5 + i) * se.TicksPerSecond)).Encode()
		r := e.upload(map[string][]byte{name + ".kb": kb, name + ".lp": lp, name + ".sp": sp})
		if len(r.Added) != 1 {
			t.Fatalf("upload: %+v", r)
		}
		ids = append(ids, r.Added[0].ID)
	}

	code, b := e.do("GET", "/api/v1/pieces?view=rows&sort=az&facets=1&limit=1", nil)
	var page library.Page
	if err := json.Unmarshal(b, &page); code != 200 || err != nil {
		t.Fatalf("%d %s", code, b)
	}
	if page.Total != 2 || len(page.Rows) != 1 || page.Rows[0].Piece.ID != ids[2] || len(page.Facets["instrument"]) != 3 {
		t.Fatalf("first page: %+v", page)
	}
	code, b = e.do("GET", "/api/v1/pieces?view=rows&sort=az&limit=1&offset=1", nil)
	json.Unmarshal(b, &page)
	if code != 200 || len(page.Rows) != 1 || page.Rows[0].Piece.ID != ids[0] || page.Rows[0].Count != 2 {
		t.Fatalf("second page: %+v", page)
	}
	code, b = e.do("GET", "/api/v1/pieces?view=ids&q=prelude", nil)
	var got struct{ IDs []string }
	json.Unmarshal(b, &got)
	if code != 200 || len(got.IDs) != 1 || got.IDs[0] != ids[0] {
		t.Fatalf("ids: %d %s", code, b)
	}
	for _, bad := range []string{"view=list", "view=rows&sort=up", "view=rows&limit=-1", "view=rows&offset=x"} {
		if code, _ := e.do("GET", "/api/v1/pieces?"+bad, nil); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}

	// A piece's page: its other rendering, no list needed.
	code, b = e.do("GET", "/api/v1/pieces/"+ids[1]+"?related=1", nil)
	var rel struct {
		ID      string
		Related library.Related
	}
	json.Unmarshal(b, &rel)
	if code != 200 || rel.ID != ids[1] || len(rel.Related.Renderings) != 1 || rel.Related.Renderings[0].ID != ids[0] {
		t.Fatalf("related: %d %s", code, b)
	}

	code, b = e.do("GET", "/api/v1/library/values?field=composer", nil)
	if code != 200 || string(b) != `{"values":["Bach","Rachmaninoff"]}`+"\n" {
		t.Fatalf("values: %d %s", code, b)
	}
	if code, _ := e.do("GET", "/api/v1/library/values?field=title", nil); code != 400 {
		t.Fatalf("values of a field with no list: %d", code)
	}
}

func TestAlbumsSearchedAndPaged(t *testing.T) {
	e := newEnv(t)
	for i, album := range []string{"Goldberg Variations", "Preludes", "Études"} {
		kb, lp, sp, _ := sim.Phrase(uint32((4 + i) * se.TicksPerSecond)).Encode()
		r := e.upload(map[string][]byte{"p.kb": kb, "p.lp": lp, "p.sp": sp})
		if _, err := e.lib.Update(r.Added[0].ID, library.Patch{Album: &album}); err != nil {
			t.Fatal(err)
		}
	}
	var res struct {
		Albums []library.AlbumSummary
		Total  int
	}
	_, b := e.do("GET", "/api/v1/albums", nil)
	json.Unmarshal(b, &res)
	if res.Total != 3 || len(res.Albums) != 3 {
		t.Fatalf("all: %s", b)
	}
	_, b = e.do("GET", "/api/v1/albums?q=etudes", nil)
	json.Unmarshal(b, &res)
	if res.Total != 1 || res.Albums[0].Name != "Études" {
		t.Fatalf("search: %s", b)
	}
	_, b = e.do("GET", "/api/v1/albums?limit=1&offset=1", nil)
	json.Unmarshal(b, &res)
	if res.Total != 3 || len(res.Albums) != 1 || res.Albums[0].Name != "Preludes" {
		t.Fatalf("page: %s", b)
	}
	e.do("POST", "/api/v1/favorites", map[string]any{"kind": "album", "id": "Preludes", "favorite": true})
	_, b = e.do("GET", "/api/v1/albums?favorite=1", nil)
	json.Unmarshal(b, &res)
	if res.Total != 1 || res.Albums[0].Name != "Preludes" {
		t.Fatalf("favorites: %s", b)
	}
}

// Replies are compressed for a browser that accepts it; the event stream
// is not, and still arrives at once.
func TestCompressedReplies(t *testing.T) {
	e := newEnv(t)
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/v1/status", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("status not compressed: %v", resp.Header)
	}
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(zr)
	if !strings.Contains(string(b), `"state"`) {
		t.Fatalf("%s", b)
	}
	// Not asked for: plain.
	req.Header.Set("Accept-Encoding", "gzip;q=0")
	resp2, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.Header.Get("Content-Encoding") != "" {
		t.Fatal("compressed though refused")
	}
	// The event stream.
	req, _ = http.NewRequest("GET", e.srv.URL+"/api/v1/events", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp3, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	sc := bufio.NewScanner(resp3.Body)
	sc.Scan()
	if resp3.Header.Get("Content-Encoding") != "" || sc.Text() != "event: status" {
		t.Fatalf("event stream: %v %q", resp3.Header, sc.Text())
	}
}

// A burst of changes (an import) is told once at once, then once at its end,
// not once per piece: each event makes every open app page ask again.
func TestLibraryEventsBundled(t *testing.T) {
	e := newEnv(t)
	ch, cancel := e.deck.Subscribe()
	defer cancel()
	for i := range 6 {
		kb, lp, sp, _ := sim.Phrase(uint32((3 + i) * se.TicksPerSecond)).Encode()
		e.upload(map[string][]byte{"p.kb": kb, "p.lp": lp, "p.sp": sp})
	}
	count := func(d time.Duration) (n int, last string) {
		deadline := time.After(d)
		for {
			select {
			case ev := <-ch:
				if ev.Type == "library" {
					n++
					last = ev.Data.(map[string]string)["id"]
				}
			case <-deadline:
				return
			}
		}
	}
	if n, _ := count(time.Second); n != 1 {
		t.Fatalf("%d events at once, want 1", n)
	}
	if n, id := count(3 * time.Second); n != 1 || id != "" {
		t.Fatalf("%d events at the end (id %q), want 1 naming no piece", n, id)
	}
}

// Nothing takes over the piano without asking: while a piece plays, playing
// a piece, an album, an Up next item or an editor preview is refused unless
// it says interrupt; one preview may replace another.
func TestNoTakeoverWithoutAsking(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i := range 3 {
		// Five minutes each: the simulator plays ten times as fast here.
		kb, lp, sp, _ := sim.Phrase(uint32((300 + i) * se.TicksPerSecond)).Encode()
		r := e.upload(map[string][]byte{"t.kb": kb, "t.lp": lp, "t.sp": sp})
		ids = append(ids, r.Added[0].ID)
	}
	album := "Two"
	for i, id := range ids[1:] {
		title := fmt.Sprintf("Track %d", i+1) // pieces of one title are one track
		if _, err := e.lib.Update(id, library.Patch{Album: &album, Title: &title}); err != nil {
			t.Fatal(err)
		}
	}
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[0]}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	e.waitState("playing")
	refused := func(what string, code int, b []byte) {
		t.Helper()
		if code != 409 || !strings.Contains(string(b), `"playing":true`) {
			t.Fatalf("%s while playing: %d %s", what, code, b)
		}
	}
	code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[1]})
	refused("a piece", code, b)
	code, b = e.do("POST", "/api/v1/deck/play", map[string]any{"album": album, "start": 1})
	refused("a track of an album", code, b)
	e.do("POST", "/api/v1/queue", map[string]any{"piece": ids[2]})
	code, b = e.do("POST", "/api/v1/queue/0/play?kind=piece&id="+ids[2], nil)
	refused("an Up next item", code, b)
	code, b = e.do("POST", "/api/v1/pieces/"+ids[1]+"/preview", map[string]any{"from": 0})
	refused("a preview", code, b)
	code, b = e.do("POST", "/api/v1/piano/audition", map[string]any{"note": 60})
	refused("test notes", code, b)

	// "Play next" on an album's second track queues the album from there.
	code, b = e.do("POST", "/api/v1/queue?next=1", map[string]any{"album": album, "start": 1})
	var q struct{ Items []upNextItem }
	if code != 200 || json.Unmarshal(b, &q) != nil || len(q.Items) != 2 || q.Items[0].Start != 1 ||
		q.Items[0].Title != album || q.Items[0].Detail != "From track 2, “Track 2” · 1 track" {
		t.Fatalf("an album's track queued: %d %s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/queue?next=1", map[string]any{"album": album, "start": 2}); code != 400 {
		t.Fatalf("a track the album lacks: %d %s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/queue/0/play?interrupt=1&kind=album&id="+album, nil); code != 202 {
		t.Fatalf("the queued track played now: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[2] })
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[0], "interrupt": true}); code != 202 {
		t.Fatalf("back to the first piece: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[0] })
	if st := e.status(); st.Piece == nil || st.Piece.ID != ids[0] {
		t.Fatalf("the piece playing changed: %+v", st.Piece)
	}

	// "Play now": the album takes over.
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"album": album, "interrupt": true}); code != 202 {
		t.Fatalf("play now: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[1] })

	// A preview, asked for; then another replaces it without asking.
	if code, b := e.do("POST", "/api/v1/pieces/"+ids[0]+"/preview", map[string]any{"from": 0, "interrupt": true}); code != 202 {
		t.Fatalf("preview: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && s.Piece != nil && s.Piece.Performer == PreviewPerformer
	})
	if code, b := e.do("POST", "/api/v1/pieces/"+ids[0]+"/preview", map[string]any{"from": 8000}); code != 202 {
		t.Fatalf("a preview over a preview: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && s.Piece != nil && s.Piece.Performer == PreviewPerformer
	})
	// Test notes over a preview are asked about too; then they replace
	// each other without asking.
	code, b = e.do("POST", "/api/v1/piano/audition", map[string]any{"note": 60})
	refused("test notes over a preview", code, b)
	if code, b := e.do("POST", "/api/v1/piano/audition", map[string]any{"note": 60, "interrupt": true}); code != 202 {
		t.Fatalf("test notes, asked for: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && s.Piece != nil && s.Piece.Performer == VoicingPerformer
	})
	if code, b := e.do("POST", "/api/v1/piano/audition", map[string]any{"note": 62}); code != 202 {
		t.Fatalf("test notes over test notes: %d %s", code, b)
	}
}
