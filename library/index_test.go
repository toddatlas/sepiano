package library

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"
)

// indexed opens a library that keeps its index, closed when the test ends.
func indexed(t *testing.T, dir string) *Library {
	t.Helper()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l.KeepIndex()
	t.Cleanup(func() { l.Close() })
	return l
}

// addPieces adds n short pieces with distinct performances.
func addPieces(t *testing.T, l *Library, n int) []Piece {
	t.Helper()
	var out []Piece
	for i := range n {
		kb, lp, sp := set(t, 2+i)
		p, dup, err := l.AddSet(fmt.Sprintf("Composer%02d_Piece%02d", i%3, i), kb, lp, sp, OriginUpload, "")
		if err != nil || dup {
			t.Fatal(err, dup)
		}
		out = append(out, p)
	}
	return out
}

// snapshot is a library's pieces, sorted, without their search keys.
func snapshot(l *Library) []Piece {
	ps := l.List(Filter{Hidden: "all"})
	for i := range ps {
		ps[i].keys = nil
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].ID < ps[j].ID })
	return ps
}

func TestIndexWrittenAndRead(t *testing.T) {
	dir := t.TempDir()
	l := indexed(t, dir)
	ps := addPieces(t, l, 5)
	title := "Renamed"
	if _, err := l.Update(ps[2].ID, Patch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	want := snapshot(l)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "library", indexName)); err != nil {
		t.Fatal("no index after Close:", err)
	}
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !m.idxOnDisk {
		t.Fatal("the library was read from the .json files, not the index")
	}
	if got := snapshot(m); !reflect.DeepEqual(got, want) {
		t.Fatalf("from the index:\n%+v\nwant\n%+v", got, want)
	}
	if got := m.List(Filter{Q: "renamed"}); len(got) != 1 || got[0].ID != ps[2].ID {
		t.Fatalf("search after reading the index: %+v", got)
	}
}

func TestIndexGoesBeforeAnyChange(t *testing.T) {
	dir := t.TempDir()
	l := indexed(t, dir)
	ps := addPieces(t, l, 3)
	if err := l.saveIndex(true); err != nil {
		t.Fatal(err)
	}
	idx := filepath.Join(dir, "library", indexName)
	if _, err := os.Stat(idx); err != nil {
		t.Fatal(err)
	}
	// Any change takes the index away at once: a power cut now must not
	// leave an index older than the files.
	on := true
	for _, change := range []func() error{
		func() error { _, err := l.Update(ps[0].ID, Patch{Favorite: &on}); return err },
		func() error { return l.Delete(ps[1].ID) },
		func() error {
			kb, lp, sp := set(t, 40)
			_, _, err := l.AddSet("Another", kb, lp, sp, OriginUpload, "")
			return err
		},
	} {
		if err := l.saveIndex(true); err != nil {
			t.Fatal(err)
		}
		if err := change(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(idx); !os.IsNotExist(err) {
			t.Fatal("the index survived a change:", err)
		}
	}
	// Opened again (as after a power cut): read from the files.
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.idxOnDisk || len(snapshot(m)) != 3 {
		t.Fatalf("on disk %v, %d pieces", m.idxOnDisk, len(snapshot(m)))
	}
}

func TestIndexMustMatchTheFolder(t *testing.T) {
	dir := t.TempDir()
	l := indexed(t, dir)
	ps := addPieces(t, l, 4)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "library")
	// A piece's files removed by hand while the service was off.
	for _, ext := range []string{".kb", ".lp", ".sp", ".json"} {
		os.Remove(filepath.Join(lib, ps[0].ID+ext))
	}
	// A set copied in by hand.
	kb, lp, sp := set(t, 30)
	for ext, b := range map[string][]byte{".kb": kb, ".lp": lp, ".sp": sp} {
		os.WriteFile(filepath.Join(lib, "HandCopied"+ext), b, 0o644)
	}
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := snapshot(m)
	if m.idxOnDisk || len(got) != 4 {
		t.Fatalf("on disk %v, %d pieces", m.idxOnDisk, len(got))
	}
	for _, p := range got {
		if p.ID == ps[0].ID {
			t.Fatal("a removed piece came back from the index")
		}
	}
	if r := m.List(Filter{Q: "hand copied"}); len(r) != 1 {
		t.Fatalf("the copied set: %+v", r)
	}
}

