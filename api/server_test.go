package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"sepiano/deck"
	"sepiano/host"
	"sepiano/library"
	"sepiano/lut"
	"sepiano/piano"
	"sepiano/se"
	"sepiano/sim"
)

type env struct {
	t     *testing.T
	srv   *httptest.Server
	lib   *library.Library
	in    *sim.Instrument
	store *piano.Store
	deck  *deck.Deck
}

func newEnv(t *testing.T) *env {
	data := t.TempDir()
	var s *Server // made below; the deck calls it once a recording is saved
	lib, err := library.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	in := sim.New()
	in.Baud, in.Speed = 1_000_000, 10
	progs := &Programs{Dir: filepath.Join(data, "programs"), Fallback: map[string]*host.Program{
		"play": sim.PlayerProgram(), "record": sim.RecorderProgram(), "getlut": sim.RetrieverProgram()}}
	for name, prog := range SimulatedTools() {
		progs.Fallback[name] = prog
	}
	d := deck.New(deck.Config{
		Connect: func(ctx context.Context, o host.ConnectOptions) (*host.Conn, error) {
			p, err := in.Dial()
			if err != nil {
				return nil, err
			}
			return host.ConnectOn(ctx, p, in.Baud, o)
		},
		Simulated:  true,
		Player:     func() (*host.Program, error) { return progs.Load("play") },
		Recorder:   func() (*host.Program, error) { return progs.Load("record") },
		StagingDir: t.TempDir(),
		OnRecorded: func(dir, name, title string) (string, string, error) { return s.SaveRecording(dir, name, title) },
		RetryMin:   100 * time.Millisecond, RetryMax: 200 * time.Millisecond,
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	// The folders as sepianod lays them out (cmd/sepianod), so a backup holds them.
	s = &Server{Deck: d, Lib: lib, Programs: progs, Sim: in, Version: "test", PlayDir: filepath.Join(data, "play"), DataDir: data, Piano: &piano.Store{Dir: filepath.Join(data, "eeprom")}, Voicing: &piano.VoicingStore{Path: filepath.Join(data, "voicing.json")}, Corrections: &piano.CorrectionsStore{Path: filepath.Join(data, "corrections.json")}, Fits: &piano.FitStore{Path: filepath.Join(data, "fits.json")}, Loudness: &piano.LoudnessStore{Path: filepath.Join(data, "loudness.json")},
		UI: fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Piano</title>")}}}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); cancel(); <-done })
	e := &env{t: t, srv: srv, lib: lib, in: in, store: s.Piano, deck: d}
	e.waitState("idle")
	return e
}

func (e *env) do(method, path string, body any) (int, []byte) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func (e *env) status() deck.Status {
	_, b := e.do("GET", "/api/v1/status", nil)
	var st deck.Status
	json.Unmarshal(b, &st)
	return st
}

func (e *env) waitState(s string) deck.Status {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := e.status()
		if string(st.State) == s {
			return st
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("state %s, want %s", st.State, s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (e *env) upload(files map[string][]byte) library.Result {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, data := range files {
		w, _ := mw.CreateFormFile("file", name)
		w.Write(data)
	}
	mw.Close()
	resp, err := http.Post(e.srv.URL+"/api/v1/pieces", mw.FormDataContentType(), &buf)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var r library.Result
	json.NewDecoder(resp.Body).Decode(&r)
	if resp.StatusCode != 200 {
		e.t.Fatalf("upload: %d", resp.StatusCode)
	}
	return r
}

func TestEndToEnd(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(60 * se.TicksPerSecond).Encode()
	name := "03-Simulator20261122-Sepiano_Test-Steinway_SED133291"
	r := e.upload(map[string][]byte{name + ".kb": kb, name + ".lp": lp, name + ".sp": sp})
	if len(r.Added) != 1 {
		t.Fatalf("upload: %+v", r)
	}
	id := r.Added[0].ID

	code, b := e.do("GET", "/api/v1/pieces?q=sepiano", nil)
	if code != 200 || !strings.Contains(string(b), id) {
		t.Fatalf("list: %d %s", code, b)
	}

	// The event stream starts with a status.
	resp, err := http.Get(e.srv.URL + "/api/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Scan()
	if sc.Text() != "event: status" || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("first SSE line %q", sc.Text())
	}
	resp.Body.Close()

	if code, b := e.do("POST", "/api/v1/deck/play", map[string]string{"piece": id}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	e.waitState("playing")
	if code, _ := e.do("DELETE", "/api/v1/pieces/"+id, nil); code != 409 {
		t.Fatalf("delete while playing: %d", code)
	}
	if code, b := e.do("POST", "/api/v1/deck/level", map[string]int{"delta": -1}); code != 200 || !strings.Contains(string(b), `"level":-1`) {
		t.Fatalf("level: %d %s", code, b)
	}
	if code, _ := e.do("POST", "/api/v1/deck/pause", nil); code != 200 {
		t.Fatalf("pause: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/deck/resume", nil); code != 200 {
		t.Fatalf("resume: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/deck/stop", nil); code != 200 {
		t.Fatalf("stop: %d", code)
	}
	e.waitState("idle")
	if code, _ := e.do("POST", "/api/v1/deck/pause", nil); code != 409 {
		t.Fatalf("pause while idle: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/deck/play", map[string]string{"piece": "nope"}); code != 404 {
		t.Fatalf("play unknown: %d", code)
	}

	code, b = e.do("GET", "/api/v1/pieces/"+id+"/download?format=se", nil)
	if code != 200 || !bytes.HasPrefix(b, []byte("PK")) {
		t.Fatalf("download se: %d", code)
	}
	code, b = e.do("GET", "/api/v1/pieces/"+id+"/download?format=midi", nil)
	if code != 200 || !bytes.HasPrefix(b, []byte("MThd")) {
		t.Fatalf("download midi: %d", code)
	}
	code, b = e.do("PATCH", "/api/v1/pieces/"+id, map[string]string{"title": "Renamed", "notes": "n"})
	if code != 200 || !strings.Contains(string(b), `"title":"Renamed"`) {
		t.Fatalf("patch: %d %s", code, b)
	}
	if code, b := e.do("GET", "/api/v1/export", nil); code != 200 || !bytes.HasPrefix(b, []byte("PK")) {
		t.Fatalf("export: %d", code)
	}
	if code, _ := e.do("DELETE", "/api/v1/pieces/"+id, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := e.do("GET", "/api/v1/pieces/"+id, nil); code != 404 {
		t.Fatalf("get deleted: %d", code)
	}
}

func TestRecordingThroughAPI(t *testing.T) {
	e := newEnv(t)
	if code, b := e.do("POST", "/api/v1/record/arm", map[string]string{"title": "Take one"}); code != 202 {
		t.Fatalf("arm: %d %s", code, b)
	}
	e.waitState("armed")
	if code, _ := e.do("POST", "/api/v1/record/start", nil); code != 200 {
		t.Fatalf("start: %d", code)
	}
	time.Sleep(300 * time.Millisecond)
	if code, _ := e.do("POST", "/api/v1/record/stop", nil); code != 200 {
		t.Fatalf("stop: %d", code)
	}
	e.waitState("idle")
	ps := e.lib.List(library.Filter{})
	if len(ps) != 1 || ps[0].Title != "Take one" || ps[0].Origin != library.OriginRecorded || ps[0].RecordedOn == "" {
		t.Fatalf("library after recording: %+v", ps)
	}
	if p := ps[0]; p.Collection != RecordedCollection || p.Instrument != library.DefaultInstrument || p.Performer != "" {
		t.Fatalf("catalogue details: %+v", p)
	}
}

// A recording that lost hammer readings says so: in the piece, in its Key
// check, and not in a sound recording. An edited copy that gives the notes a
// loudness has nothing to warn about.
func TestRecordingLostReadings(t *testing.T) {
	e := newEnv(t)
	take := func(title string) map[string]any {
		t.Helper()
		if code, b := e.do("POST", "/api/v1/record/arm", map[string]string{"title": title}); code != 202 {
			t.Fatalf("arm: %d %s", code, b)
		}
		e.waitState("armed")
		e.do("POST", "/api/v1/record/start", nil)
		time.Sleep(1200 * time.Millisecond)
		e.do("POST", "/api/v1/record/stop", nil)
		e.waitState("idle")
		for _, p := range e.lib.List(library.Filter{}) {
			if p.Title == title {
				_, b := e.do("GET", "/api/v1/pieces/"+p.ID, nil)
				var m map[string]any
				if err := json.Unmarshal(b, &m); err != nil {
					t.Fatal(err)
				}
				return m
			}
		}
		t.Fatalf("%s was not saved", title)
		return nil
	}
	if m := take("Sound take"); m["lost_readings"] != nil {
		t.Fatalf("a sound recording is called faulty: %v", m["lost_readings"])
	}
	e.in.LostKeys = []uint8{60, 64}
	m := take("Faulty take")
	lost, _ := m["lost_readings"].([]any)
	if len(lost) != 2 || lost[0].(map[string]any)["name"] != "C4" || lost[1].(map[string]any)["name"] != "E4" {
		t.Fatalf("lost readings: %v", m["lost_readings"])
	}
	id := m["id"].(string)
	for _, path := range []string{"/api/v1/pieces/" + id + "?related=1", "/api/v1/pieces/" + id + "/keys"} {
		if _, b := e.do("GET", path, nil); !strings.Contains(string(b), `"name":"E4","lost":`) {
			t.Errorf("%s does not say so: %.300s", path, b)
		}
	}
	// Repaired in the editor, as a separate copy.
	_, b := e.do("GET", "/api/v1/pieces/"+id+"/performance", nil)
	var perf struct {
		Notes [][4]int64 `json:"notes"`
	}
	if err := json.Unmarshal(b, &perf); err != nil {
		t.Fatal(err)
	}
	for i := range perf.Notes {
		if perf.Notes[i][3] == 0 {
			perf.Notes[i][3] = 250
		}
	}
	code, b := e.do("POST", "/api/v1/pieces/"+id+"/edits", map[string]any{"notes": perf.Notes})
	if code != 201 {
		t.Fatalf("edit: %d %s", code, b)
	}
	var saved struct {
		Piece library.Piece `json:"piece"`
	}
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if _, b := e.do("GET", "/api/v1/pieces/"+saved.Piece.ID, nil); strings.Contains(string(b), "lost_readings") {
		t.Errorf("the repaired copy still warns: %s", b)
	}
}

// Recording details: the pianist defaults to the Settings' pianist; the
// rest are given at arm time or while recording; an album gets the next
// track number; the next take starts with no details.
func TestRecordingDetails(t *testing.T) {
	e := newEnv(t)
	if code, b := e.do("PUT", "/api/v1/settings", map[string]any{"recording_performer": "  The Owner "}); code != 200 || !strings.Contains(string(b), `"recording_performer":"The Owner"`) {
		t.Fatalf("settings: %d %s", code, b)
	}
	take := func(arm map[string]any, during map[string]any) library.Piece {
		t.Helper()
		before := map[string]bool{}
		for _, p := range e.lib.List(library.Filter{Hidden: "all"}) {
			before[p.ID] = true
		}
		if code, b := e.do("POST", "/api/v1/record/arm", arm); code != 202 {
			t.Fatalf("arm: %d %s", code, b)
		}
		e.waitState("armed")
		e.do("POST", "/api/v1/record/start", nil)
		if during != nil {
			if code, b := e.do("PUT", "/api/v1/record/details", during); code != 200 {
				t.Fatalf("details: %d %s", code, b)
			}
		}
		time.Sleep(300 * time.Millisecond)
		e.do("POST", "/api/v1/record/stop", nil)
		e.waitState("idle")
		for _, p := range e.lib.List(library.Filter{Hidden: "all"}) {
			if !before[p.ID] {
				return p
			}
		}
		t.Fatal("no recording saved")
		return library.Piece{}
	}
	p := take(map[string]any{"title": "Nocturne", "composer": "Chopin", "album": "Evening practice", "notes": "Op. 9 No. 2, slower tempo", "favorite": true}, nil)
	if p.Title != "Nocturne" || p.Composer != "Chopin" || p.Performer != "The Owner" || p.Album != "Evening practice" || p.Track != 1 ||
		p.Notes != "Op. 9 No. 2, slower tempo" || !p.Favorite || p.Collection != RecordedCollection || p.CapturedOn != RecordedCapturedOn {
		t.Fatalf("first take: %+v", p)
	}
	// Changed while recording: another pianist, a better title.
	p = take(map[string]any{"title": "Etude", "album": "Evening practice"},
		map[string]any{"title": "Étude Op. 10 No. 3", "performer": "A Guest", "album": "Evening practice"})
	if p.Title != "Étude Op. 10 No. 3" || p.Performer != "A Guest" || p.Track != 2 || p.Favorite || p.Composer != "" {
		t.Fatalf("second take: %+v", p)
	}
	// Nothing given: the default pianist, no album, the deck's own title.
	p = take(map[string]any{}, nil)
	if p.Performer != "The Owner" || p.Album != "" || p.Title == "" {
		t.Fatalf("third take: %+v", p)
	}
	if _, b := e.do("GET", "/api/v1/record/details", nil); !strings.Contains(string(b), `"title":""`) {
		t.Fatalf("details after saving: %s", b)
	}
}

func TestInstrumentSettingsProgramsSim(t *testing.T) {
	e := newEnv(t)
	code, b := e.do("GET", "/api/v1/instrument", nil)
	if code != 200 || !strings.Contains(string(b), `"simulated":true`) || !strings.Contains(string(b), "SIMULATED SE/PC PERFORMANCE PLAYER") {
		t.Fatalf("instrument: %d %s", code, b)
	}
	if code, b := e.do("PUT", "/api/v1/settings", map[string]any{"level": -2}); code != 200 || !strings.Contains(string(b), `"level":-2`) {
		t.Fatalf("settings: %d %s", code, b)
	}
	if st := e.status(); st.TargetLevel != -2 {
		t.Fatalf("target level %d after settings", st.TargetLevel)
	}
	req, _ := http.NewRequest("PUT", e.srv.URL+"/api/v1/programs/play", strings.NewReader("not an exe"))
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("bad program accepted: %d", resp.StatusCode)
	}
	img := sim.PlayerProgram().Image
	req, _ = http.NewRequest("PUT", e.srv.URL+"/api/v1/programs/play", bytes.NewReader(append([]byte("MZ junk"), img...)))
	resp, _ = http.DefaultClient.Do(req)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), "PERFORMANCE PLAYER") {
		t.Fatalf("install: %d %s", resp.StatusCode, b)
	}
	if code, _ := e.do("POST", "/api/v1/sim/power", map[string]bool{"on": false}); code != 200 {
		t.Fatalf("sim power: %d", code)
	}
	e.waitState("offline")
	e.do("POST", "/api/v1/sim/power", map[string]bool{"on": true})
	e.waitState("idle")
	if code, b := e.do("GET", "/", nil); code != 200 || !strings.Contains(string(b), "Piano") {
		t.Fatalf("ui: %d", code)
	}
	if code, b := e.do("GET", "/apple-touch-icon.png", nil); code != 200 || !bytes.HasPrefix(b, []byte("\x89PNG")) {
		t.Fatalf("icon: %d", code)
	}
	if code, _ := e.do("GET", "/api/v1/nothing", nil); code != 404 {
		t.Fatalf("unknown api: %d", code)
	}
}

func TestAlbumAndPlaylistPlayback(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i, name := range []string{"Gould19550616-Bach_GV01Aria-Steinway_SED519960-SE",
		"Gould19550616-Bach_GV02Var1-Steinway_SED519960-SE", "Gould19550616-Bach_GV03Var2-Steinway_SED519960-SE",
		"Gould19550616-Bach_GV02Var1-Boesendorfer_SE42251-590-22(20150112)-SE"} {
		kb, lp, sp, _ := sim.Phrase(uint32((20 + i) * se.TicksPerSecond)).Encode()
		r := e.upload(map[string][]byte{name + ".kb": kb, name + ".lp": lp, name + ".sp": sp})
		if len(r.Added) != 1 {
			t.Fatalf("upload %s: %+v", name, r)
		}
		ids = append(ids, r.Added[0].ID)
	}
	code, b := e.do("GET", "/api/v1/albums", nil)
	if code != 200 || !strings.Contains(string(b), `"tracks":3`) {
		t.Fatalf("albums: %d %s", code, b)
	}
	album := "Bach: The Goldberg Variations (Glenn Gould, 1955)"
	code, b = e.do("GET", "/api/v1/albums/"+url.PathEscape(album), nil)
	if code != 200 || strings.Contains(string(b), "Boesendorfer") || !strings.Contains(string(b), `"renderings":2`) {
		t.Fatalf("album: %d %s", code, b)
	}

	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"album": album}); code != 202 {
		t.Fatalf("play album: %d %s", code, b)
	}
	st := e.waitState("playing")
	// A track whose pedal is left down at its end gets a gentle release,
	// up to EndingRelease longer (piano.GentleEnding); the phrases are.
	near := func(got, want int64) bool { return got >= want && got <= want+2*int64(piano.EndingRelease*1000+250) }
	if st.Collection == nil || st.Collection.Kind != "album" || st.Collection.Count != 3 || len(st.Tracks) != 3 ||
		!near(st.Tracks[1].StartMs, 20000) || !near(st.DurationMs-st.Tracks[1].StartMs, 21000+22000) || st.Piece.Title != "Goldberg Variations: Aria" {
		t.Fatalf("album status: %+v", st)
	}
	if code, b := e.do("POST", "/api/v1/deck/next", nil); code != 202 {
		t.Fatalf("next: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && s.Collection != nil && s.Collection.Start == 1
	})
	if code, b := e.do("POST", "/api/v1/deck/previous", nil); code != 202 { // early in the track: the one before
		t.Fatalf("previous: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && s.Collection != nil && s.Collection.Start == 0
	})
	if code, _ := e.do("POST", "/api/v1/deck/play", map[string]any{"album": album, "start": 2, "interrupt": true}); code != 202 {
		t.Fatalf("play from track 3: %d", code)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && s.Collection != nil && s.Collection.Start == 2 && len(s.Tracks) == 1
	})
	if code, _ := e.do("POST", "/api/v1/deck/next", nil); code != 409 {
		t.Fatalf("next on the last track: %d", code)
	}

	code, b = e.do("POST", "/api/v1/playlists", map[string]any{"name": "Two", "pieces": []string{ids[2], ids[0]}, "source": "x/play.bat"})
	if code != 201 {
		t.Fatalf("create play list: %d %s", code, b)
	}
	var pl struct{ ID string }
	json.Unmarshal(b, &pl)
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"playlist": pl.ID, "interrupt": true}); code != 202 {
		t.Fatalf("play play list: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && s.Collection != nil && s.Collection.Kind == "playlist" && len(s.Tracks) == 2 &&
			s.Piece != nil && s.Piece.ID == ids[2]
	})
	e.do("POST", "/api/v1/deck/stop", nil)
	e.waitState("idle")
	if code, _ := e.do("DELETE", "/api/v1/playlists/"+pl.ID, nil); code != 204 {
		t.Fatalf("delete play list: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[0], "album": album}); code != 400 {
		t.Fatalf("two things at once: %d", code)
	}
}

func waitFor(t *testing.T, e *env, ok func(deck.Status) bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		st := e.status()
		if ok(st) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited for a state; have %+v", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestPianoSettings takes a backup of the simulated piano's table, reads its
// view, takes another after a change, and compares the two.
func TestPianoSettings(t *testing.T) {
	e := newEnv(t)
	if code, _ := e.do("GET", "/api/v1/piano/table", nil); code != 404 {
		t.Fatalf("table before any backup: %d", code)
	}
	code, body := e.do("POST", "/api/v1/piano/backups", nil)
	if code != 201 {
		t.Fatalf("backup: %d %s", code, body)
	}
	var first struct {
		Backup piano.Backup `json:"backup"`
	}
	json.Unmarshal(body, &first)
	if !first.Backup.Valid || first.Backup.Model != "Simulated SE" {
		t.Fatalf("backup %+v", first.Backup)
	}
	e.waitState("idle")
	code, body = e.do("GET", "/api/v1/piano/table", nil)
	var v piano.View
	if code != 200 || json.Unmarshal(body, &v) != nil || len(v.Keys) != 88 || v.Backup == nil || v.Backup.ID != first.Backup.ID {
		t.Fatalf("table: %d %.300s", code, body)
	}

	e.in.EEPROM[0x67F+41] = 2           // the simulated piano's D4 trim, +4 → +2
	time.Sleep(1100 * time.Millisecond) // a new second, so a new id
	code, body = e.do("POST", "/api/v1/piano/backups", nil)
	if code != 201 {
		t.Fatalf("second backup: %d %s", code, body)
	}
	var second struct {
		Backup  piano.Backup `json:"backup"`
		Same    bool         `json:"same_as_previous"`
		Changes piano.Diff   `json:"changes"`
	}
	json.Unmarshal(body, &second)
	if second.Same || second.Changes.Bytes != 1 || len(second.Changes.Changes) != 1 || second.Changes.Changes[0].Key != "D4" {
		t.Errorf("second backup reply %.400s", body)
	}
	code, body = e.do("GET", "/api/v1/piano/backups", nil)
	if code != 200 || !strings.Contains(string(body), second.Backup.ID) || !strings.Contains(string(body), `"retriever"`) {
		t.Errorf("list: %d %.300s", code, body)
	}
	code, body = e.do("GET", "/api/v1/piano/compare?from="+first.Backup.ID+"&to="+second.Backup.ID, nil)
	if code != 200 || !strings.Contains(string(body), `"what":"Trim"`) {
		t.Errorf("compare: %d %.300s", code, body)
	}
	code, body = e.do("GET", "/api/v1/piano/backups/"+first.Backup.ID, nil)
	if code != 200 || len(body) != 2048 {
		t.Errorf("download: %d, %d bytes", code, len(body))
	}
	if code, _ := e.do("GET", "/api/v1/piano/backups/nope", nil); code != 404 {
		t.Errorf("missing backup: %d", code)
	}
}

// TestVoicing sets software voicing, plays a piece with a trimmed key,
// replays it, and plays a key's test notes.
func TestVoicing(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(30 * se.TicksPerSecond).Encode() // plays C4 (60) among others
	name := "Voicing_Test"
	r := e.upload(map[string][]byte{name + ".kb": kb, name + ".lp": lp, name + ".sp": sp})
	if len(r.Added) != 1 {
		t.Fatalf("upload: %+v", r)
	}
	id := r.Added[0].ID

	if code, b := e.do("PUT", "/api/v1/piano/voicing", map[string]any{"on": true, "offset": 0, "trims": map[string]int{"60": 10, "61": 0}}); code != 200 ||
		!strings.Contains(string(b), `"name":"C4"`) || !strings.Contains(string(b), `"active":true`) {
		t.Fatalf("put voicing: %d %s", code, b)
	}
	if code, _ := e.do("PUT", "/api/v1/piano/voicing", map[string]any{"on": true, "offset": 500}); code != 400 {
		t.Errorf("huge offset: %d", code)
	}
	if code, b := e.do("GET", "/api/v1/piano/voicing", nil); code != 200 || !strings.Contains(string(b), `"60":10`) {
		t.Errorf("get voicing: %d %s", code, b)
	}

	if code, b := e.do("POST", "/api/v1/deck/play", map[string]string{"piece": id}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	if st := e.waitState("playing"); !st.Voiced {
		t.Errorf("playing without voicing: %+v", st)
	}
	if code, b := e.do("POST", "/api/v1/deck/replay", nil); code != 202 {
		t.Errorf("replay: %d %s", code, b)
	}
	if st := e.waitState("playing"); !st.Voiced || st.Piece == nil || st.Piece.ID != id {
		t.Errorf("after replay: %+v", st)
	}

	// Switched off, the same piece plays as recorded.
	e.do("PUT", "/api/v1/piano/voicing", map[string]any{"on": false, "trims": map[string]int{"60": 10}})
	if code, _ := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": id, "interrupt": true}); code != 202 {
		t.Fatal("play again")
	}
	time.Sleep(300 * time.Millisecond)
	if st := e.waitState("playing"); st.Voiced {
		t.Errorf("voiced while off: %+v", st)
	}

	if code, b := e.do("POST", "/api/v1/piano/audition", map[string]any{"note": 60, "interrupt": true}); code != 202 {
		t.Fatalf("audition: %d %s", code, b)
	}
	time.Sleep(300 * time.Millisecond)
	st := e.waitState("playing")
	if st.Piece == nil || !strings.Contains(st.Piece.Title, "C4") || !strings.Contains(st.Piece.Title, "+10") {
		t.Errorf("audition status %+v", st.Piece)
	}
	if code, _ := e.do("POST", "/api/v1/deck/replay", nil); code != 409 {
		t.Errorf("replay of test notes: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/piano/audition", map[string]int{"note": 5}); code != 400 {
		t.Errorf("audition of note 5: %d", code)
	}
	e.do("POST", "/api/v1/deck/stop", nil)
	e.waitState("idle")
}

// TestTools runs simulated tools: one that moves the piano, driven by keys,
// and one that writes its settings, which needs a confirmation and is
// preceded by a backup.
func TestTools(t *testing.T) {
	e := newEnv(t)
	code, b := e.do("GET", "/api/v1/tools", nil)
	if code != 200 || !strings.Contains(string(b), `"name":"cal"`) || !strings.Contains(string(b), `"present":true`) {
		t.Fatalf("tools: %d %.300s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/tools/sustain/start", nil); code != 202 {
		t.Fatalf("start sustain: %d %s", code, b)
	}
	e.waitState("maintenance")
	time.Sleep(300 * time.Millisecond)
	if code, b := e.do("POST", "/api/v1/tools/key", map[string]string{"key": "space"}); code != 204 {
		t.Fatalf("key: %d %s", code, b)
	}
	if code, _ := e.do("POST", "/api/v1/deck/play", map[string]string{"piece": "nope"}); code != 404 && code != 409 {
		t.Errorf("play during a tool: %d", code)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		_, b := e.do("GET", "/api/v1/instrument", nil)
		if strings.Contains(string(b), "KEY SPACE") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the tool never saw the key: %.400s", b)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if code, _ := e.do("POST", "/api/v1/tools/key", map[string]string{"key": "enter"}); code != 204 {
		t.Fatal("enter")
	}
	e.waitState("idle")
	if code, _ := e.do("POST", "/api/v1/tools/key", map[string]string{"key": "space"}); code != 409 {
		t.Errorf("key with no tool: %d", code)
	}

	if code, b := e.do("POST", "/api/v1/tools/cal/start", map[string]bool{"confirm": false}); code != 409 || !strings.Contains(string(b), "backed up before") {
		t.Errorf("cal without confirm: %d %s", code, b)
	}
	code, b = e.do("POST", "/api/v1/tools/cal/start", map[string]bool{"confirm": true})
	if code != 202 || !strings.Contains(string(b), "before-tool") {
		t.Fatalf("cal with confirm: %d %s", code, b)
	}
	e.waitState("maintenance")
	if code, _ := e.do("POST", "/api/v1/tools/key", map[string]string{"text": "12"}); code != 204 {
		t.Error("typed text")
	}
	if code, _ := e.do("POST", "/api/v1/tools/stop", nil); code != 200 {
		t.Error("stop")
	}
	e.waitState("idle")
	e.waitBackups(2) // before and after the tool
}

// TestPieceKeys reports each key's velocities in a piece.
func TestPieceKeys(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(30 * se.TicksPerSecond).Encode()
	r := e.upload(map[string][]byte{"Keys_Test.kb": kb, "Keys_Test.lp": lp, "Keys_Test.sp": sp})
	code, b := e.do("GET", "/api/v1/pieces/"+r.Added[0].ID+"/keys", nil)
	if code != 200 || !strings.Contains(string(b), `"name":"C4"`) || !strings.Contains(string(b), `"outliers"`) {
		t.Fatalf("keys: %d %.300s", code, b)
	}
	if code, _ := e.do("GET", "/api/v1/pieces/nope/keys", nil); code != 404 {
		t.Errorf("missing piece: %d", code)
	}
}

func TestEditor(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(20 * se.TicksPerSecond).Encode()
	r := e.upload(map[string][]byte{"Edit_Me.kb": kb, "Edit_Me.lp": lp, "Edit_Me.sp": sp})
	id := r.Added[0].ID

	code, b := e.do("GET", "/api/v1/pieces/"+id+"/performance", nil)
	var perf struct {
		Piece  library.Piece `json:"piece"`
		End    int64         `json:"end"`
		Notes  [][4]int64    `json:"notes"`
		Damper []int         `json:"damper"`
		Soft   []int         `json:"soft"`
	}
	if code != 200 || json.Unmarshal(b, &perf) != nil || len(perf.Notes) == 0 || len(perf.Damper) == 0 {
		t.Fatalf("performance: %d %.300s", code, b)
	}

	// Louder first note, damper down for a second: saved as a copy.
	perf.Notes[0][3] = 100
	for i := 0; i < 100 && i < len(perf.Damper); i++ {
		perf.Damper[i] = 255
	}
	body := map[string]any{"notes": perf.Notes, "damper": perf.Damper, "soft": perf.Soft, "end": perf.End}
	code, b = e.do("POST", "/api/v1/pieces/"+id+"/edits", body)
	var saved struct {
		Piece library.Piece `json:"piece"`
	}
	if code != 201 || json.Unmarshal(b, &saved) != nil {
		t.Fatalf("save: %d %s", code, b)
	}
	cp := saved.Piece
	if cp.ID == id || cp.Origin != library.OriginEdited || cp.Title != perf.Piece.Title+" (edited)" || !strings.Contains(cp.Notes, "edited from") ||
		cp.VersionOf != id || cp.Version != 2 || !cp.AsDrawn {
		t.Fatalf("copy %+v", cp)
	}
	if cp.PerfKey == perf.Piece.PerfKey {
		t.Error("the copy shares the original's library row")
	}
	code, b = e.do("GET", "/api/v1/pieces/"+cp.ID+"/performance", nil)
	var again struct {
		Notes  [][4]int64 `json:"notes"`
		Damper []int      `json:"damper"`
	}
	if code != 200 || json.Unmarshal(b, &again) != nil || again.Notes[0][3] != 100 || again.Damper[50] != 255 {
		t.Fatalf("copy's performance: %d %.200s", code, b)
	}

	// Nothing is ever written over (the owner, 2026-12-15): saved with
	// Replace, a new version takes the piece's place; the piece is kept.
	all := len(perf.Notes)
	body["replace"] = true
	body["note"] = "first note left out"
	perf.Notes = perf.Notes[1:]
	body["notes"] = perf.Notes
	code, b = e.do("POST", "/api/v1/pieces/"+id+"/edits", body)
	var v3 struct {
		Piece    library.Piece `json:"piece"`
		Replaced bool          `json:"replaced"`
	}
	if code != 201 || json.Unmarshal(b, &v3) != nil || !v3.Replaced || v3.Piece.Title != perf.Piece.Title ||
		v3.Piece.Version != 3 || !strings.Contains(v3.Piece.Notes, "first note left out") {
		t.Fatalf("save with replace: %d %s", code, b)
	}
	if o, _ := e.lib.Get(id); o.ReplacedBy != v3.Piece.ID {
		t.Fatalf("the original after replace: %+v", o)
	}
	code, b = e.do("GET", "/api/v1/pieces/"+v3.Piece.ID+"/performance", nil)
	if code != 200 || json.Unmarshal(b, &again) != nil || len(again.Notes) != len(perf.Notes) {
		t.Fatalf("the new version: %d notes, want %d", len(again.Notes), len(perf.Notes))
	}
	code, b = e.do("GET", "/api/v1/pieces/"+id+"/performance", nil)
	if code != 200 || json.Unmarshal(b, &again) != nil || len(again.Notes) != all {
		t.Fatalf("the original changed: %d notes, want %d", len(again.Notes), all)
	}
	// Its versions, and the original put back.
	code, b = e.do("GET", "/api/v1/pieces/"+cp.ID+"/versions", nil)
	var vs struct {
		Versions []library.VersionEntry `json:"versions"`
	}
	if code != 200 || json.Unmarshal(b, &vs) != nil || len(vs.Versions) != 3 || vs.Versions[0].Piece.ID != id ||
		vs.Versions[0].Current || !vs.Versions[1].Current || !vs.Versions[2].Current {
		t.Fatalf("versions: %d %s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/pieces/"+id+"/use", nil); code != 200 {
		t.Fatalf("use the original: %d %s", code, b)
	}
	if o, _ := e.lib.Get(id); o.ReplacedBy != "" {
		t.Fatalf("the original after use: %+v", o)
	}
	if p, _ := e.lib.Get(v3.Piece.ID); p.ReplacedBy != id {
		t.Fatalf("version 3 after the original was put back: %+v", p)
	}
	delete(body, "replace")
	delete(body, "note")

	// Bad notes are refused.
	bad := map[string]any{"notes": [][4]int64{{60, 100, 50, 200}}}
	if code, _ := e.do("POST", "/api/v1/pieces/"+id+"/edits", bad); code != 400 {
		t.Errorf("note ending before it starts: %d", code)
	}

	// Heard from the middle, without saving.
	body["from"] = 4 * se.TicksPerSecond
	if code, b := e.do("POST", "/api/v1/pieces/"+id+"/preview", body); code != 202 {
		t.Fatalf("preview: %d %s", code, b)
	}
	st := e.waitState("playing")
	if st.Piece == nil || st.Piece.Performer != PreviewPerformer {
		t.Errorf("playing %+v", st.Piece)
	}
}

func TestCorrections(t *testing.T) {
	e := newEnv(t)
	// A recording made on this piano (as the deck imports one), and an
	// uploaded piece.
	dir := t.TempDir()
	if err := sim.Phrase(10 * se.TicksPerSecond).Save(dir + "/rec"); err != nil {
		t.Fatal(err)
	}
	rec, err := e.lib.AddRecording(dir, "rec", "Sensor test")
	if err != nil {
		t.Fatal(err)
	}
	kb, lp, sp, _ := sim.Phrase(12 * se.TicksPerSecond).Encode()
	up := e.upload(map[string][]byte{"Zenph_Piece.kb": kb, "Zenph_Piece.lp": lp, "Zenph_Piece.sp": sp}).Added[0]

	// None yet: nothing to apply or copy.
	code, b := e.do("GET", "/api/v1/corrections", nil)
	if code != 200 || !strings.Contains(string(b), `"active":false`) {
		t.Fatalf("get: %d %s", code, b)
	}
	if code, _ := e.do("POST", "/api/v1/pieces/"+rec.ID+"/corrected", nil); code != 409 {
		t.Errorf("copy with no corrections: %d", code)
	}

	code, b = e.do("PUT", "/api/v1/corrections", map[string]any{"on": true, "fill_zero": true,
		"keys": []map[string]any{{"note": 60, "speed": 20, "release_ms": 100}}})
	if code != 200 || !strings.Contains(string(b), `"active":true`) || !strings.Contains(string(b), "C4 loudness +20%, release +100 ms") {
		t.Fatalf("put: %d %s", code, b)
	}
	if code, _ := e.do("PUT", "/api/v1/corrections", map[string]any{"on": true, "keys": []map[string]any{{"note": 60, "speed": 500}}}); code != 400 {
		t.Errorf("out of range: %d", code)
	}

	// The recording plays corrected; the uploaded piece does not.
	play := func(id string) deck.Status {
		t.Helper()
		if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": id}); code != 202 {
			t.Fatalf("play: %d %s", code, b)
		}
		st := e.waitState("playing")
		e.do("POST", "/api/v1/deck/stop", nil)
		e.waitState("idle")
		return st
	}
	if st := play(rec.ID); !st.Corrected {
		t.Error("the recording played without its corrections")
	}
	if st := play(up.ID); st.Corrected {
		t.Error("an uploaded piece was corrected")
	}

	// A corrected copy: marked, and not corrected again when it plays.
	code, b = e.do("POST", "/api/v1/pieces/"+rec.ID+"/corrected", nil)
	var cp struct {
		Piece   library.Piece `json:"piece"`
		Changed int           `json:"changed"`
	}
	if code != 201 || json.Unmarshal(b, &cp) != nil || !cp.Piece.Corrected || !cp.Piece.FromRecording || cp.Changed == 0 ||
		cp.Piece.Title != "Sensor test (corrected)" || !strings.Contains(cp.Piece.Notes, "C4 loudness +20%") {
		t.Fatalf("copy: %d %s", code, b)
	}
	if st := play(cp.Piece.ID); st.Corrected {
		t.Error("the corrected copy was corrected again")
	}
	if code, _ := e.do("POST", "/api/v1/pieces/"+cp.Piece.ID+"/corrected", nil); code != 409 {
		t.Errorf("correcting a corrected copy: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/pieces/"+up.ID+"/corrected", nil); code != 409 {
		t.Errorf("correcting an uploaded piece: %d", code)
	}

	// The editor's apply: C4 louder and later, a velocity 0 filled in.
	code, b = e.do("POST", "/api/v1/corrections/apply", map[string]any{"notes": [][4]int{{60, 800, 1200, 240}, {62, 900, 1300, 0}}})
	if code != 200 || !strings.Contains(string(b), `[60,800,1280,200]`) || !strings.Contains(string(b), `[62,900,1300,200]`) {
		t.Errorf("apply: %d %s", code, b)
	}

	// An edited copy of the recording keeps playing corrected until the
	// corrections are put into it.
	code, b = e.do("GET", "/api/v1/pieces/"+rec.ID+"/performance", nil)
	var perf struct {
		Notes [][4]int64 `json:"notes"`
	}
	if code != 200 || json.Unmarshal(b, &perf) != nil {
		t.Fatalf("performance: %d", code)
	}
	code, b = e.do("POST", "/api/v1/pieces/"+rec.ID+"/edits", map[string]any{"notes": perf.Notes[1:]})
	var ed struct {
		Piece library.Piece `json:"piece"`
	}
	if code != 201 || json.Unmarshal(b, &ed) != nil || !ed.Piece.FromRecording || ed.Piece.Corrected {
		t.Fatalf("edited copy: %d %s", code, b)
	}
	if st := play(ed.Piece.ID); !st.Corrected {
		t.Error("an edited copy of the recording played without the corrections")
	}

	// The Key check offers corrections for a recording.
	code, b = e.do("GET", "/api/v1/pieces/"+rec.ID+"/keys", nil)
	if code != 200 || !strings.Contains(string(b), `"suggestions":`) || !strings.Contains(string(b), `"recorded_here":true`) {
		t.Errorf("keys: %d %.300s", code, b)
	}
}

// waitBackups waits until the settings store holds n backups.
func (e *env) waitBackups(n int) []piano.Backup {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var r struct {
			Backups []piano.Backup `json:"backups"`
		}
		_, b := e.do("GET", "/api/v1/piano/backups", nil)
		json.Unmarshal(b, &r)
		if len(r.Backups) >= n {
			e.waitState("idle")
			return r.Backups
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("%d backups, want %d", len(r.Backups), n)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (e *env) eeprom() []byte {
	return append([]byte(nil), e.in.EEPROM...)
}

// TestToolTables restores a backup and installs a factory table, each
// backed up before and after, the restore checked against the piano.
func TestToolTables(t *testing.T) {
	e := newEnv(t)
	first := e.eeprom()
	if code, b := e.do("POST", "/api/v1/piano/backups", nil); code != 201 {
		t.Fatalf("backup: %d %s", code, b)
	}
	saved := e.waitBackups(1)[0]

	// The piano's table changes (as a calibration would change it).
	e.in.EEPROM[0x300] ^= 0xFF

	// A factory table needs its word typed.
	if code, b := e.do("POST", "/api/v1/tools/putb/start", map[string]any{"confirm": true}); code != 409 || !strings.Contains(string(b), "ERASE") {
		t.Fatalf("putb without the word: %d %s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/tools/putb/start", map[string]any{"confirm": true, "phrase": "erase"}); code != 202 {
		t.Fatalf("putb: %d %s", code, b)
	}
	e.waitBackups(3) // first, before, after
	if !bytes.Equal(e.eeprom(), lut.Example()) {
		t.Error("the factory table was not installed")
	}

	// Restoring needs a backup, and a confirmation.
	if code, _ := e.do("POST", "/api/v1/tools/putlut/start", map[string]any{"confirm": true}); code != 400 {
		t.Errorf("restore without a backup: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/tools/putlut/start", map[string]any{"backup": saved.ID}); code != 409 {
		t.Errorf("restore without confirming: %d", code)
	}
	// The last table read back is another model's (as after put225); the
	// piano's own backup can still go back. A table from another piano,
	// imported, cannot.
	if _, err := e.store.Save(renamed(lut.Example(), "Bosendorfer 2"), "after-tool", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	foreign, err := e.store.Save(renamed(lut.Example(), "Yamaha C-7SE "), "imported", time.Now().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if code, b := e.do("POST", "/api/v1/tools/putlut/start", map[string]any{"confirm": true, "backup": foreign.ID}); code != 409 || !strings.Contains(string(b), "own backups") {
		t.Fatalf("restore another piano's table: %d %s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/tools/putlut/start", map[string]any{"confirm": true, "backup": saved.ID}); code != 202 {
		t.Fatalf("restore: %d %s", code, b)
	}
	e.waitBackups(7)
	if !bytes.Equal(e.eeprom(), first) {
		t.Error("the backup was not restored")
	}
}

// renamed is a copy of a table with its model name (at 22H) overwritten;
// name must be as long as the old one.
func renamed(img []byte, name string) []byte {
	out := append([]byte(nil), img...)
	copy(out[0x22:], name)
	return out
}

func TestCheckRestore(t *testing.T) {
	good := lut.Example()
	if err := checkRestore(good); err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), good...)
	bad[0] = 0
	if err := checkRestore(bad); err == nil || !strings.Contains(err.Error(), "3017H") {
		t.Errorf("first word: %v", err)
	}
	if err := checkRestore(good[:100]); err == nil {
		t.Error("short table accepted")
	}
}

// TestToolFiles covers the tools that read or write files: a tape load
// joins the library; the MIDI player takes an uploaded file; the editor
// works on a copy of a piece.
func TestToolFiles(t *testing.T) {
	e := newEnv(t)
	if code, b := e.do("POST", "/api/v1/tools/load/start", nil); code != 202 {
		t.Fatalf("load: %d %s", code, b)
	}
	e.waitState("maintenance")
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, b := e.do("GET", "/api/v1/pieces?q=Loaded+from+tape", nil)
		if strings.Contains(string(b), "Loaded from tape") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no loaded piece: %.300s", b)
		}
		time.Sleep(100 * time.Millisecond)
	}
	e.waitState("idle")

	if code, _ := e.do("POST", "/api/v1/tools/playmidi/start", nil); code != 400 {
		t.Errorf("playmidi with no file: %d", code)
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/tools/files?name="+url.QueryEscape("My Song (live).midi"), strings.NewReader("MThd fake"))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var up struct {
		File string `json:"file"`
	}
	json.NewDecoder(res.Body).Decode(&up)
	res.Body.Close()
	if res.StatusCode != 201 || up.File != "mysongli.mid" {
		t.Fatalf("upload: %d %q", res.StatusCode, up.File)
	}
	if code, b := e.do("POST", "/api/v1/tools/playmidi/start", map[string]any{"file": up.File}); code != 202 {
		t.Fatalf("playmidi: %d %s", code, b)
	}
	e.waitState("maintenance")
	e.do("POST", "/api/v1/tools/stop", nil)
	e.waitState("idle")

	kb, lp, sp, _ := sim.Phrase(8 * se.TicksPerSecond).Encode()
	p := e.upload(map[string][]byte{"Edit_Me.kb": kb, "Edit_Me.lp": lp, "Edit_Me.sp": sp}).Added[0]
	if code, _ := e.do("POST", "/api/v1/tools/edit/start", map[string]any{"confirm": true}); code != 400 {
		t.Errorf("edit with no piece: %d", code)
	}
	if code, b := e.do("POST", "/api/v1/tools/edit/start", map[string]any{"piece": p.ID, "confirm": true}); code != 202 {
		t.Fatalf("edit: %d %s", code, b)
	}
	e.waitState("maintenance")
	e.do("POST", "/api/v1/tools/key", map[string]string{"key": "enter"})
	e.waitState("idle")
	e.waitBackups(2) // edit.exe can change the trims: backed up before and after
}

// TestKeyCheckMany checks several recordings together.
func TestKeyCheckMany(t *testing.T) {
	e := newEnv(t)
	dir := t.TempDir()
	var ids []string
	for i, name := range []string{"a", "b"} {
		if err := sim.Phrase(uint32(8+i) * se.TicksPerSecond).Save(dir + "/" + name); err != nil {
			t.Fatal(err)
		}
		p, err := e.lib.AddRecording(dir, name, "Sensor test "+name)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	code, b := e.do("GET", "/api/v1/keycheck?pieces="+ids[0]+","+ids[1], nil)
	var r struct {
		Pieces       []deck.PieceRef `json:"pieces"`
		RecordedHere bool            `json:"recorded_here"`
		Check        struct {
			Notes int `json:"notes"`
		} `json:"check"`
	}
	if code != 200 || json.Unmarshal(b, &r) != nil || len(r.Pieces) != 2 || !r.RecordedHere {
		t.Fatalf("%d %.300s", code, b)
	}
	code, b = e.do("GET", "/api/v1/pieces/"+ids[0]+"/keys", nil)
	var one struct {
		Check struct {
			Notes int `json:"notes"`
		} `json:"check"`
	}
	if code != 200 || json.Unmarshal(b, &one) != nil || r.Check.Notes <= one.Check.Notes {
		t.Errorf("together %d notes, one alone %d", r.Check.Notes, one.Check.Notes)
	}
	if code, _ := e.do("GET", "/api/v1/keycheck?pieces=nope", nil); code != 404 {
		t.Errorf("missing piece: %d", code)
	}
	if code, _ := e.do("GET", "/api/v1/keycheck", nil); code != 400 {
		t.Errorf("no pieces: %d", code)
	}
}

// TestEditorOthers: the events that are not notes (the sostenuto pedal on
// key 0, marks outside the keyboard) go to the editor and come back moved.
func TestEditorOthers(t *testing.T) {
	e := newEnv(t)
	p := sim.Phrase(10 * se.TicksPerSecond)
	p.KB.Events = append(p.KB.Events, se.Event{Tick: 1600, Key: 0, On: true}, se.Event{Tick: 2400, Key: 0}, se.Event{Tick: 1000, Key: 11, On: true, Vel: 350}, se.Event{Tick: 1004, Key: 11})
	sort.SliceStable(p.KB.Events, func(i, j int) bool { return p.KB.Events[i].Tick < p.KB.Events[j].Tick })
	kb, lp, sp, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	id := e.upload(map[string][]byte{"Sost.kb": kb, "Sost.lp": lp, "Sost.sp": sp}).Added[0].ID
	code, b := e.do("GET", "/api/v1/pieces/"+id+"/performance", nil)
	var perf struct {
		Notes  [][4]int64 `json:"notes"`
		Others [][4]int64 `json:"others"`
	}
	if code != 200 || json.Unmarshal(b, &perf) != nil || len(perf.Others) != 4 {
		t.Fatalf("others: %d %.400s", code, b)
	}
	// Everything a second later, as a time edit would move it.
	for i := range perf.Others {
		perf.Others[i][0] += se.TicksPerSecond
	}
	code, b = e.do("POST", "/api/v1/pieces/"+id+"/edits", map[string]any{"notes": perf.Notes, "others": perf.Others})
	var saved struct {
		Piece library.Piece `json:"piece"`
	}
	if code != 201 || json.Unmarshal(b, &saved) != nil {
		t.Fatalf("save: %d %s", code, b)
	}
	_, b = e.do("GET", "/api/v1/pieces/"+saved.Piece.ID+"/performance", nil)
	var again struct {
		Others [][4]int64 `json:"others"`
	}
	json.Unmarshal(b, &again)
	want := map[[2]int64]bool{{2400, 0}: true, {3200, 0}: true, {1800, 11}: true, {1804, 11}: true}
	for _, o := range again.Others {
		delete(want, [2]int64{o[0], o[1]})
	}
	if len(again.Others) != 4 || len(want) != 0 {
		t.Errorf("after the save: %v (missing %v)", again.Others, want)
	}
	// A note's key is not one of them.
	bad := map[string]any{"notes": perf.Notes, "others": [][4]int64{{100, 60, 1, 200}}}
	if code, _ := e.do("POST", "/api/v1/pieces/"+id+"/edits", bad); code != 400 {
		t.Errorf("a note among the others: %d", code)
	}
}

// TestPreviewRange plays only a range: a second of lead-in, the range, and
// a second to ring off.
func TestPreviewRange(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(20 * se.TicksPerSecond).Encode()
	id := e.upload(map[string][]byte{"Range.kb": kb, "Range.lp": lp, "Range.sp": sp}).Added[0].ID
	_, b := e.do("GET", "/api/v1/pieces/"+id+"/performance", nil)
	var perf struct {
		Notes [][4]int64 `json:"notes"`
	}
	json.Unmarshal(b, &perf)
	body := map[string]any{"notes": perf.Notes, "from": 4 * se.TicksPerSecond, "to": 7 * se.TicksPerSecond}
	if code, b := e.do("POST", "/api/v1/pieces/"+id+"/preview", body); code != 202 {
		t.Fatalf("preview: %d %s", code, b)
	}
	st := e.waitState("playing")
	if st.DurationMs < 4900 || st.DurationMs > 5100 {
		t.Errorf("a 3 s range plays for %d ms, want about 5000 (1 s lead, 3 s, 1 s tail)", st.DurationMs)
	}
	e.do("POST", "/api/v1/deck/stop", nil)
	e.waitState("idle")
}

// A tool that writes the settings does not start unless the backup taken
// first is a whole table.
func TestToolNeedsWholeBackup(t *testing.T) {
	e := newEnv(t)
	e.in.EEPROM = e.in.EEPROM[:1000] // the read comes back short
	if code, b := e.do("POST", "/api/v1/tools/setup/start", map[string]any{"confirm": true}); code != 502 || !strings.Contains(string(b), "not a whole table") {
		t.Fatalf("setup after a short backup: %d %s", code, b)
	}
	e.waitState("idle")
}

// TestBackupRestore: a backup holds everything (pieces with their details,
// play lists, voicing, the piano's settings backups); restoring it on a
// fresh Pi puts it all back; restoring again, or on the Pi it came from,
// adds nothing and changes nothing.
func TestBackupRestore(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i := range 3 {
		kb, lp, sp, _ := sim.Phrase(uint32((10 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("piece%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("Piece %d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	hidden := true
	if _, err := e.lib.Update(ids[2], library.Patch{Hidden: &hidden}); err != nil {
		t.Fatal(err)
	}
	if code, b := e.do("POST", "/api/v1/playlists", map[string]any{"name": "Evening", "pieces": []string{ids[1], ids[0]}}); code != 201 && code != 200 {
		t.Fatalf("play list: %d %s", code, b)
	}
	if code, b := e.do("PUT", "/api/v1/piano/voicing", map[string]any{"on": true, "offset": 0, "trims": map[string]int{"60": 10}}); code != 200 {
		t.Fatalf("voicing: %d %s", code, b)
	}
	if code, b := e.do("POST", "/api/v1/piano/backups", nil); code != 201 {
		t.Fatalf("settings backup: %d %s", code, b)
	}
	e.waitBackups(1)

	resp, err := http.Get(e.srv.URL + "/api/v1/backup")
	if err != nil {
		t.Fatal(err)
	}
	zipData, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), "sepiano-backup-") {
		t.Fatalf("backup: %d %s", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
	_, b := e.do("GET", "/api/v1/backup/status", nil)
	var st struct {
		Last   *time.Time `json:"last"`
		Pieces int        `json:"pieces"`
		By     string     `json:"by"`
	}
	json.Unmarshal(b, &st)
	if st.Last == nil || st.Pieces != 3 || st.By != "app" {
		t.Fatalf("status: %s", b)
	}

	restore := func(e *env) restoreReport {
		t.Helper()
		resp, err := http.Post(e.srv.URL+"/api/v1/backup/restore", "application/zip", bytes.NewReader(zipData))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var rep restoreReport
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || json.Unmarshal(body, &rep) != nil {
			t.Fatalf("restore: %d %s", resp.StatusCode, body)
		}
		if len(rep.Errors) > 0 {
			t.Fatalf("restore errors: %v", rep.Errors)
		}
		return rep
	}

	// A fresh Pi gets everything back.
	f := newEnv(t)
	rep := restore(f)
	if rep.Pieces != 3 || rep.Playlists != 1 || rep.Backups != 1 || !strings.Contains(strings.Join(rep.Restored, " "), "voicing.json") {
		t.Fatalf("fresh restore: %+v", rep)
	}
	for _, id := range ids {
		p, err := f.lib.Get(id)
		if err != nil {
			t.Fatalf("piece %s not restored: %v", id, err)
		}
		if p.Title == "" || (id == ids[2]) != p.Hidden {
			t.Errorf("piece %s restored as %+v", id, p)
		}
	}
	if _, b := f.do("GET", "/api/v1/piano/voicing", nil); !strings.Contains(string(b), `"60":10`) {
		t.Errorf("voicing not restored: %s", b)
	}

	// Again, and on the original: nothing added, nothing changed.
	for name, env := range map[string]*env{"again": f, "original": e} {
		rep := restore(env)
		if rep.Pieces != 0 || rep.Playlists != 0 || rep.Backups != 0 || len(rep.Restored) != 0 || rep.Kept == 0 {
			t.Errorf("%s: %+v", name, rep)
		}
	}

	// Not a backup: refused.
	resp, _ = http.Post(e.srv.URL+"/api/v1/backup/restore", "application/zip", strings.NewReader("not a zip"))
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("a non-backup: %d", resp.StatusCode)
	}
}

// TestAddToPlaylist: pieces are appended to a play list once each; an
// unknown piece or list is refused.
func TestAddToPlaylist(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i := range 3 {
		kb, lp, sp, _ := sim.Phrase(uint32((5 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("p%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("P %d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	code, b := e.do("POST", "/api/v1/playlists", map[string]any{"name": "Mine", "pieces": []string{ids[0]}})
	if code != 201 {
		t.Fatalf("create: %d %s", code, b)
	}
	var pl struct {
		ID     string `json:"id"`
		Pieces []struct {
			ID string `json:"id"`
		} `json:"pieces"`
	}
	json.Unmarshal(b, &pl)
	for range 2 { // the second time adds nothing
		code, b = e.do("POST", "/api/v1/playlists/"+pl.ID+"/pieces", map[string]any{"pieces": []string{ids[1], ids[0], ids[2]}})
		if code != 200 {
			t.Fatalf("add: %d %s", code, b)
		}
	}
	json.Unmarshal(b, &pl)
	var got []string
	for _, p := range pl.Pieces {
		got = append(got, p.ID)
	}
	if strings.Join(got, ",") != strings.Join([]string{ids[0], ids[1], ids[2]}, ",") {
		t.Fatalf("pieces %v", got)
	}
	if code, _ := e.do("POST", "/api/v1/playlists/"+pl.ID+"/pieces", map[string]any{"pieces": []string{"nosuch00"}}); code != 400 {
		t.Errorf("unknown piece: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/playlists/plnone/pieces", map[string]any{"pieces": []string{ids[0]}}); code != 404 {
		t.Errorf("unknown list: %d", code)
	}
}

// TestFits: a collection's fit is saved, listed with the collection, and
// applied when one of its pieces plays.
func TestFits(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(20 * se.TicksPerSecond).Encode()
	p, _, err := e.lib.AddSet("fitme", kb, lp, sp, library.OriginUpload, "Fit me")
	if err != nil {
		t.Fatal(err)
	}
	coll := "Test collection"
	if _, err := e.lib.Update(p.ID, library.Patch{Collection: &coll}); err != nil {
		t.Fatal(err)
	}
	if code, b := e.do("PUT", "/api/v1/fits", map[string]any{"on": true, "collections": map[string]any{coll: map[string]int{"speed": 20, "damper": 90}}}); code != 200 {
		t.Fatalf("put: %d %s", code, b)
	}
	if code, _ := e.do("PUT", "/api/v1/fits", map[string]any{"on": true, "collections": map[string]any{coll: map[string]int{"speed": 500}}}); code != 400 {
		t.Errorf("an out-of-range fit: %d", code)
	}
	_, b := e.do("GET", "/api/v1/fits", nil)
	if !strings.Contains(string(b), `"name":"Test collection"`) || !strings.Contains(string(b), `"speed":20`) {
		t.Fatalf("get: %s", b)
	}
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": p.ID}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	st := e.waitState("playing")
	if !st.Fitted {
		t.Errorf("not fitted: %+v", st)
	}
	e.do("POST", "/api/v1/deck/stop", nil)
	e.waitState("idle")
}

// TestSafePedals: a piece whose damper is only fully up or fully down (an
// on/off MIDI pedal) reaches the piano with every move slowed to a ramp;
// the library's file is unchanged.
func TestSafePedals(t *testing.T) {
	e := newEnv(t)
	perf := sim.Phrase(20 * se.TicksPerSecond)
	for i := range perf.Damper.Samples {
		perf.Damper.Samples[i] = 0
		if (i/100)%2 == 1 {
			perf.Damper.Samples[i] = 255
		}
	}
	kb, lp, sp, _ := perf.Encode()
	p, _, err := e.lib.AddSet("onoff", kb, lp, sp, library.OriginUpload, "On/off pedal")
	if err != nil {
		t.Fatal(err)
	}
	// Converted MIDI (a native SE file plays as recorded:
	// TestNativePedalsAsRecorded).
	grade := library.GradePerformance
	if _, err := e.lib.Update(p.ID, library.Patch{Grade: &grade}); err != nil {
		t.Fatal(err)
	}
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": p.ID}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	e.waitState("playing")
	matches, _ := filepath.Glob(filepath.Join(e.store.Dir, "..", "play", "*", "c.lp"))
	if len(matches) == 0 {
		t.Fatal("no prepared copy was played")
	}
	b, _ := os.ReadFile(matches[len(matches)-1])
	ped, err := se.ParsePedal(b)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(ped.Samples); i++ {
		if d := int(ped.Samples[i]) - int(ped.Samples[i-1]); d > piano.OnOffPedalStep || d < -piano.OnOffPedalStep {
			t.Fatalf("a pedal step of %d reached the piano", d)
		}
	}
	dir, base, _ := e.lib.Files(p.ID)
	orig, _ := os.ReadFile(filepath.Join(dir, base+".lp"))
	if !bytes.Equal(orig, lp) {
		t.Error("the library's file changed")
	}
	e.do("POST", "/api/v1/deck/stop", nil)
	e.waitState("idle")
}

func TestFavoritesAPI(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(5 * se.TicksPerSecond).Encode()
	p, _, err := e.lib.AddSet("p", kb, lp, sp, library.OriginUpload, "P")
	if err != nil {
		t.Fatal(err)
	}
	code, b := e.do("POST", "/api/v1/playlists", map[string]any{"name": "Mine", "pieces": []string{p.ID}})
	var pl struct {
		ID       string `json:"id"`
		Favorite bool   `json:"favorite"`
	}
	json.Unmarshal(b, &pl)
	if code != 201 || pl.Favorite {
		t.Fatalf("create: %d %s", code, b)
	}
	for _, req := range []map[string]any{
		{"kind": "piece", "id": p.ID, "favorite": true},
		{"kind": "playlist", "id": pl.ID, "favorite": true},
	} {
		if code, b := e.do("POST", "/api/v1/favorites", req); code != 200 {
			t.Fatalf("%v: %d %s", req, code, b)
		}
	}
	if got, _ := e.lib.Get(p.ID); !got.Favorite {
		t.Fatal("piece not starred")
	}
	_, b = e.do("GET", "/api/v1/playlists/"+pl.ID, nil)
	json.Unmarshal(b, &pl)
	if !pl.Favorite {
		t.Fatalf("play list not starred: %s", b)
	}
	_, b = e.do("GET", "/api/v1/favorites", nil)
	if !strings.Contains(string(b), pl.ID) {
		t.Fatalf("favorites: %s", b)
	}
	for req, want := range map[string]int{
		`{"kind":"album","id":"nope","favorite":true}`:     404,
		`{"kind":"tune","id":"x","favorite":true}`:         400,
		`{"kind":"piece","id":"","favorite":true}`:         400,
		`{"kind":"piece","id":"nosuch00","favorite":true}`: 404,
	} {
		var m map[string]any
		json.Unmarshal([]byte(req), &m)
		if code, b := e.do("POST", "/api/v1/favorites", m); code != want {
			t.Errorf("%s: %d %s, want %d", req, code, b, want)
		}
	}
}

// Playing from a point chosen on the progress bar: the track starts there
// (after a second's lead-in), and the album goes on after it.
func TestSeek(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i, name := range []string{"Gould19550616-Bach_GV01Aria-Steinway_SED519960-SE",
		"Gould19550616-Bach_GV02Var1-Steinway_SED519960-SE"} {
		kb, lp, sp, _ := sim.Phrase(uint32((20 + i) * se.TicksPerSecond)).Encode()
		r := e.upload(map[string][]byte{name + ".kb": kb, name + ".lp": lp, name + ".sp": sp})
		if len(r.Added) != 1 {
			t.Fatalf("upload %s: %+v", name, r)
		}
		ids = append(ids, r.Added[0].ID)
	}
	if code, _ := e.do("POST", "/api/v1/deck/seek", map[string]any{"position_ms": 5000}); code != 409 {
		t.Fatalf("seek with nothing playing: %d", code)
	}

	// A single piece.
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[0]}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	e.waitState("playing")
	if code, _ := e.do("POST", "/api/v1/deck/seek", map[string]any{"piece": ids[1], "position_ms": 5000}); code != 409 {
		t.Fatalf("seek in another piece: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/deck/seek", map[string]any{"position_ms": 25000}); code != 400 {
		t.Fatalf("seek past the end: %d", code)
	}
	if code, b := e.do("POST", "/api/v1/deck/seek", map[string]any{"piece": ids[0], "position_ms": 12000}); code != 202 {
		t.Fatalf("seek: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && len(s.Tracks) == 1 && s.Tracks[0].FromMs == 11000 && s.Piece.ID == ids[0]
	})
	st := e.status()
	// 1 s of lead-in, then the last 8 s of the piece (and the pedal, left
	// half down by the phrase, let up gently: piano.GentleEnding).
	if d := st.Tracks[0].DurationMs; d < 8500 || d > 9500+int64(piano.EndingRelease*1000)+200 { // plus a gentle pedal release at the end
		t.Fatalf("seeked track lasts %d ms", d)
	}

	// An album: from a point in its first track, the second follows.
	album := "Bach: The Goldberg Variations (Glenn Gould, 1955)"
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"album": album, "interrupt": true}); code != 202 {
		t.Fatalf("play album: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Collection != nil && len(s.Tracks) == 2 })
	if code, b := e.do("POST", "/api/v1/deck/seek", map[string]any{"piece": ids[0], "position_ms": 15000}); code != 202 {
		t.Fatalf("seek in album: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool {
		return s.State == "playing" && s.Collection != nil && s.Collection.Start == 0 && len(s.Tracks) == 2 &&
			s.Tracks[0].FromMs == 14000 && s.Tracks[1].Piece.ID == ids[1]
	})
}

// Up next: queued pieces start when a performance finishes by itself, not
// after Stop.
func TestUpNext(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i := range 3 {
		kb, lp, sp, _ := sim.Phrase(uint32((3 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("q%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("Q %d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	// Idle: queuing plays at once.
	code, b := e.do("POST", "/api/v1/queue", map[string]any{"piece": ids[0]})
	if code != 202 || !strings.Contains(string(b), `"started":true`) {
		t.Fatalf("queue while idle: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[0] })
	for _, id := range ids[1:] {
		if code, b := e.do("POST", "/api/v1/queue", map[string]any{"piece": id}); code != 200 {
			t.Fatalf("queue: %d %s", code, b)
		}
	}
	_, b = e.do("GET", "/api/v1/queue", nil)
	if strings.Count(string(b), `"kind":"piece"`) != 2 {
		t.Fatalf("up next: %s", b)
	}
	// The first piece ends: the second starts by itself.
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[1] })
	_, b = e.do("GET", "/api/v1/queue", nil)
	if strings.Count(string(b), `"kind":"piece"`) != 1 || !strings.Contains(string(b), ids[2]) {
		t.Fatalf("up next after the first: %s", b)
	}
	// Stop: the third waits.
	if code, _ := e.do("POST", "/api/v1/deck/stop", nil); code != 202 && code != 200 {
		t.Fatalf("stop: %d", code)
	}
	e.waitState("idle")
	time.Sleep(500 * time.Millisecond)
	if st := e.status(); st.State != "idle" {
		t.Fatalf("after stop: %s", st.State)
	}
	// Remove by place, checked against the id; then clear.
	if code, _ := e.do("DELETE", "/api/v1/queue/0?kind=piece&id=nosuch", nil); code != 404 {
		t.Fatalf("remove with the wrong id: %d", code)
	}
	if code, b := e.do("DELETE", "/api/v1/queue/0?kind=piece&id="+ids[2], nil); code != 200 || strings.Contains(string(b), ids[2]) {
		t.Fatalf("remove: %d %s", code, b)
	}
	e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[0]})
	e.waitState("playing")
	e.do("POST", "/api/v1/queue", map[string]any{"piece": ids[1]})
	if code, b := e.do("DELETE", "/api/v1/queue", nil); code != 200 || strings.Contains(string(b), "piece") {
		t.Fatalf("clear: %d %s", code, b)
	}
	if code, _ := e.do("POST", "/api/v1/queue", map[string]any{"pieces": ids}); code != 400 {
		t.Fatalf("several pieces at once: %d", code)
	}
}

func TestPieceWork(t *testing.T) {
	e := newEnv(t)
	kb, lp, sp, _ := sim.Phrase(10 * se.TicksPerSecond).Encode()
	p, _, err := e.lib.AddSet("w", kb, lp, sp, library.OriginUpload, "W")
	if err != nil {
		t.Fatal(err)
	}
	code, b := e.do("GET", "/api/v1/pieces/"+p.ID+"/work", nil)
	var w piano.Work
	json.Unmarshal(b, &w)
	if code != 200 || w.Notes == 0 || w.HoldS <= 0 || w.Level == "" {
		t.Fatalf("work: %d %s", code, b)
	}
	if code, _ := e.do("GET", "/api/v1/pieces/nosuch00/work", nil); code != 404 {
		t.Fatalf("unknown piece: %d", code)
	}
}

// A note too loud for its key stops the real player ("PROGRAM ERROR AT
// ADDRESS BEDA", 2026-11-27). The simulator does the same. Up next goes on
// after it, and with strike limits the note plays at the key's limit, so
// the piece plays to its end.
func TestStrikeLimitsAndProgramError(t *testing.T) {
	e := newEnv(t)
	e.in.StrikeLimit = 400 // the phrase's notes are 300 to 520: some too loud
	add := func(name string, seconds int, soft bool) string {
		perf := sim.Phrase(uint32(seconds * se.TicksPerSecond))
		if soft {
			for i := range perf.KB.Events {
				if perf.KB.Events[i].On {
					perf.KB.Events[i].Vel = 500
				}
			}
		}
		kb, lp, sp, _ := perf.Encode()
		p, _, err := e.lib.AddSet(name, kb, lp, sp, library.OriginUpload, name)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	loud, soft := add("loud", 6, false), add("soft", 4, true)
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"piece": loud}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	e.waitState("playing")
	if code, b := e.do("POST", "/api/v1/queue", map[string]any{"piece": soft}); code != 200 {
		t.Fatalf("queue: %d %s", code, b)
	}
	// The loud piece stops with the program error; the queued one plays.
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == soft })
	e.waitState("idle")

	// With limits, the same piece plays to its end.
	var limits [128]uint16
	for k := range limits {
		limits[k] = 400
	}
	e.deck.SetStrikeLimits(&limits)
	e.do("POST", "/api/v1/deck/play", map[string]any{"piece": loud})
	e.waitState("playing")
	start := time.Now()
	e.waitState("idle")
	// 6 s of music at the simulator's speed; the error came 1 s in.
	if d, full := time.Since(start), time.Duration(float64(6*time.Second)/e.in.Speed); d < full*7/10 {
		t.Fatalf("the piece stopped after %v of %v; it should have played to its end", d, full)
	}
}

// Next with something up next, and playing an item of Up next directly.
func TestUpNextSkip(t *testing.T) {
	e := newEnv(t)
	// Distinct pieces: phrases of different lengths.
	var ids []string
	for i := range 3 {
		kb, lp, sp, _ := sim.Phrase(uint32((20 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("u%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("U %d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	e.do("POST", "/api/v1/deck/play", map[string]any{"piece": ids[0]})
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[0] })
	if code, _ := e.do("POST", "/api/v1/deck/next", nil); code != 409 {
		t.Fatalf("next with nothing up next: %d", code)
	}
	e.do("POST", "/api/v1/queue", map[string]any{"piece": ids[1]})
	e.do("POST", "/api/v1/queue", map[string]any{"piece": ids[2]})
	if code, b := e.do("POST", "/api/v1/deck/next", nil); code != 202 {
		t.Fatalf("next: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[1] })
	if _, b := e.do("GET", "/api/v1/queue", nil); strings.Contains(string(b), ids[1]) || !strings.Contains(string(b), ids[2]) {
		t.Fatalf("up next after next: %s", b)
	}
	if code, _ := e.do("POST", "/api/v1/queue/0/play?kind=piece&id=nosuch&interrupt=1", nil); code != 404 {
		t.Fatalf("stale item: %d", code)
	}
	if code, b := e.do("POST", "/api/v1/queue/0/play?interrupt=1&kind=piece&id="+ids[2], nil); code != 202 {
		t.Fatalf("play item: %d %s", code, b)
	}
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == ids[2] })
	if _, b := e.do("GET", "/api/v1/queue", nil); strings.Contains(string(b), `"kind"`) {
		t.Fatalf("up next should be empty: %s", b)
	}
}

// Play history: each piece that starts playing, once (a seek adds
// nothing), newest first; entries can be deleted, or all cleared.
func TestPlayHistory(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for i := range 2 {
		kb, lp, sp, _ := sim.Phrase(uint32((20 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("h%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("H %d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	type entries struct {
		Entries []historyEntry `json:"entries"`
	}
	get := func() []historyEntry {
		_, b := e.do("GET", "/api/v1/history", nil)
		var r entries
		json.Unmarshal(b, &r)
		return r.Entries
	}
	for _, id := range ids {
		e.do("POST", "/api/v1/deck/play", map[string]any{"piece": id, "interrupt": true})
		waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == id })
	}
	e.do("POST", "/api/v1/deck/seek", map[string]any{"piece": ids[1], "position_ms": 8000})
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && len(s.Tracks) == 1 && s.Tracks[0].FromMs > 0 })
	time.Sleep(200 * time.Millisecond)
	h := get()
	if len(h) != 2 || h[0].Piece != ids[1] || h[1].Piece != ids[0] || h[0].Title != "H 1" {
		t.Fatalf("history: %+v", h)
	}
	if code, _ := e.do("DELETE", "/api/v1/history/nosuch", nil); code != 404 {
		t.Fatalf("unknown entry: %d", code)
	}
	if code, _ := e.do("DELETE", "/api/v1/history/"+h[1].ID, nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if h = get(); len(h) != 1 || h[0].Piece != ids[1] {
		t.Fatalf("after delete: %+v", h)
	}
	if code, _ := e.do("DELETE", "/api/v1/history", nil); code != 200 || len(get()) != 0 {
		t.Fatalf("clear: %d", code)
	}
}

// An album played through is one group in the history; a single piece
// after it is its own; a group can be deleted whole.
func TestPlayHistoryGroups(t *testing.T) {
	e := newEnv(t)
	for i, name := range []string{"Gould19550616-Bach_GV01Aria-Steinway_SED519960-SE",
		"Gould19550616-Bach_GV02Var1-Steinway_SED519960-SE", "Gould19550616-Bach_GV03Var2-Steinway_SED519960-SE"} {
		kb, lp, sp, _ := sim.Phrase(uint32((20 + i) * se.TicksPerSecond)).Encode()
		if r := e.upload(map[string][]byte{name + ".kb": kb, name + ".lp": lp, name + ".sp": sp}); len(r.Added) != 1 {
			t.Fatalf("upload %s: %+v", name, r)
		}
	}
	kb, lp, sp, _ := sim.Phrase(uint32(25 * se.TicksPerSecond)).Encode()
	single, _, _ := e.lib.AddSet("single", kb, lp, sp, library.OriginUpload, "Single")
	album := "Bach: The Goldberg Variations (Glenn Gould, 1955)"
	e.do("POST", "/api/v1/deck/play", map[string]any{"album": album, "interrupt": true})
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Collection != nil })
	for i := 1; i <= 2; i++ {
		e.do("POST", "/api/v1/deck/next", nil)
		waitFor(t, e, func(s deck.Status) bool {
			return s.State == "playing" && s.Collection != nil && s.Collection.Start == i
		})
	}
	e.do("POST", "/api/v1/deck/play", map[string]any{"piece": single.ID, "interrupt": true})
	waitFor(t, e, func(s deck.Status) bool { return s.State == "playing" && s.Piece != nil && s.Piece.ID == single.ID })
	time.Sleep(200 * time.Millisecond)
	var r struct {
		Entries []historyEntry `json:"entries"`
	}
	_, b := e.do("GET", "/api/v1/history", nil)
	json.Unmarshal(b, &r)
	h := r.Entries
	if len(h) != 4 || h[0].Piece != single.ID || h[0].Group != "" {
		t.Fatalf("history: %+v", h)
	}
	g := h[1].Group
	for _, en := range h[1:] {
		if en.Group == "" || en.Group != g || en.FromKind != "album" || en.FromID != album {
			t.Fatalf("album entries not one group: %+v", h)
		}
	}
	if code, _ := e.do("DELETE", "/api/v1/history/"+g+"?group=1", nil); code != 200 {
		t.Fatalf("delete group: %d", code)
	}
	_, b = e.do("GET", "/api/v1/history", nil)
	json.Unmarshal(b, &r)
	if len(r.Entries) != 1 || r.Entries[0].Piece != single.ID {
		t.Fatalf("after deleting the group: %+v", r.Entries)
	}
}

// History entries from before groups are grouped when the file is read.
func TestHistoryOldEntriesGrouped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	at := time.Date(2026, 11, 27, 11, 0, 0, 0, time.UTC)
	old := []historyEntry{
		{ID: "a", At: at, Piece: "p1", FromKind: "album", FromID: "G"},
		{ID: "b", At: at.Add(2 * time.Minute), Piece: "p2", FromKind: "album", FromID: "G"},
		{ID: "c", At: at.Add(4 * time.Minute), Piece: "p3"},
		{ID: "d", At: at.Add(6 * time.Minute), Piece: "p1", FromKind: "album", FromID: "H"},
	}
	b, _ := json.Marshal(old)
	os.WriteFile(path, b, 0o644)
	h := &history{path: path}
	got := h.list() // newest first
	if got[3].Group != "a" || got[2].Group != "a" || got[1].Group != "" || got[0].Group != "d" {
		t.Fatalf("groups: %+v", got)
	}
}

// The logo at the top: uploaded, served (an SVG with no script allowed),
// refused when not a picture, removed.
func TestHeaderLogo(t *testing.T) {
	e := newEnv(t)
	put := func(body string) (int, []byte) {
		req, _ := http.NewRequest("PUT", e.srv.URL+"/api/v1/settings/logo", strings.NewReader(body))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}
	if code, _ := put("hello"); code != 400 {
		t.Fatalf("not a picture: %d", code)
	}
	if code, b := put(`<svg xmlns="http://www.w3.org/2000/svg"><text>X</text></svg>`); code != 200 || !strings.Contains(string(b), `"header_logo":true`) {
		t.Fatalf("upload: %d %s", code, b)
	}
	resp, err := http.Get(e.srv.URL + "/api/v1/settings/logo")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/svg+xml" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("served: %d %v", resp.StatusCode, resp.Header)
	}
	if code, b := e.do("PUT", "/api/v1/settings", map[string]string{"header_name": "Steinway & Sons"}); code != 200 || !strings.Contains(string(b), "Steinway") {
		t.Fatalf("name: %d %s", code, b)
	}
	if code, b := e.do("DELETE", "/api/v1/settings/logo", nil); code != 200 || strings.Contains(string(b), "header_logo") {
		t.Fatalf("remove: %d %s", code, b)
	}
	if code, _ := e.do("GET", "/api/v1/settings/logo", nil); code != 404 {
		t.Fatalf("after removing: %d", code)
	}
}
