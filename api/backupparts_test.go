package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"sepiano/backup"
	"sepiano/library"
	"sepiano/se"
	"sepiano/sim"
)

// The backup in two parts (docs/BACKUPS.md): the owner's data whole, the
// library only what is new; both restore, newest library part first.
func TestBackupParts(t *testing.T) {
	e := newEnv(t)
	var lib []string
	for i := range 3 {
		kb, lp, sp, _ := sim.Phrase(uint32((10 + i) * se.TicksPerSecond)).Encode()
		p, _, err := e.lib.AddSet(fmt.Sprintf("piece%d", i), kb, lp, sp, library.OriginUpload, fmt.Sprintf("Piece %d", i))
		if err != nil {
			t.Fatal(err)
		}
		lib = append(lib, p.ID)
	}
	kb, lp, sp, _ := sim.Phrase(20 * se.TicksPerSecond).Encode()
	take, _, err := e.lib.AddSet("take", kb, lp, sp, library.OriginRecorded, "My take")
	if err != nil {
		t.Fatal(err)
	}
	e.do("POST", "/api/v1/playlists", map[string]any{"name": "Evening", "pieces": []string{lib[0], take.ID}})

	get := func(path string) (*http.Response, []byte) {
		t.Helper()
		resp, err := http.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}
	resp, dataZip := get("/api/v1/backup?part=data&by=pc")
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), "sepiano-data-") {
		t.Fatalf("data part: %d %v", resp.StatusCode, resp.Header)
	}
	a, err := backup.Open(bytes.NewReader(dataZip), int64(len(dataZip)))
	if err != nil {
		t.Fatal(err)
	}
	if a.Manifest.Part != backup.PartData || a.Manifest.Pieces != 1 || !strings.Contains(strings.Join(a.Paths(), " "), "playlists.json") {
		t.Fatalf("data part holds %d pieces: %v", a.Manifest.Pieces, a.Paths())
	}
	if resp, _ := get("/api/v1/backup?part=library"); resp.StatusCode != 400 {
		t.Fatalf("part=library on GET: %d", resp.StatusCode)
	}

	libPart := func(state []byte) (*http.Response, []byte) {
		t.Helper()
		resp, err := http.Post(e.srv.URL+"/api/v1/backup/library?by=pc", "text/plain", bytes.NewReader(state))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}
	resp, libZip := libPart(nil)
	if resp.StatusCode != 200 || resp.Header.Get("X-Sepiano-Pieces") != "3" || resp.Header.Get("X-Sepiano-Remaining") != "0" {
		t.Fatalf("library part: %d %v", resp.StatusCode, resp.Header)
	}
	la, err := backup.Open(bytes.NewReader(libZip), int64(len(libZip)))
	if err != nil {
		t.Fatal(err)
	}
	if la.Manifest.Pieces != 3 || strings.Contains(strings.Join(la.Paths(), " "), take.ID) {
		t.Fatalf("library part: %v", la.Paths())
	}
	state, err := la.State()
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for p, s := range state {
		fmt.Fprintf(&sb, "%s  %s\n", s, p)
	}
	if resp, _ := libPart([]byte(sb.String())); resp.StatusCode != 204 {
		t.Fatalf("nothing new: %d", resp.StatusCode)
	}
	if resp, _ := libPart([]byte("not a state")); resp.StatusCode != 400 {
		t.Fatalf("a bad state: %d", resp.StatusCode)
	}

	// A star changes a piece's details: only that piece goes again.
	on := true
	if _, err := e.lib.Update(lib[1], library.Patch{Favorite: &on}); err != nil {
		t.Fatal(err)
	}
	resp, lib2 := libPart([]byte(sb.String()))
	if resp.StatusCode != 200 || resp.Header.Get("X-Sepiano-Pieces") != "1" {
		t.Fatalf("after a star: %d %v", resp.StatusCode, resp.Header)
	}

	_, b := e.do("GET", "/api/v1/backup/status", nil)
	var st struct {
		Last    *string `json:"last"`
		Part    string  `json:"part"`
		Pieces  int     `json:"pieces"`
		Library *struct {
			Pieces int    `json:"pieces"`
			By     string `json:"by"`
		} `json:"library"`
		OwnBytes  int64 `json:"own_bytes"`
		DataBytes int64 `json:"data_bytes"`
	}
	json.Unmarshal(b, &st)
	if st.Last == nil || st.Part != "data" || st.Pieces != 1 || st.Library == nil || st.Library.Pieces != 1 || st.Library.By != "pc" ||
		st.OwnBytes <= 0 || st.OwnBytes >= st.DataBytes {
		t.Fatalf("status: %s", b)
	}

	// A fresh Pi: the data part, then the library parts newest first.
	f := newEnv(t)
	for _, z := range [][]byte{dataZip, lib2, libZip} {
		resp, err := http.Post(f.srv.URL+"/api/v1/backup/restore", "application/zip", bytes.NewReader(z))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var rep restoreReport
		if resp.StatusCode != 200 || json.Unmarshal(body, &rep) != nil || len(rep.Errors) > 0 {
			t.Fatalf("restore: %d %s", resp.StatusCode, body)
		}
	}
	for _, id := range append(lib, take.ID) {
		if _, err := f.lib.Get(id); err != nil {
			t.Fatalf("%s not restored", id)
		}
	}
	if p, _ := f.lib.Get(lib[1]); !p.Favorite {
		t.Fatal("the newest details were not the ones restored")
	}
	if _, b := f.do("GET", "/api/v1/playlists", nil); !strings.Contains(string(b), "Evening") {
		t.Fatalf("play list not restored: %s", b)
	}
}