func TestDamagedOrOldIndexIsIgnored(t *testing.T) {
	dir := t.TempDir()
	l := indexed(t, dir)
	addPieces(t, l, 3)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	idx := filepath.Join(dir, "library", indexName)
	b, err := os.ReadFile(idx)
	if err != nil {
		t.Fatal(err)
	}
	for name, damaged := range map[string][]byte{
		"cut short":   b[:len(b)/2],
		"a bit wrong": append(append([]byte{}, b[:len(b)-12]...), 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12),
		"not gzip":    []byte("hello"),
	} {
		if err := os.WriteFile(idx, damaged, 0o644); err != nil {
			t.Fatal(err)
		}
		m, err := Open(dir)
		if err != nil {
			t.Fatal(name, err)
		}
		if m.idxOnDisk || len(snapshot(m)) != 3 {
			t.Fatalf("%s: on disk %v, %d pieces", name, m.idxOnDisk, len(snapshot(m)))
		}
	}
	// An index from an older metadata parser: the pieces are described again.
	tmp, err := writeIndexFile(filepath.Join(dir, "library"), nil)
	if err != nil {
		t.Fatal(err)
	}
	os.Rename(tmp, idx)
	if m, _ := Open(dir); m.idxOnDisk || len(snapshot(m)) != 3 {
		t.Fatal("an index listing other pieces was used")
	}
}

// Changes made while the index is being written are never lost from it.
func TestIndexUnderConcurrentChanges(t *testing.T) {
	dir := t.TempDir()
	l := indexed(t, dir)
	ps := addPieces(t, l, 6)
	var wg sync.WaitGroup
	for i, p := range ps {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range 20 {
				title := fmt.Sprintf("T%d-%d", i, n)
				if _, err := l.Update(p.ID, Patch{Title: &title}); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			default:
				l.saveIndex(true)
			}
		}
	}()
	wg.Wait()
	close(done)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	want := snapshot(l)
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !m.idxOnDisk {
		t.Fatal("no index after Close")
	}
	if got := snapshot(m); !reflect.DeepEqual(got, want) {
		t.Fatalf("index differs from the library:\n%+v\nwant\n%+v", got, want)
	}
	// And the files agree with both.
	os.Remove(filepath.Join(dir, "library", indexName))
	f, _ := Open(dir)
	if got := snapshot(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("files differ:\n%+v\nwant\n%+v", got, want)
	}
}

// During a long run of changes (an import) the index is not written over
// and over: only once the library has been quiet for indexQuiet. (The first
// version retried at once whenever a change came during a write, and kept
// the Pi writing indexes through a whole import.)
func TestIndexWaitsForQuiet(t *testing.T) {
	old := indexQuiet
	indexQuiet = 150 * time.Millisecond
	defer func() { indexQuiet = old }()
	dir := t.TempDir()
	l := indexed(t, dir)
	ps := addPieces(t, l, 3)
	deadline := time.Now().Add(time.Second)
	for i := 0; time.Now().Before(deadline); i++ {
		title := fmt.Sprintf("T%d", i)
		if _, err := l.Update(ps[i%3].ID, Patch{Title: &title}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	l.idxMu.Lock()
	during := l.idxSaves
	l.idxMu.Unlock()
	if during > 0 {
		t.Fatalf("%d index writes tried while the library kept changing", during)
	}
	time.Sleep(500 * time.Millisecond)
	l.idxMu.Lock()
	after, onDisk := l.idxSaves, l.idxOnDisk
	l.idxMu.Unlock()
	if after != 1 || !onDisk {
		t.Fatalf("after the quiet: %d writes, on disk %v", after, onDisk)
	}
}
