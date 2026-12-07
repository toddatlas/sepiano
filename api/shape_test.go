package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"sepiano/backup"
	"sepiano/deck"
	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
	"sepiano/sim"
)

// shapeEnv is a simulated piano with an album of two converted pieces and
// one native SE recording, and a converted piece in no album.
type shapeEnv struct {
	*env
	played   chan *se.KB
	cd1, cd2 string // the album's converted pieces (tracks 1 and 2)
	native   string // its SE recording (track 3)
	loose    string // a converted piece in no album
	middle   uint16 // the album's middle as recorded
}

// The velocities the converted pieces are recorded with: soft to loud, a
// silent press (700) and a press with no hammer reading (0) among them.
var shapeVels = []uint16{30, 45, 60, 80, 91, 110, 150, 200, 260, 330, 700, 0}

const shapeAlbum = "Test CD (transcribed)"

func newShapeEnv(t *testing.T) *shapeEnv {
	e := &shapeEnv{env: newEnv(t), played: make(chan *se.KB, 4)}
	e.in.Played = func(kb *se.KB) { e.played <- kb }
	e.cd1 = e.add("cd1", 8, library.GradeTranscribed, shapeAlbum, 1, shapeVels)
	e.cd2 = e.add("cd2", 9, library.GradeTranscribed, shapeAlbum, 2, shapeVels)
	e.native = e.add("native", 10, library.GradeNative, shapeAlbum, 3, shapeVels)
	e.loose = e.add("loose", 11, library.GradeTranscribed, "", 0, shapeVels)
	// The middle of the converted tracks' audible notes, as recorded.
	var h piano.Histogram
	for _, id := range []string{e.cd1, e.cd2} {
		perf, err := se.Load(e.lib.Dir() + "/" + id)
		if err != nil {
			t.Fatal(err)
		}
		h.Add(perf.KB)
	}
	e.middle = h.Anchors().Median
	return e
}

// add adds a piece of the collection "My CDs (transcribed)", its notes at
// vels in turn.
func (e *shapeEnv) add(name string, seconds int, grade, album string, track int, vels []uint16) string {
	e.t.Helper()
	perf := sim.Phrase(uint32(seconds * se.TicksPerSecond))
	i := 0
	for j := range perf.KB.Events {
		if ev := &perf.KB.Events[j]; ev.On && !ev.Filler() {
			ev.Vel = vels[i%len(vels)]
			i++
		}
	}
	kb, lp, sp, _ := perf.Encode()
	origin := library.OriginMIDI
	if grade == library.GradeNative {
		origin = library.OriginUpload
	}
	p, _, err := e.lib.AddSet(name, kb, lp, sp, origin, name)
	if err != nil {
		e.t.Fatal(err)
	}
	col := "My CDs (transcribed)"
	if _, err := e.lib.Update(p.ID, library.Patch{Grade: &grade, Collection: &col, Album: &album, Track: &track}); err != nil {
		e.t.Fatal(err)
	}
	return p.ID
}

func shapePath(album string) string { return "/api/v1/albums/" + url.PathEscape(album) + "/shape" }

// play plays body, and returns the velocities the piano received by track,
// and the status once it plays.
func (e *shapeEnv) play(body map[string]any) ([][]uint16, deck.Status) {
	e.t.Helper()
	body["interrupt"] = true
	if code, b := e.do("POST", "/api/v1/deck/play", body); code != 202 {
		e.t.Fatalf("play: %d %s", code, b)
	}
	var kb *se.KB
	select {
	case kb = <-e.played:
	case <-time.After(10 * time.Second):
		e.t.Fatal("nothing played")
	}
	st := e.waitState("playing")
	tracks := make([][]uint16, max(len(st.Tracks), 1))
	for _, ev := range kb.Events {
		if !ev.On || ev.Filler() {
			continue
		}
		i := 0
		for j, t := range st.Tracks {
			if int64(ev.Tick)*1000/se.TicksPerSecond >= t.StartMs {
				i = j
			}
		}
		tracks[i] = append(tracks[i], ev.Vel)
	}
	e.do("POST", "/api/v1/deck/stop", nil)
	e.waitState("idle")
	return tracks, st
}

// recorded is a piece's velocities as recorded.
func (e *shapeEnv) recorded(id string) []uint16 {
	e.t.Helper()
	perf, err := se.Load(e.lib.Dir() + "/" + id)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []uint16
	for _, ev := range perf.KB.Events {
		if ev.On && !ev.Filler() {
			out = append(out, ev.Vel)
		}
	}
	return out
}

func (e *shapeEnv) putShape(album string, body any) (int, shapeView) {
	e.t.Helper()
	code, b := e.do("PUT", shapePath(album), body)
	var v shapeView
	json.Unmarshal(b, &v)
	return code, v
}

