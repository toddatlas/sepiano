package backup

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The library part (docs/BACKUPS.md): only what the backups already taken
// lack. The PC keeps a state, the list of library files its backups hold
// with their SHA-256s (StateName, sent back with every library part), and
// sends it with the next request. The Pi answers with the pieces that are
// new or changed since: whole pieces (every file of a piece whose details
// changed, say a star), so each part restores on its own, newest first.

// StateName is the entry holding the state after a library part: what the
// PC's library backups hold once they have this part.
const StateName = Root + "library-state.txt"

// sumsName caches each library file's SHA-256 by size and time, so a
// library backup reads only the files that changed. Hidden: never backed up.
const sumsName = ".backup-sums"

// ReadState reads a state ("<sha256>  <path>" lines, gzipped or not); an
// empty one means no library backups yet.
func ReadState(r io.Reader) (map[string]string, error) {
	br := bufio.NewReader(r)
	if b, err := br.Peek(2); err == nil && b[0] == 0x1f && b[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, err
		}
		br = bufio.NewReader(zr)
	}
	have := map[string]string{}
	sc := bufio.NewScanner(br)
	sc.Buffer(make([]byte, 64<<10), 64<<10)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" {
			continue
		}
		sum, rel, ok := strings.Cut(line, "  ")
		if !ok || len(sum) != 64 || !strings.HasPrefix(rel, "library/") {
			return nil, fmt.Errorf("not a library backup state: %q", line)
		}
		have[rel] = sum
	}
	return have, sc.Err()
}

