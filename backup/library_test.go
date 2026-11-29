package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// dataFolder lays out a small data folder: recordings r1 and r2 (the
// owner's), library pieces a1…a4, settings and a table backup.
func dataFolder(t *testing.T) (string, func(rel, s string)) {
	t.Helper()
	data := t.TempDir()
	put := func(rel, s string) {
		p := filepath.Join(data, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"r1", "r2", "a1", "a2", "a3", "a4"} {
		for _, ext := range []string{".kb", ".lp", ".sp", ".json"} {
			put("library/"+id+ext, strings.Repeat(id+ext, 200))
		}
	}
	put("library/a1.mid", "midi")
	put("library/.index", "the library's index")
	put("playlists.json", "[]")
	put("settings.json", "{}")
	put("eeprom/20261123-214616-manual.lut", "table")
	put("programs/play.exe", "program")
	return data, put
}

func own(id string) bool { return strings.HasPrefix(id, "r") }

func open(t *testing.T, b []byte) *Archive {
	t.Helper()
	a, err := Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDataPart(t *testing.T) {
	data, _ := dataFolder(t)
	var buf bytes.Buffer
	m, err := WriteData(&buf, data, "test", time.Now(), own)
	if err != nil {
		t.Fatal(err)
	}
	a := open(t, buf.Bytes())
	got := strings.Join(a.Paths(), " ")
	want := "eeprom/20261123-214616-manual.lut library/r1.json library/r1.kb library/r1.lp library/r1.sp " +
		"library/r2.json library/r2.kb library/r2.lp library/r2.sp playlists.json programs/play.exe settings.json"
	if got != want || m.Pieces != 2 || m.Part != PartData || a.Manifest.Format != 2 {
		t.Fatalf("data part: %d pieces, part %q, format %d\n%s", m.Pieces, m.Part, a.Manifest.Format, got)
	}
	// A full backup is still format 1, for any version to read.
	buf.Reset()
	if m, _ := Write(&buf, data, "test", time.Now()); m.Format != 1 || m.Pieces != 6 {
		t.Fatalf("full: %+v", m)
	}
}

// libraryRun takes library parts until nothing is new, as the PC does,
// and returns them and the state at the end.
func libraryRun(t *testing.T, data string, have map[string]string, max int64) ([]*Archive, map[string]string) {
	t.Helper()
	var parts []*Archive
	for range 20 {
		lp, err := PlanLibrary(data, LibraryOptions{Version: "test", Now: time.Now(), Have: have, Own: own, MaxBytes: max})
		if err != nil {
			t.Fatal(err)
		}
		if lp.Empty() {
			return parts, have
		}
		var buf bytes.Buffer
		m, err := lp.Write(&buf)
		if err != nil {
			t.Fatal(err)
		}
		a := open(t, buf.Bytes())
		if a.Manifest.Part != PartLibrary || m.Remaining != lp.Remaining {
			t.Fatalf("manifest %+v", a.Manifest)
		}
		if have, err = a.State(); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, a)
	}
	t.Fatal("library parts never ended")
	return nil, nil
}

func TestLibraryParts(t *testing.T) {
	data, put := dataFolder(t)

	// The first run: every library piece, none of the owner's, no index.
	parts, state := libraryRun(t, data, nil, 0)
	if len(parts) != 1 {
		t.Fatalf("%d parts", len(parts))
	}
	got := strings.Join(parts[0].Paths(), " ")
	if strings.Contains(got, "r1") || strings.Contains(got, ".index") || !strings.Contains(got, "library/a1.mid") || len(parts[0].Paths()) != 17 {
		t.Fatalf("first part: %s", got)
	}
	if len(state) != 17 {
		t.Fatalf("state holds %d files", len(state))
	}
	if _, err := os.Stat(filepath.Join(data, sumsName)); err != nil {
		t.Fatal("no checksum cache:", err)
	}

	// Nothing changed: nothing to send.
	if parts, _ := libraryRun(t, data, state, 0); len(parts) != 0 {
		t.Fatal("unchanged library sent again")
	}

	// A star on a2 changes its details: the whole piece goes again. A new
	// piece a5 goes too; a3 deleted is reported.
	time.Sleep(20 * time.Millisecond)
	put("library/a2.json", `{"favorite":true}`)
	for _, ext := range []string{".kb", ".lp", ".sp", ".json"} {
		put("library/a5"+ext, "new "+ext)
		os.Remove(filepath.Join(data, "library", "a3"+ext))
	}
	parts, state2 := libraryRun(t, data, state, 0)
	if len(parts) != 1 {
		t.Fatalf("%d parts", len(parts))
	}
	got = strings.Join(parts[0].Paths(), " ")
	want := "library/a2.json library/a2.kb library/a2.lp library/a2.sp library/a5.json library/a5.kb library/a5.lp library/a5.sp"
	if got != want {
		t.Fatalf("second part: %s", got)
	}
	if rm := strings.Join(parts[0].Manifest.Removed, " "); rm != "library/a3.json library/a3.kb library/a3.lp library/a3.sp" {
		t.Fatalf("removed: %s", rm)
	}
	if _, ok := state2["library/a3.kb"]; ok || len(state2) != 17 {
		t.Fatalf("state after: %d files", len(state2))
	}
}

func TestLibraryPartsSplit(t *testing.T) {
	data, _ := dataFolder(t)
	// Each piece is about 4 KB: at most one or two per part.
	parts, state := libraryRun(t, data, nil, 5000)
	if len(parts) < 3 {
		t.Fatalf("%d parts", len(parts))
	}
	var all []string
	for i, a := range parts {
		if (a.Manifest.Remaining > 0) != (i < len(parts)-1) {
			t.Fatalf("part %d: %d remaining", i, a.Manifest.Remaining)
		}
		all = append(all, a.Paths()...)
	}
	sort.Strings(all)
	if len(all) != 17 || len(state) != 17 {
		t.Fatalf("%d files in the parts, %d in the state", len(all), len(state))
	}
	// A state from somewhere else is refused.
	if _, err := ReadState(strings.NewReader("hello")); err == nil {
		t.Fatal("a bad state was read")
	}
}
