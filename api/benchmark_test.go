package api

import (
	"encoding/json"
	"net/url"
	"testing"

	"sepiano/library"
	"sepiano/piano"
)

func (e *shapeEnv) loudnessOf(method, album string) (int, albumCheck) {
	e.t.Helper()
	code, b := e.do(method, "/api/v1/albums/"+url.PathEscape(album)+"/loudness", nil)
	var c albumCheck
	json.Unmarshal(b, &c)
	return code, c
}

// The check an album gets once its tracks are added: too loud, it is turned
// down, for the album and for each track alone; the owner's own setting,
// or putting it back as it is, is never touched.
func TestLoudnessCheckOnImport(t *testing.T) {
	e := newShapeEnv(t)
	loud := []uint16{38, 44, 50, 55, 60, 70}
	soft := []uint16{70, 90, 100, 120, 160, 200}
	one := e.add("loud1", 60, library.GradeTranscribed, "Loud CD", 1, loud)

	// Asking changes nothing.
	code, c := e.loudnessOf("GET", "Loud CD")
	if code != 200 || c.Verdict != piano.LoudnessTooLoud || c.Set || c.Loudness != 0 || c.Suggest >= 0 {
		t.Fatalf("GET: %d %+v", code, c)
	}
	want := c.Suggest
	code, c = e.loudnessOf("POST", "Loud CD")
	if code != 200 || !c.Set || c.Loudness != want || c.ByHand {
		t.Fatalf("POST: %d %+v", code, c)
	}
	_, b := e.do("GET", shapePath("Loud CD"), nil)
	var v shapeView
	json.Unmarshal(b, &v)
	if !v.Auto || !v.Shaped || v.Loudness != want || v.Contrast != 100 {
		t.Fatalf("the album's shaping: %+v", v)
	}
	// The track alone plays turned down, as the album does.
	sh := piano.Shape{Loudness: want}
	rec := e.recorded(one)
	for what, body := range map[string]map[string]any{"alone": {"piece": one}, "the album": {"album": "Loud CD"}} {
		tr, st := e.play(body)
		if !st.Shaped {
			t.Fatalf("%s: not shaped", what)
		}
		expect(t, what, tr[0], rec, &sh, 50)
	}
	// Again: nothing more to do. With softer tracks added it is worked out
	// again, and put back.
	if _, c = e.loudnessOf("POST", "Loud CD"); c.Set || c.Loudness != want {
		t.Fatalf("a second check: %+v", c)
	}
	e.add("soft1", 61, library.GradeTranscribed, "Loud CD", 2, soft)
	e.add("soft2", 62, library.GradeTranscribed, "Loud CD", 3, soft)
	if _, c = e.loudnessOf("POST", "Loud CD"); !c.Set || c.Loudness != 0 || c.Verdict == piano.LoudnessTooLoud || c.ByHand {
		t.Fatalf("with softer tracks: %+v", c)
	}

	// Set by hand: left alone.
	e.add("loud2", 63, library.GradeTranscribed, "By hand", 1, loud)
	if code, v = e.putShape("By hand", map[string]int{"loudness": -2}); code != 200 || v.Auto {
		t.Fatalf("by hand: %d %+v", code, v)
	}
	if _, c = e.loudnessOf("POST", "By hand"); c.Set || !c.ByHand || c.Loudness != -2 || c.Verdict != piano.LoudnessTooLoud {
		t.Fatalf("a check after setting by hand: %+v", c)
	}
	// Put back as it is by hand: left alone too.
	e.putShape("By hand", map[string]int{"loudness": 0})
	if _, c = e.loudnessOf("POST", "By hand"); c.Set || !c.ByHand || c.Loudness != 0 {
		t.Fatalf("a check after Reset: %+v", c)
	}

	// An album within Zenph's range is left as it is; no such album; one of
	// SE recordings only.
	e.add("fine", 64, library.GradeTranscribed, "Fine CD", 1, soft)
	if _, c = e.loudnessOf("POST", "Fine CD"); c.Set || c.Loudness != 0 || c.ByHand {
		t.Fatalf("an album in range: %+v", c)
	}
	if code, _ = e.loudnessOf("POST", "No such album"); code != 404 {
		t.Fatalf("no such album: %d", code)
	}
	e.add("se", 65, library.GradeNative, "SE only", 1, loud)
	if code, _ = e.loudnessOf("POST", "SE only"); code != 409 {
		t.Fatalf("SE only: %d", code)
	}
}