// expect checks that the piano received each velocity shaped by sh (as it
// is if nil): silent presses untouched, the notes' order kept, none louder
// than the guard.
func expect(t *testing.T, what string, got, rec []uint16, sh *piano.Shape, middle uint16) {
	t.Helper()
	if len(got) != len(rec) || len(got) == 0 {
		t.Fatalf("%s: %d notes received, %d recorded", what, len(got), len(rec))
	}
	for i := range rec {
		want := rec[i]
		if sh != nil {
			want = sh.Velocity(rec[i], middle)
		}
		if got[i] != want {
			t.Fatalf("%s: note %d recorded %d, received %d, want %d", what, i, rec[i], got[i], want)
		}
		if (rec[i] == 0 || rec[i] >= piano.SilentVelocity) && got[i] != rec[i] {
			t.Fatalf("%s: a silent press %d became %d", what, rec[i], got[i])
		}
		for j := range rec {
			audible := func(v uint16) bool { return v > 0 && v < piano.SilentVelocity }
			if audible(rec[i]) && audible(rec[j]) && rec[i] < rec[j] && got[i] > got[j] {
				t.Fatalf("%s: order lost: %d < %d became %d > %d", what, rec[i], rec[j], got[i], got[j])
			}
		}
	}
}

// An album's contrast and loudness reach the piano for its converted
// pieces, alone, as the album and in a play list; never for its SE
// recording; and 100% and 0 put it back as it was.
func TestShapeAnAlbum(t *testing.T) {
	e := newShapeEnv(t)
	rec1, rec2, recN, recL := e.recorded(e.cd1), e.recorded(e.cd2), e.recorded(e.native), e.recorded(e.loose)

	code, b := e.do("GET", shapePath(shapeAlbum), nil)
	var v shapeView
	json.Unmarshal(b, &v)
	if code != 200 || v.Shaped || v.Contrast != 100 || v.Loudness != 0 || v.Converted != 2 || v.Native != 1 || v.Middle != nil ||
		v.Limits.MinContrast != 50 || v.Limits.MaxContrast != 200 {
		t.Fatalf("as it is: %d %s", code, b)
	}

	// As it is: the piano gets the notes as recorded (none below the guard).
	tr, st := e.play(map[string]any{"album": shapeAlbum})
	if st.Shaped || len(tr) != 3 {
		t.Fatalf("unshaped album: shaped %v, %d tracks", st.Shaped, len(tr))
	}
	expect(t, "as it is", tr[0], rec1, nil, 0)

	// Wider: twice the range around the middle.
	code, v = e.putShape(shapeAlbum, map[string]int{"contrast": 200})
	if code != 200 || !v.Shaped || v.Contrast != 200 || v.Middle == nil || *v.Middle != int(e.middle) {
		t.Fatalf("contrast 200: %d %+v (middle %d)", code, v, e.middle)
	}
	wide := piano.Shape{Contrast: 200}
	tr, st = e.play(map[string]any{"album": shapeAlbum})
	if !st.Shaped || st.ShapedAlbum != shapeAlbum {
		t.Fatalf("shaped album: %v %q", st.Shaped, st.ShapedAlbum)
	}
	expect(t, "album, track 1", tr[0], rec1, &wide, e.middle)
	expect(t, "album, track 2", tr[1], rec2, &wide, e.middle)
	expect(t, "album, its SE recording", tr[2], recN, nil, 0)

	// Alone: shaped; the SE recording alone: not.
	tr, st = e.play(map[string]any{"piece": e.cd2})
	expect(t, "a track alone", tr[0], rec2, &wide, e.middle)
	if !st.Shaped {
		t.Fatal("a track alone: not shown as shaped")
	}
	tr, st = e.play(map[string]any{"piece": e.native})
	expect(t, "the SE recording alone", tr[0], recN, nil, 0)
	if st.Shaped {
		t.Fatal("the SE recording alone: shown as shaped")
	}

	// In a play list: only the album's converted piece.
	if code, b := e.do("POST", "/api/v1/playlists", map[string]any{"name": "Mixed", "pieces": []string{e.loose, e.cd1}}); code != 201 {
		t.Fatalf("play list: %d %s", code, b)
	}
	_, b = e.do("GET", "/api/v1/playlists", nil)
	var pls struct{ Playlists []library.PlaylistSummary }
	json.Unmarshal(b, &pls)
	tr, _ = e.play(map[string]any{"playlist": pls.Playlists[0].ID})
	expect(t, "play list, a piece in no album", tr[0], recL, nil, 0)
	expect(t, "play list, the album's piece", tr[1], rec1, &wide, e.middle)

	// Narrower and softer.
	code, v = e.putShape(shapeAlbum, map[string]int{"contrast": 50, "loudness": -3})
	if code != 200 || v.Contrast != 50 || v.Loudness != -3 {
		t.Fatalf("contrast 50, loudness -3: %d %+v", code, v)
	}
	narrow := piano.Shape{Contrast: 50, Loudness: -3}
	tr, _ = e.play(map[string]any{"piece": e.cd1})
	expect(t, "narrower and softer", tr[0], rec1, &narrow, e.middle)

	// Louder only: either may be left out.
	code, v = e.putShape(shapeAlbum, map[string]int{"contrast": 100, "loudness": 4})
	if code != 200 || v.Contrast != 100 || v.Loudness != 4 || !v.Shaped {
		t.Fatalf("louder: %d %+v", code, v)
	}
	louder := piano.Shape{Loudness: 4}
	tr, _ = e.play(map[string]any{"piece": e.cd1})
	expect(t, "louder", tr[0], rec1, &louder, e.middle)
	_, b = e.do("GET", "/api/v1/shapes", nil)
	if !strings.Contains(string(b), shapeAlbum) {
		t.Fatalf("shapes: %s", b)
	}

	// Reset: as recorded again, and no longer listed.
	code, v = e.putShape(shapeAlbum, map[string]int{"contrast": 100, "loudness": 0})
	if code != 200 || v.Shaped {
		t.Fatalf("reset: %d %+v", code, v)
	}
	tr, st = e.play(map[string]any{"album": shapeAlbum})
	expect(t, "reset", tr[0], rec1, nil, 0)
	if st.Shaped {
		t.Fatal("reset: still shown as shaped")
	}
	if _, b = e.do("GET", "/api/v1/shapes", nil); strings.Contains(string(b), shapeAlbum) {
		t.Fatalf("reset album still listed: %s", b)
	}

	// Refused: out of range, no such album, an album of SE recordings only.
	if code, _ := e.putShape(shapeAlbum, map[string]int{"contrast": 300}); code != 400 {
		t.Fatalf("contrast 300%%: %d", code)
	}
	if code, _ := e.putShape(shapeAlbum, map[string]int{"loudness": 9}); code != 400 {
		t.Fatalf("loudness 9: %d", code)
	}
	if code, _ := e.putShape("No such album", map[string]int{"contrast": 150}); code != 404 {
		t.Fatalf("no such album: %d", code)
	}
	zenph, seAlbum := library.GradeNative, "Zenph album"
	one := 1
	e.lib.Update(e.native, library.Patch{Album: &seAlbum, Track: &one, Grade: &zenph})
	if code, b := e.do("PUT", shapePath(seAlbum), map[string]int{"contrast": 150}); code != 409 {
		t.Fatalf("an album of SE recordings: %d %s", code, b)
	}
}

