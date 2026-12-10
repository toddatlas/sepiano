package api

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"mime/multipart"
	"net/http"
	"os/exec"
	"testing"
	"time"

	"sepiano/edit"
	"sepiano/library"
	"sepiano/se"
	"sepiano/sim"
)

// wavOf renders a performance's notes as simple tones (a WAV file, mono,
// 22.05 kHz), starting lead seconds in.
func wavOf(perf *se.Performance, lead float64) []byte {
	const sr = 22050
	d := edit.FromPerformance(perf)
	n := int((lead + float64(d.End)/se.TicksPerSecond + 2) * sr)
	buf := make([]float64, n)
	for _, nt := range d.Notes {
		if nt.Vel == 0 || nt.Vel >= 640 {
			continue
		}
		f0 := 440 * math.Pow(2, float64(int(nt.Key)-69)/12)
		amp := 0.01 * 640 / float64(nt.Vel)
		on := lead + float64(nt.On)/se.TicksPerSecond
		off := lead + float64(nt.Off)/se.TicksPerSecond
		for i := int(on * sr); i < n; i++ {
			t := float64(i)/sr - on
			env := math.Exp(-t / 1.2)
			if tt := float64(i)/sr - off; tt > 0 {
				env *= math.Exp(-tt / 0.05)
			}
			if env < 1e-4 {
				break
			}
			v := 0.0
			for h := 1; h <= 5; h++ {
				v += math.Sin(2*math.Pi*float64(h)*f0*t) / float64(h)
			}
			buf[i] += amp * env * v
		}
	}
	var w bytes.Buffer
	w.WriteString("RIFF")
	binary.Write(&w, binary.LittleEndian, uint32(36+2*n))
	w.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(sr), uint32(sr * 2), uint16(2), uint16(16)} {
		binary.Write(&w, binary.LittleEndian, v)
	}
	w.WriteString("data")
	binary.Write(&w, binary.LittleEndian, uint32(2*n))
	for _, v := range buf {
		binary.Write(&w, binary.LittleEndian, int16(math.Max(-1, math.Min(1, v))*32000))
	}
	return w.Bytes()
}

func (e *env) postListen(fields map[string]string, name string, data []byte) (int, []byte) {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, k := range []string{"label", "kind", "id", "start"} {
		if v, ok := fields[k]; ok {
			mw.WriteField(k, v)
		}
	}
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	mw.Close()
	resp, err := http.Post(e.srv.URL+"/api/v1/listen", mw.FormDataContentType(), &buf)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	b.ReadFrom(resp.Body)
	return resp.StatusCode, b.Bytes()
}

