package library

import (
	"compress/gzip"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// The index (docs/LIBRARY-SCALE.md) is every piece's details in one file,
// library/.index, so the library opens by reading one file instead of one
// .json per piece (about 50,000 of them after the 2026-11-28 import, which
// on the Pi's memory card takes most of a minute).
//
// The per-piece .json files stay the record. The index is only a copy, and
// it is never allowed to be wrong:
//   - every change to a piece removes the index first (unindex), before any
//     of the piece's files is written, so a power cut in the middle of a
//     change leaves no index, and the next start reads the .json files;
//   - a new index is written a few seconds after the last change
//     (KeepIndex), into a temporary file renamed into place only if
//     nothing changed meanwhile;
//   - at start, the index is used only if its format and metaVersion are
//     the current ones and it lists exactly the pieces the folder holds.
//     Otherwise the library is read from the .json files (Rescan), as
//     before, and a new index is written.
//
// The file starts with "." so Rescan, backups and the folder's listing in
// the app pass it by.

const (
	indexName   = ".index"
	indexFormat = 1
)

// indexQuiet: a new index is written once the library has not changed for
// this long. During a long run of changes (an import) none is written: a
// power cut then means one slower start, reading the .json files. (Writing
// one every few minutes regardless, as first built, retried at once each
// time a change came during the write, and kept the Pi busy writing
// indexes through a whole import, 2026-11-28.)
var indexQuiet = 5 * time.Second

// indexHeader opens the index file; the pieces follow it.
type indexHeader struct {
	Format      int
	MetaVersion int
	Pieces      int
	Written     time.Time
}

func (l *Library) indexPath() string { return filepath.Join(l.dir, indexName) }

// unindex is called before a piece's files change: it removes the index from
// the disk (so it can never be older than the files) and asks for a new one.
// The caller holds l.mu for writing, or is Rescan.
func (l *Library) unindex() error {
	l.idxMu.Lock()
	defer l.idxMu.Unlock()
	l.gen++
	if l.idxOnDisk {
		if err := os.Remove(l.indexPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("the library's index cannot be removed: %w", err)
		}
		l.idxOnDisk = false
	}
	l.scheduleIndexLocked()
	return nil
}

// generation counts the changes to the library (for caches).
func (l *Library) generation() uint64 {
	l.idxMu.Lock()
	defer l.idxMu.Unlock()
	return l.gen
}

// KeepIndex has the library keep its index on the disk from now on: a new
// one is written a few seconds after each change, and now if there is none.
// Close writes any change not yet saved. Without KeepIndex the library still
// reads a valid index at start and removes it when anything changes, but
// never writes one (the command-line tools and the tests).
func (l *Library) KeepIndex() {
	l.idxMu.Lock()
	defer l.idxMu.Unlock()
	l.idxKeep = true
	if !l.idxOnDisk {
		l.scheduleIndexLocked()
	} else {
		go l.warm()
	}
}

// Close stops the index writer, writing the index first if a change is not
// in it yet.
func (l *Library) Close() error {
	l.idxMu.Lock()
	keep, onDisk := l.idxKeep, l.idxOnDisk
	if l.idxTimer != nil {
		l.idxTimer.Stop()
	}
	l.idxMu.Unlock()
	var err error
	if keep && !onDisk {
		err = l.saveIndex(true)
	}
	l.idxMu.Lock()
	l.idxKeep = false
	l.idxMu.Unlock()
	return err
}

// scheduleIndexLocked (re)starts the wait for quiet: every change pushes the
// next index back by indexQuiet.
func (l *Library) scheduleIndexLocked() {
	if !l.idxKeep {
		return
	}
	if l.idxTimer == nil {
		l.idxTimer = time.AfterFunc(indexQuiet, l.indexTimer)
	} else {
		l.idxTimer.Reset(indexQuiet)
	}
}

func (l *Library) indexTimer() {
	if err := l.saveIndex(false); err != nil && l.Log != nil {
		l.Log("library index: %v", err)
	}
	l.warm()
}

// warm works out the lists' numbering and the albums ahead of the app's
// next visit, once the library has been quiet for a moment (and at start),
// so that visit does not wait for them.
func (l *Library) warm() {
	l.mu.RLock()
	l.listIndex()
	l.mu.RUnlock()
	l.albumIndex()
}

// saveIndex writes the index, unless the library changes while it is being
// written (then that change's own wait for quiet brings the next try). One
// at a time: without wait, a save already running is left to finish.
func (l *Library) saveIndex(wait bool) error {
	if wait {
		l.saveMu.Lock()
	} else if !l.saveMu.TryLock() {
		return nil
	}
	defer l.saveMu.Unlock()
	l.idxMu.Lock()
	l.idxSaves++
	if !l.idxKeep || l.idxOnDisk || l.rescans > 0 {
		l.idxMu.Unlock()
		return nil
	}
	gen := l.gen
	l.idxMu.Unlock()

	l.mu.RLock()
	ps := make([]Piece, 0, len(l.pieces))
	for _, p := range l.pieces {
		ps = append(ps, *p)
	}
	l.mu.RUnlock()
	sort.Slice(ps, func(i, j int) bool { return ps[i].ID < ps[j].ID })

	tmp, err := writeIndexFile(l.dir, ps)
	if err != nil {
		return err
	}
	// No writer is half way through a change while l.mu is held (writers
	// hold it for the whole change); a change since the copy above shows in
	// the generation.
	l.mu.RLock()
	l.idxMu.Lock()
	ok := gen == l.gen && l.rescans == 0 && l.idxKeep
	if ok {
		if err = os.Rename(tmp, l.indexPath()); err == nil {
			l.idxOnDisk = true
			syncDir(l.dir)
		}
	} else {
		l.scheduleIndexLocked()
	}
	l.idxMu.Unlock()
	l.mu.RUnlock()
	if !ok || err != nil {
		os.Remove(tmp)
	}
	return err
}

// writeIndexFile writes the pieces to a new temporary file in dir and
// returns its name.
func writeIndexFile(dir string, ps []Piece) (string, error) {
	f, err := os.CreateTemp(dir, ".index-*.tmp")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	gz, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	enc := gob.NewEncoder(gz)
	err = enc.Encode(indexHeader{Format: indexFormat, MetaVersion: metaVersion, Pieces: len(ps), Written: time.Now().UTC()})
	if err == nil {
		err = enc.Encode(ps)
	}
	if cerr := gz.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

// loadIndex reads the index, if there is a valid one listing exactly the
// pieces the folder holds, and makes it the library's.
func (l *Library) loadIndex() bool {
	f, err := os.Open(l.indexPath())
	if err != nil {
		return false
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	dec := gob.NewDecoder(gz)
	var h indexHeader
	if dec.Decode(&h) != nil || h.Format != indexFormat || h.MetaVersion != metaVersion {
		return false
	}
	var ps []Piece
	if dec.Decode(&ps) != nil || len(ps) != h.Pieces {
		return false
	}
	// Reading to the end checks the file's checksum.
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return false
	}
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return false
	}
	want := folderPieces(entries)
	if len(want) != len(ps) {
		return false
	}
	pieces := make(map[string]*Piece, len(ps))
	bySHA := make(map[string]string, len(ps))
	for i := range ps {
		p := &ps[i]
		if !want[p.ID] || pieces[p.ID] != nil {
			return false
		}
		pieces[p.ID] = p
		bySHA[p.KBSHA256] = p.ID
	}
	prepareAll(ps)
	l.mu.Lock()
	l.pieces, l.bySHA = pieces, bySHA
	l.mu.Unlock()
	l.idxMu.Lock()
	l.idxOnDisk = true
	l.gen++
	l.idxMu.Unlock()
	return true
}

// folderPieces lists the pieces Rescan would find in a folder's entries: a
// .kb with its .json, or a .kb with its pedal files (described from them).
func folderPieces(entries []os.DirEntry) map[string]bool {
	have := make(map[string]bool, len(entries))
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			have[e.Name()] = true
		}
	}
	// The same tests as Rescan's.
	want := map[string]bool{}
	for name := range have {
		ext := filepath.Ext(name)
		id := strings.TrimSuffix(name, ext)
		switch strings.ToLower(ext) {
		case ".json":
			if have[id+".kb"] {
				want[id] = true
			}
		case ".kb":
			if !have[id+".json"] && have[id+".lp"] && have[id+".sp"] {
				want[id] = true
			}
		}
	}
	return want
}

func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
}

// prepareAll works out the search and sort keys of every piece, on all the
// processor's cores: at 50,000 pieces the Pi took most of its start-up on
// one.
func prepareAll(ps []Piece) {
	ptrs := make([]*Piece, len(ps))
	for i := range ps {
		ptrs[i] = &ps[i]
	}
	preparePieces(ptrs)
}

func preparePieces(ps []*Piece) {
	n := max(runtime.NumCPU(), 1)
	var wg sync.WaitGroup
	for w := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < len(ps); i += n {
				ps[i].prepare()
			}
		}()
	}
	wg.Wait()
}
