package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The piano samples (docs/PIANO-SOUND.md): listed by set, served
// read-only from the data folder's sounds/, and nothing else.
func TestSounds(t *testing.T) {
	data := t.TempDir()
	put := func(rel, body string) {
		p := filepath.Join(data, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("sounds/steinway-b/NoSus/JHPiano_NoSus_Close_C#4_vl3_rr1.m4a", "note")
	put("sounds/steinway-b/NoSus/files.json", "[]")
	put("sounds/steinway-b/Rel/JHPiano_NoSusRel_Close_C#4_vl3_rr1.m4a", "release")
	put("sounds/empty/Rel/x.m4a", "no notes: not listed")
	put("settings.json", "{}")
	s := &Server{DataDir: data}
	m := http.NewServeMux()
	s.soundRoutes(m)
	srv := httptest.NewServer(m)
	defer srv.Close()
	get := func(path string) (int, http.Header, []byte) {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, b
	}

	code, _, b := get("/api/v1/sounds")
	var list struct{ Sets []soundSet }
	if err := json.Unmarshal(b, &list); code != 200 || err != nil {
		t.Fatalf("list: %d %s", code, b)
	}
	want := []soundSet{{Name: "steinway-b", Notes: []string{"JHPiano_NoSus_Close_C#4_vl3_rr1.m4a"}, Releases: []string{"JHPiano_NoSusRel_Close_C#4_vl3_rr1.m4a"}}}
	if !reflect.DeepEqual(list.Sets, want) {
		t.Fatalf("sets: %+v", list.Sets)
	}

	code, h, b := get("/sounds/steinway-b/NoSus/JHPiano_NoSus_Close_C%234_vl3_rr1.m4a")
	if code != 200 || string(b) != "note" || h.Get("Content-Type") != "audio/mp4" || h.Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("sample: %d %q %v", code, b, h)
	}
	for _, path := range []string{
		"/sounds/steinway-b/NoSus/files.json",              // not audio
		"/sounds/steinway-b/Other/x.m4a",                   // not a set's folder
		"/sounds/steinway-b/NoSus/..%2F..%2Fsettings.json", // out of the folder
		"/sounds/..%2Fsettings.json/NoSus/a.m4a",           // out of sounds/
		"/sounds/steinway-b/NoSus/missing.m4a",             // not there
		"/sounds/steinway-b/NoSus/",                        // no listing
	} {
		if code, _, _ := get(path); code != 404 {
			t.Errorf("%s: %d, want 404", path, code)
		}
	}
}
