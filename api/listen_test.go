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