func writeState(w io.Writer, have map[string]string) error {
	paths := make([]string, 0, len(have))
	for p := range have {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	bw := bufio.NewWriter(w)
	for _, p := range paths {
		fmt.Fprintf(bw, "%s  %s\n", have[p], p)
	}
	return bw.Flush()
}

// LibraryOptions say what a library part should hold.
type LibraryOptions struct {
	Version string
	Now     time.Time
	// Have is the PC's state: what its library backups hold.
	Have map[string]string
	// Own says which pieces are the owner's (in the data part, left out
	// here).
	Own func(id string) bool
	// MaxBytes: a part holds pieces up to about this many bytes (at least
	// one piece); the rest wait for the next part. 0: no limit.
	MaxBytes int64
}

// LibraryPart is a library part worked out, ready to write.
type LibraryPart struct {
	dataDir string
	o       LibraryOptions
	pieces  []string            // to send, in order
	files   map[string][]string // piece id -> its files (data-folder paths)
	// Pieces is how many pieces this part holds, Remaining how many new or
	// changed ones wait for the next, Bytes their size.
	Pieces, Remaining int
	Bytes             int64
	Removed           []string
}

// Empty says whether the PC's backups already hold everything.
func (lp *LibraryPart) Empty() bool { return lp.Pieces == 0 && len(lp.Removed) == 0 }

// PlanLibrary works out the next library part.
func PlanLibrary(dataDir string, o LibraryOptions) (*LibraryPart, error) {
	if o.Have == nil {
		o.Have = map[string]string{}
	}
	sums := loadSums(dataDir)
	entries, err := os.ReadDir(filepath.Join(dataDir, "library"))
	if err != nil {
		return nil, err
	}
	lp := &LibraryPart{dataDir: dataDir, o: o, files: map[string][]string{}}
	now := map[string]bool{}
	sizes := map[string]int64{}
	fresh := map[string]sum{}
	changed := map[string]bool{}
	for _, e := range entries {
		rel := "library/" + e.Name()
		if e.IsDir() || Skip(rel, false) || !e.Type().IsRegular() {
			continue
		}
		id, _ := libraryID(rel)
		if o.Own != nil && o.Own(id) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue // gone meanwhile
		}
		s, ok := sums[rel]
		if !ok || s.size != info.Size() || s.mtime != info.ModTime().UnixNano() {
			h, err := hashFile(filepath.Join(dataDir, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			s = sum{size: info.Size(), mtime: info.ModTime().UnixNano(), sha: h}
		}
		fresh[rel] = s
		now[rel] = true
		sizes[id] += s.size
		lp.files[id] = append(lp.files[id], rel)
		if o.Have[rel] != s.sha {
			changed[id] = true
		}
	}
	saveSums(dataDir, fresh)
	for rel := range o.Have {
		if !now[rel] {
			lp.Removed = append(lp.Removed, rel)
			if id, ok := libraryID(rel); ok && lp.files[id] != nil {
				changed[id] = true // a file of a piece still here went
			}
		}
	}
	sort.Strings(lp.Removed)
	ids := make([]string, 0, len(changed))
	for id := range changed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if o.MaxBytes > 0 && len(lp.pieces) > 0 && lp.Bytes+sizes[id] > o.MaxBytes {
			lp.Remaining++
			continue
		}
		lp.pieces = append(lp.pieces, id)
		lp.Bytes += sizes[id]
	}
	lp.Pieces = len(lp.pieces)
	return lp, nil
}

// Write writes the part: its pieces, the state after it, and the manifest.
func (lp *LibraryPart) Write(w io.Writer) (Manifest, error) {
	m := Manifest{Format: Format, Created: lp.o.Now.UTC().Truncate(time.Second), Version: lp.o.Version, Files: []File{},
		Part: PartLibrary, Remaining: lp.Remaining, Removed: lp.Removed}
	state := make(map[string]string, len(lp.o.Have))
	for p, s := range lp.o.Have {
		state[p] = s
	}
	for _, p := range lp.Removed {
		delete(state, p)
	}
	zw := zip.NewWriter(w)
	for _, id := range lp.pieces {
		files := lp.files[id]
		sort.Strings(files)
		for _, rel := range files {
			f, err := addFile(zw, filepath.Join(lp.dataDir, filepath.FromSlash(rel)), rel)
			if os.IsNotExist(err) {
				continue // deleted since the plan: the next part says so
			}
			if err != nil {
				return m, err
			}
			m.add(f)
			state[rel] = f.SHA256
		}
	}
	if m.Removed == nil {
		m.Removed = []string{}
	}
	var sb bytes.Buffer
	if err := writeState(&sb, state); err != nil {
		return m, err
	}
	sw, err := zw.CreateHeader(&zip.FileHeader{Name: StateName, Method: zip.Deflate, Modified: m.Created})
	if err != nil {
		return m, err
	}
	if _, err := sw.Write(sb.Bytes()); err != nil {
		return m, err
	}
	return m, finish(zw, m)
}

// State reads the state a library part ends with.
func (a *Archive) State() (map[string]string, error) {
	f := a.state
	if f == nil {
		return nil, fmt.Errorf("not a library part: no %s", StateName)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return ReadState(rc)
}

type sum struct {
	size, mtime int64
	sha         string
}

func loadSums(dataDir string) map[string]sum {
	out := map[string]sum{}
	f, err := os.Open(filepath.Join(dataDir, sumsName))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 64<<10)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), " ", 4)
		if len(parts) != 4 || len(parts[2]) != 64 {
			continue
		}
		size, err1 := strconv.ParseInt(parts[0], 10, 64)
		mtime, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 == nil && err2 == nil {
			out[parts[3]] = sum{size, mtime, parts[2]}
		}
	}
	return out
}

func saveSums(dataDir string, sums map[string]sum) {
	paths := make([]string, 0, len(sums))
	for p := range sums {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b bytes.Buffer
	for _, p := range paths {
		s := sums[p]
		fmt.Fprintf(&b, "%d %d %s %s\n", s.size, s.mtime, s.sha, p)
	}
	tmp := filepath.Join(dataDir, sumsName+".tmp")
	if os.WriteFile(tmp, b.Bytes(), 0o644) == nil {
		os.Rename(tmp, filepath.Join(dataDir, sumsName))
	}
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