// A recording of a piece, uploaded: kept, analysed while the piano is
// idle, its result found; compared with itself; deleted.
func TestListenAPI(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("FFmpeg is not installed")
	}
	e := newEnv(t)
	perf := sim.Phrase(20 * se.TicksPerSecond)
	kb, lp, sp, err := perf.Encode()
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := e.lib.AddSet("phrase", kb, lp, sp, library.OriginUpload, "A phrase")
	if err != nil {
		t.Fatal(err)
	}
	wav := wavOf(perf, 1.7)

	for _, bad := range []struct {
		fields map[string]string
		name   string
		code   int
	}{
		{map[string]string{"kind": "piece", "id": "nosuch"}, "r.wav", 404},
		{map[string]string{"id": p.ID}, "r.wav", 400},
		{map[string]string{"kind": "piece", "id": p.ID}, "r.txt", 400},
	} {
		if code, b := e.postListen(bad.fields, bad.name, wav); code != bad.code {
			t.Errorf("%v %s: %d %s, want %d", bad.fields, bad.name, code, b, bad.code)
		}
	}

	code, b := e.postListen(map[string]string{"label": "iPhone, 2 m", "kind": "piece", "id": p.ID, "start": "0"}, "take.wav", wav)
	var added struct{ Recording struct{ ID, Status string } }
	json.Unmarshal(b, &added)
	if code != 201 || added.Recording.ID == "" {
		t.Fatalf("upload: %d %s", code, b)
	}
	id := added.Recording.ID
	var got struct {
		Recording struct {
			Status, Error string
			Heard         float64
		}
		Result *struct {
			Tracks []struct {
				Found  bool
				Offset float64 `json:"offset_s"`
				Notes  int
			}
		}
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		_, b := e.do("GET", "/api/v1/listen/"+id, nil)
		json.Unmarshal(b, &got)
		if got.Recording.Status == "done" || got.Recording.Status == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not analysed: %s", b)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.Recording.Status != "done" || got.Result == nil || len(got.Result.Tracks) != 1 || !got.Result.Tracks[0].Found ||
		math.Abs(got.Result.Tracks[0].Offset-1.7) > 0.03 || got.Recording.Heard < 0.8 {
		t.Fatalf("result: %+v %+v", got.Recording, got.Result)
	}
	if code, b := e.do("GET", "/api/v1/listen", nil); code != 200 || !bytes.Contains(b, []byte(id)) {
		t.Errorf("list: %d %s", code, b)
	}
	code, b = e.do("GET", "/api/v1/listen/compare?a="+id+"&at=0&b="+id+"&bt=0", nil)
	var cmp struct {
		Compare struct {
			Matched int
			NotesA  int `json:"notes_a"`
		}
	}
	json.Unmarshal(b, &cmp)
	if code != 200 || cmp.Compare.Matched == 0 || cmp.Compare.Matched != cmp.Compare.NotesA {
		t.Errorf("compare with itself: %d %s", code, b)
	}
	if code, _ := e.do("GET", "/api/v1/listen/"+id+"/audio", nil); code != 200 {
		t.Errorf("audio: %d", code)
	}
	if code, _ := e.do("DELETE", "/api/v1/listen/"+id, nil); code != 200 {
		t.Errorf("delete: %d", code)
	}
	if code, _ := e.do("GET", "/api/v1/listen/"+id, nil); code != 404 {
		t.Errorf("after delete: %d", code)
	}
}

// The calibration test: made once into the library (hidden), recorded,
// analysed key by key; a second recording is compared with the first.
func TestCalibrationAPI(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("FFmpeg is not installed")
	}
	e := newEnv(t)
	var made struct {
		Piece   library.Piece
		Seconds float64
	}
	for range 2 {
		code, b := e.do("POST", "/api/v1/listen/calibration", nil)
		var m struct {
			Piece   library.Piece
			Seconds float64
		}
		json.Unmarshal(b, &m)
		if code != 200 || m.Piece.ID == "" || (made.Piece.ID != "" && m.Piece.ID != made.Piece.ID) {
			t.Fatalf("make: %d %s", code, b)
		}
		made = m
	}
	if !made.Piece.Hidden || made.Piece.Collection != "Calibration tests" || made.Seconds < 300 {
		t.Fatalf("the test piece: %+v, %.0f s", made.Piece, made.Seconds)
	}
	dir, base, _ := e.lib.Files(made.Piece.ID)
	perf, err := se.Load(dir + "/" + base)
	if err != nil {
		t.Fatal(err)
	}
	// The recording: C4 never sounds.
	played := *perf
	kb := *perf.KB
	kb.Events = nil
	for _, ev := range perf.KB.Events {
		if ev.Key != 60 {
			kb.Events = append(kb.Events, ev)
		}
	}
	played.KB = &kb
	wav := wavOf(&played, 1.5)

	type calResult struct {
		Recording struct{ Status, Error string }
		Result    *struct {
			Calibration *struct {
				Flagged  int
				Previous string
				Keys     []struct {
					Key   int
					Flags []string
				}
			}
		}
	}
	record := func() (string, calResult) {
		t.Helper()
		code, b := e.postListen(map[string]string{"kind": "piece", "id": made.Piece.ID}, "test.wav", wav)
		var added struct{ Recording struct{ ID string } }
		json.Unmarshal(b, &added)
		if code != 201 {
			t.Fatalf("upload: %d %s", code, b)
		}
		var got calResult
		deadline := time.Now().Add(120 * time.Second)
		for {
			_, b := e.do("GET", "/api/v1/listen/"+added.Recording.ID, nil)
			json.Unmarshal(b, &got)
			if got.Recording.Status == "done" || got.Recording.Status == "failed" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("not analysed: %s", b)
			}
			time.Sleep(200 * time.Millisecond)
		}
		if got.Result == nil || got.Result.Calibration == nil {
			t.Fatalf("no calibration figures: %+v", got.Recording)
		}
		return added.Recording.ID, got
	}
	first, a := record()
	silent := false
	for _, k := range a.Result.Calibration.Keys {
		if k.Key == 60 {
			for _, f := range k.Flags {
				silent = silent || f == "silent"
			}
		}
	}
	if !silent || a.Result.Calibration.Previous != "" {
		t.Fatalf("first test: C4 silent %v, previous %q", silent, a.Result.Calibration.Previous)
	}
	time.Sleep(1100 * time.Millisecond) // added a second later
	_, b := record()
	if b.Result.Calibration.Previous != first {
		t.Fatalf("second test compared with %q, want %q", b.Result.Calibration.Previous, first)
	}
	code, body := e.do("GET", "/api/v1/listen/calibration", nil)
	var view struct {
		Piece *library.Piece
		Tests []struct{ ID string }
	}
	json.Unmarshal(body, &view)
	if code != 200 || view.Piece == nil || view.Piece.ID != made.Piece.ID || len(view.Tests) != 2 {
		t.Fatalf("view: %d %s", code, body)
	}
}

