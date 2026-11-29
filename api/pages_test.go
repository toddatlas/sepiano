package api

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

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