// Set while the album plays, the shaping is used at once: the status says
// so, the album's page says it is playing, and the notes not yet sent take
// it (the deck asks for each note as it is sent: deck.TestShapeReachesNotesNotYetSent).
func TestShapeWhilePlaying(t *testing.T) {
	e := newShapeEnv(t)
	if code, b := e.do("POST", "/api/v1/deck/play", map[string]any{"album": shapeAlbum}); code != 202 {
		t.Fatalf("play: %d %s", code, b)
	}
	<-e.played
	if st := e.waitState("playing"); st.Shaped {
		t.Fatal("shaped before any shaping")
	}
	code, v := e.putShape(shapeAlbum, map[string]int{"contrast": 150, "loudness": 1})
	if code != 200 || !v.Shaped || !v.Playing {
		t.Fatalf("set while playing: %d %+v", code, v)
	}
	if st := e.status(); !st.Shaped || st.ShapedAlbum != shapeAlbum {
		t.Fatalf("status after the change: %v %q", st.Shaped, st.ShapedAlbum)
	}
	e.putShape(shapeAlbum, map[string]int{"contrast": 100, "loudness": 0})
	if st := e.status(); st.Shaped {
		t.Fatal("status after the reset: still shaped")
	}
	e.do("POST", "/api/v1/deck/stop", nil)
	e.waitState("idle")
	if _, v := e.putShape(shapeAlbum, map[string]int{"contrast": 150}); v.Playing {
		t.Fatal("playing, with the piano idle")
	}
}