// A recording is checked against what played when it was made: kept at its
// first analysis, used again however playback's settings change after.
func TestListenKeepsWhatPlayed(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("FFmpeg is not installed")
	}
	e := newEnv(t)
	perf := sim.Phrase(15 * se.TicksPerSecond)
	kb, lp, sp, err := perf.Encode()
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := e.lib.AddSet("phrase", kb, lp, sp, library.OriginUpload, "A phrase")
	if err != nil {
		t.Fatal(err)
	}
	coll := "Some collection"
	if _, err := e.lib.Update(p.ID, library.Patch{Collection: &coll}); err != nil {
		t.Fatal(err)
	}
	code, b := e.postListen(map[string]string{"kind": "piece", "id": p.ID}, "take.wav", wavOf(perf, 1.2))
	var added struct{ Recording struct{ ID string } }
	json.Unmarshal(b, &added)
	if code != 201 {
		t.Fatalf("upload: %d %s", code, b)
	}
	id := added.Recording.ID
	velocities := func() []int {
		t.Helper()
		var got struct {
			Recording struct{ Status string }
			Result    *struct{ Notes []struct{ V int } }
		}
		deadline := time.Now().Add(60 * time.Second)
		for {
			_, b := e.do("GET", "/api/v1/listen/"+id, nil)
			json.Unmarshal(b, &got)
			if got.Recording.Status == "done" && got.Result != nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("not analysed: %s", b)
			}
			time.Sleep(100 * time.Millisecond)
		}
		var v []int
		for _, n := range got.Result.Notes {
			v = append(v, n.V)
		}
		return v
	}
	before := velocities()
	// The collection played 30% harder from now on.
	if code, b := e.do("PUT", "/api/v1/fits", map[string]any{"on": true, "collections": map[string]any{coll: map[string]int{"speed": 30, "damper": 100, "soft": 100}}}); code != 200 {
		t.Fatalf("fit: %d %s", code, b)
	}
	if code, _ := e.do("POST", "/api/v1/listen/"+id+"/analyse", nil); code != 202 {
		t.Fatal("analyse again")
	}
	time.Sleep(200 * time.Millisecond)
	after := velocities()
	if len(before) == 0 || len(before) != len(after) {
		t.Fatalf("%d notes, then %d", len(before), len(after))
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("note %d asked %d, then %d: checked against today's settings, not what played", i, before[i], after[i])
		}
	}
	// A recording made now is checked against the new settings.
	code, b = e.postListen(map[string]string{"kind": "piece", "id": p.ID}, "take2.wav", wavOf(perf, 1.4))
	json.Unmarshal(b, &added)
	if code != 201 {
		t.Fatalf("upload: %d %s", code, b)
	}
	id = added.Recording.ID
	fresh := velocities()
	same := 0
	for i := range fresh {
		if i < len(before) && fresh[i] == before[i] {
			same++
		}
	}
	if same == len(fresh) {
		t.Fatal("a new recording was checked against the old settings")
	}
}