// The shaping comes after the loudness map (and the fit): it works on the
// velocities as mapped, around the album's middle as mapped.
func TestShapeAfterTheLoudnessMap(t *testing.T) {
	e := newShapeEnv(t)
	// Louder pieces in the collection: its middle is louder than the
	// album's, so the map moves the album's middle too.
	for i, name := range []string{"loud1", "loud2", "loud3"} {
		e.add(name, 12+i, library.GradeTranscribed, "", 0, []uint16{35, 40, 50, 60})
	}
	if code, b := e.do("POST", "/api/v1/loudness/measure?collection="+url.QueryEscape("My CDs (transcribed)"), nil); code != 202 {
		t.Fatalf("measure: %d %s", code, b)
	}
	var view struct{ Collections []loudnessView }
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
	m, err := piano.NewLoudnessMap(view.Collections[0].Anchors, piano.Native)
	if err != nil || !view.Collections[0].On {
		t.Fatalf("map: %v %+v", err, view.Collections[0])
	}
	code, v := e.putShape(shapeAlbum, map[string]int{"contrast": 200})
	mid := piano.AsPlayed(e.middle, m, piano.Fit{})
	if code != 200 || v.Middle == nil || *v.Middle != int(mid) || mid == e.middle {
		t.Fatalf("middle as played: %d %+v, want %d (recorded %d)", code, v, mid, e.middle)
	}
	rec := e.recorded(e.cd1)
	mapped := make([]uint16, len(rec))
	for i, x := range rec {
		mapped[i] = m.Velocity(x)
		if mapped[i] > 0 && mapped[i] < piano.SilentVelocity {
			mapped[i] = max(mapped[i], piano.ConvertedLoudest) // the guard, in the file
		}
	}
	tr, _ := e.play(map[string]any{"piece": e.cd1})
	sh := piano.Shape{Contrast: 200}
	expect(t, "mapped, then shaped", tr[0], mapped, &sh, mid)
}

// A job's plan reads the shapes as they are at each note.
func TestShapePlanReadsTheShapesNow(t *testing.T) {
	st := &shapeState{}
	empty := piano.Shapes{Albums: map[string]piano.Shape{}}
	st.cur.Store(&empty)
	pl := &shapePlan{st: st, starts: []uint32{0, 8000}, tracks: []shapeTrack{{album: "A"}, {}}}
	if got := pl.Velocity(100, 200); got != 200 {
		t.Fatalf("unshaped: %d", got)
	}
	shaped := piano.Shapes{Albums: map[string]piano.Shape{"A": {Contrast: 200, Middle: 100, Tracks: 1}}}
	st.cur.Store(&shaped)
	if got := pl.Velocity(100, 200); got != 400 {
		t.Fatalf("shaped: %d, want 400", got)
	}
	if got := pl.Velocity(9000, 200); got != 200 {
		t.Fatalf("the second track, in no album: %d", got)
	}
	if pl.Shaped(0) != "A" || pl.Shaped(1) != "" || pl.Shaped(5) != "" {
		t.Fatalf("shaped: %q %q", pl.Shaped(0), pl.Shaped(1))
	}
}

// shapes.json is in the data backup, and restored only on a Pi that has
// none.
func TestShapesInDataBackup(t *testing.T) {
	e := newShapeEnv(t)
	if code, v := e.putShape(shapeAlbum, map[string]int{"contrast": 140, "loudness": -2}); code != 200 || !v.Shaped {
		t.Fatalf("shape: %d %+v", code, v)
	}
	resp, err := http.Get(e.srv.URL + "/api/v1/backup?part=data")
	if err != nil {
		t.Fatal(err)
	}
	dataZip, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	a, err := backup.Open(bytes.NewReader(dataZip), int64(len(dataZip)))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(a.Paths(), "shapes.json") {
		t.Fatalf("the data part lacks shapes.json: %v", a.Paths())
	}
	restore := func(e *env) restoreReport {
		t.Helper()
		resp, err := http.Post(e.srv.URL+"/api/v1/backup/restore", "application/zip", bytes.NewReader(dataZip))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var rep restoreReport
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || json.Unmarshal(body, &rep) != nil || len(rep.Errors) > 0 {
			t.Fatalf("restore: %d %s", resp.StatusCode, body)
		}
		return rep
	}
	listed := func(e *env) string {
		_, b := e.do("GET", "/api/v1/shapes", nil)
		return string(b)
	}

	// A fresh Pi: put back.
	f := newEnv(t)
	if rep := restore(f); !slices.Contains(rep.Restored, "shapes.json") {
		t.Fatalf("not restored: %+v", rep)
	}
	if s := listed(f); !strings.Contains(s, shapeAlbum) || !strings.Contains(s, `"contrast":140`) || !strings.Contains(s, `"loudness":-2`) {
		t.Fatalf("restored shapes: %s", s)
	}

	// A Pi with its own: kept as it is.
	e.putShape(shapeAlbum, map[string]int{"contrast": 60, "loudness": 0})
	if rep := restore(e.env); slices.Contains(rep.Restored, "shapes.json") {
		t.Fatalf("replaced the shapes here: %+v", rep)
	}
	if s := listed(e.env); !strings.Contains(s, `"contrast":60`) {
		t.Fatalf("the shapes here changed: %s", s)
	}
}
