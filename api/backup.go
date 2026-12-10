package api

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"sepiano/backup"
	"sepiano/library"
	"sepiano/lut"
	"sepiano/piano"
)

// Backups (docs/BACKUPS.md): GET /backup downloads everything on the Pi as
// one zip; POST /backup/restore adds back what a backup has and the Pi
// lacks, never changing or removing anything here; GET /backup/status
// says when the last full backup was taken.

// backupState is kept in backup-state.json in the data folder. Its top
// fields are the last backup of the owner's own data (a full backup or the
// data part: what the warning after a week is about); Library is the last
// library part, or full backup.
type backupState struct {
	Last    time.Time     `json:"last"`
	By      string        `json:"by"` // "app" (a browser) or "pc" (the scheduled backup)
	Bytes   int64         `json:"bytes"`
	Pieces  int           `json:"pieces"`
	Part    string        `json:"part,omitempty"` // backup.PartData, or "" for everything
	Library *libraryState `json:"library,omitempty"`
}

type libraryState struct {
	Last      time.Time `json:"last"`
	By        string    `json:"by"`
	Bytes     int64     `json:"bytes"`  // in that part
	Pieces    int       `json:"pieces"` // in that part
	Remaining int       `json:"remaining"`
}

func (s *Server) backupStatePath() string { return filepath.Join(s.DataDir, "backup-state.json") }

func (s *Server) backupRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/backup", s.backupDownload)
	m.HandleFunc("POST /api/v1/backup/library", s.backupLibrary)
	m.HandleFunc("GET /api/v1/backup/status", s.backupStatus)
	m.HandleFunc("POST /api/v1/backup/restore", s.backupRestore)
}

func backupBy(r *http.Request) string {
	if r.URL.Query().Get("by") == "pc" {
		return "pc"
	}
	return "app"
}

// ownPiece says whether a piece is the owner's own work: a recording made
// on this piano, or a copy made from any piece (edited, corrected). Those
// go in the data part; everything else in the library is library content.
func (s *Server) ownPiece(id string) bool {
	p, err := s.Lib.Get(id)
	return err == nil && ownPiece(p)
}

func ownPiece(p library.Piece) bool {
	return p.Origin == library.OriginRecorded || p.Origin == library.OriginEdited || p.FromRecording
}

// dataSizes is what a full backup and a data backup would hold, in bytes:
// one walk over the data folder (some 250,000 files with the whole
// library), kept for ten minutes.
func (s *Server) dataSizes() (all, own int64) {
	s.sizeMu.Lock()
	stale := s.sizesAt.IsZero() || s.sizeGen != s.Lib.Generation() || time.Since(s.sizesAt) >= 10*time.Minute
	switch {
	case s.sizesAt.IsZero() || stale && s.sizeWalk < 300*time.Millisecond:
		// Unknown, or quick to walk again (a small data folder).
		s.sizeMu.Unlock()
		return s.measureSizes()
	case stale && !s.sizing:
		// Known but old: answer at once and look again in the background
		// (the walk takes the Pi a few seconds with the whole library).
		s.sizing = true
		go s.measureSizes()
	}
	all, own = s.sizeAll, s.sizeOwn
	s.sizeMu.Unlock()
	return all, own
}

// measureSizes walks the data folder for dataSizes.
func (s *Server) measureSizes() (all, own int64) {
	start, gen := time.Now(), s.Lib.Generation()
	owned := map[string]bool{}
	s.Lib.Each(func(p library.Piece) {
		if ownPiece(p) {
			owned[p.ID] = true
		}
	})
	all, own = dirBytes(s.DataDir, func(id string) bool { return owned[id] })
	s.sizeMu.Lock()
	s.sizeAll, s.sizeOwn, s.sizesAt, s.sizing = all, own, time.Now(), false
	s.sizeGen, s.sizeWalk = gen, time.Since(start)
	s.sizeMu.Unlock()
	return all, own
}

// recordBackup notes a backup in backup-state.json.
func (s *Server) recordBackup(change func(*backupState)) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	var st backupState
	if b, err := os.ReadFile(s.backupStatePath()); err == nil {
		json.Unmarshal(b, &st)
	}
	change(&st)
	if b, err := json.MarshalIndent(st, "", "  "); err == nil {
		tmp := s.backupStatePath() + ".tmp"
		if os.WriteFile(tmp, b, 0o644) == nil {
			os.Rename(tmp, s.backupStatePath())
		}
	}
}

// backupDownload: everything (part=all, the default), or the owner's own
// data (part=data).
func (s *Server) backupDownload(w http.ResponseWriter, r *http.Request) {
	if s.DataDir == "" {
		fail(w, 503, "no data folder")
		return
	}
	part := r.URL.Query().Get("part")
	if part != "" && part != "all" && part != backup.PartData {
		fail(w, 400, "part must be all or data (the library comes from POST /backup/library)")
		return
	}
	now := time.Now()
	name := "sepiano-backup-" + now.Format("20060102-1504") + ".zip"
	if part == backup.PartData {
		name = "sepiano-data-" + now.Format("20060102-1504") + ".zip"
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	var m backup.Manifest
	var err error
	if part == backup.PartData {
		m, err = backup.WriteData(w, s.DataDir, s.Version, now, s.ownPiece)
	} else {
		m, err = backup.Write(w, s.DataDir, s.Version, now)
	}
	if err != nil {
		s.logf("backup: %v", err) // the download is cut short; the browser shows it failed
		return
	}
	by := backupBy(r)
	s.recordBackup(func(st *backupState) {
		st.Last, st.By, st.Bytes, st.Pieces, st.Part = m.Created, by, m.Bytes, m.Pieces, m.Part
		if m.Part == "" {
			st.Library = &libraryState{Last: m.Created, By: by, Bytes: m.Bytes, Pieces: m.Pieces}
		}
	})
	s.logf("backup (%s): %d files, %d pieces, %d bytes, by %s", cmp.Or(m.Part, "everything"), len(m.Files), m.Pieces, m.Bytes, by)
}

// backupLibrary sends the library pieces the PC's backups lack: the body
// is the state from its last library part (empty for none). The reply is a
// library part, or 204 when there is nothing new. X-Sepiano-Remaining says
// how many pieces wait for another part.
func (s *Server) backupLibrary(w http.ResponseWriter, r *http.Request) {
	if s.DataDir == "" {
		fail(w, 503, "no data folder")
		return
	}
	maxBytes := int64(400 << 20)
	if v := r.URL.Query().Get("max_mb"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			fail(w, 400, "max_mb must be a whole number of megabytes")
			return
		}
		maxBytes = int64(n) << 20
	}
	have, err := backup.ReadState(http.MaxBytesReader(w, r.Body, 512<<20))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	// One library backup at a time: they share the checksum cache.
	s.libBackupMu.Lock()
	defer s.libBackupMu.Unlock()
	now := time.Now()
	lp, err := backup.PlanLibrary(s.DataDir, backup.LibraryOptions{Version: s.Version, Now: now, Have: have, Own: s.ownPiece, MaxBytes: maxBytes})
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	h := w.Header()
	h.Set("X-Sepiano-Pieces", strconv.Itoa(lp.Pieces))
	h.Set("X-Sepiano-Remaining", strconv.Itoa(lp.Remaining))
	by := backupBy(r)
	if lp.Empty() {
		s.recordBackup(func(st *backupState) {
			st.Library = &libraryState{Last: now.UTC().Truncate(time.Second), By: by}
		})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	name := "sepiano-library-" + now.Format("20060102-150405") + ".zip"
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	m, err := lp.Write(w)
	if err != nil {
		s.logf("library backup: %v", err)
		return
	}
	s.recordBackup(func(st *backupState) {
		st.Library = &libraryState{Last: m.Created, By: by, Bytes: m.Bytes, Pieces: m.Pieces, Remaining: m.Remaining}
	})
	s.logf("library backup: %d pieces, %d bytes, %d removed, %d to come, by %s", m.Pieces, m.Bytes, len(m.Removed), m.Remaining, by)
}

func (s *Server) backupStatus(w http.ResponseWriter, r *http.Request) {
	all, own := s.dataSizes()
	out := map[string]any{"last": nil, "by": "", "pieces": 0, "bytes": 0, "part": "", "library": nil,
		"data_bytes": all, "own_bytes": own}
	if b, err := os.ReadFile(s.backupStatePath()); err == nil {
		var st backupState
		if json.Unmarshal(b, &st) == nil && !st.Last.IsZero() {
			out["last"], out["by"], out["pieces"], out["bytes"], out["part"] = st.Last, st.By, st.Pieces, st.Bytes, st.Part
			out["age_days"] = int(time.Since(st.Last).Hours() / 24)
		}
		if st.Library != nil && !st.Library.Last.IsZero() {
			out["library"] = map[string]any{"last": st.Library.Last, "by": st.Library.By, "pieces": st.Library.Pieces,
				"bytes": st.Library.Bytes, "remaining": st.Library.Remaining, "age_days": int(time.Since(st.Library.Last).Hours() / 24)}
		}
	}
	writeJSON(w, 200, out)
}

// dirBytes is the size of what a backup would hold: everything (all), and
// the data part (own: the library's pieces only those own accepts), in one
// walk.
func dirBytes(dir string, own func(id string) bool) (all, owned int64) {
	if dir == "" {
		return 0, 0
	}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if rel != "." && backup.Skip(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		all += info.Size()
		if name, ok := strings.CutPrefix(rel, "library/"); !ok || own == nil || own(strings.TrimSuffix(name, path.Ext(name))) {
			owned += info.Size()
		}
		return nil
	})
	return all, owned
}

// restoreReport says what a restore did.
type restoreReport struct {
	Created   time.Time `json:"created"` // when the backup was made
	Pieces    int       `json:"pieces"`  // pieces added
	Playlists int       `json:"playlists"`
	Backups   int       `json:"backups"`  // the piano's settings backups added
	Programs  int       `json:"programs"` // programs installed
	Restored  []string  `json:"restored"` // settings files put back (none were here)
	Kept      int       `json:"kept"`     // already here, left as they are
	Skipped   []string  `json:"skipped"`  // not restored, and why
	Errors    []string  `json:"errors"`
}

func (s *Server) backupRestore(w http.ResponseWriter, r *http.Request) {
	if s.DataDir == "" {
		fail(w, 503, "no data folder")
		return
	}
	// Written to a file as it comes, not held in memory: a whole backup of
	// a big library can be some gigabytes.
	r.Body = http.MaxBytesReader(w, r.Body, maxRestore)
	var src io.Reader = r.Body
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "multipart/form-data" {
		f, _, err := r.FormFile("file")
		if err != nil {
			fail(w, 400, "expected a file part")
			return
		}
		defer f.Close()
		src = f
	}
	tmp, err := os.CreateTemp(s.DataDir, ".restore-*.zip") // hidden: never itself backed up
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	size, err := io.Copy(tmp, src)
	if err != nil {
		fail(w, 400, "upload interrupted: "+err.Error())
		return
	}
	a, err := backup.Open(tmp, size)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	rep := s.restore(a)
	s.logf("restore from %s: %d pieces, %d play lists, %d settings backups, %d programs, %d kept, %d errors",
		rep.Created.Format(time.RFC3339), rep.Pieces, rep.Playlists, rep.Backups, rep.Programs, rep.Kept, len(rep.Errors))
	if rep.Pieces > 0 || rep.Playlists > 0 {
		s.libraryChanged("")
	}
	writeJSON(w, 200, rep)
}

// restore adds back from a what is missing here. Nothing here is changed
// or removed: a piece already here (the same performance), a settings
// backup or program already here, and settings files that exist are kept.
func (s *Server) restore(a *backup.Archive) restoreReport {
	rep := restoreReport{Created: a.Manifest.Created, Restored: []string{}, Skipped: []string{}, Errors: []string{}}
	errf := func(format string, args ...any) { rep.Errors = append(rep.Errors, fmt.Sprintf(format, args...)) }
	pieces := map[string]map[string]string{} // id -> extension -> path in the backup
	var ids []string
	for _, p := range a.Paths() {
		dir, base := path.Split(p)
		switch dir {
		case "library/":
			ext := path.Ext(base)
			id := strings.TrimSuffix(base, ext)
			if pieces[id] == nil {
				pieces[id] = map[string]string{}
				ids = append(ids, id)
			}
			pieces[id][strings.ToLower(ext)] = p
		case "eeprom/":
			s.restoreSettingsBackup(a, p, base, &rep)
		case "programs/":
			s.restoreProgram(a, p, base, &rep)
		case "":
			s.restoreFile(a, p, &rep)
		default:
			rep.Skipped = append(rep.Skipped, p+" (not restored: "+strings.TrimSuffix(dir, "/")+")")
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		files := map[string][]byte{}
		for ext, p := range pieces[id] {
			b, err := a.Read(p)
			if err != nil {
				errf("%v", err)
				continue
			}
			files[ext] = b
		}
		if files[".kb"] == nil {
			continue // a stray file without its performance
		}
		_, added, err := s.Lib.RestorePiece(id, files)
		switch {
		case err != nil:
			errf("piece %s: %v", id, err)
		case added:
			rep.Pieces++
		default:
			rep.Kept++
		}
	}
	return rep
}

func (s *Server) restoreSettingsBackup(a *backup.Archive, p, base string, rep *restoreReport) {
	id, ok := strings.CutSuffix(base, ".lut")
	if !ok || s.Piano == nil {
		rep.Skipped = append(rep.Skipped, p)
		return
	}
	if _, err := os.Stat(s.Piano.Path(id)); err == nil {
		rep.Kept++
		return
	}
	b, err := a.Read(p)
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		return
	}
	if len(b) != lut.Size {
		rep.Skipped = append(rep.Skipped, p+" (not a whole table)")
		return
	}
	if err := os.MkdirAll(s.Piano.Dir, 0o755); err == nil {
		err = os.WriteFile(s.Piano.Path(id), b, 0o644)
		if err == nil {
			rep.Backups++
			return
		}
		rep.Errors = append(rep.Errors, p+": "+err.Error())
	}
}

func (s *Server) restoreProgram(a *backup.Archive, p, base string, rep *restoreReport) {
	name := strings.TrimSuffix(strings.ToLower(base), ".exe")
	if _, known := ProgramFiles[name]; !known {
		rep.Skipped = append(rep.Skipped, p+" (not a suite program)")
		return
	}
	if info := s.Programs.Info(name); info.Present && info.Error == "" {
		rep.Kept++
		return
	}
	b, err := a.Read(p)
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		return
	}
	if _, err := s.Programs.Install(name, b); err != nil {
		rep.Errors = append(rep.Errors, p+": "+err.Error())
		return
	}
	rep.Programs++
}

// restoreFile puts back a settings file at the top of the data folder, only
// if this Pi has none: a restore never replaces settings already here.
func (s *Server) restoreFile(a *backup.Archive, p string, rep *restoreReport) {
	put := func(exists bool, apply func([]byte) error) {
		if exists {
			rep.Kept++
			return
		}
		b, err := a.Read(p)
		if err == nil {
			err = apply(b)
		}
		if err != nil {
			rep.Errors = append(rep.Errors, p+": "+err.Error())
			return
		}
		rep.Restored = append(rep.Restored, p)
	}
	exists := func(f string) bool { _, err := os.Stat(f); return err == nil }
	switch p {
	case "playlists.json":
		b, err := a.Read(p)
		var ps []library.Playlist
		if err == nil {
			err = json.Unmarshal(b, &ps)
		}
		if err != nil {
			rep.Errors = append(rep.Errors, p+": "+err.Error())
			return
		}
		n, err := s.Lib.MergePlaylists(ps)
		if err != nil {
			rep.Errors = append(rep.Errors, p+": "+err.Error())
		}
		rep.Playlists += n
		rep.Kept += len(ps) - n
	case "settings.json":
		put(s.Lib.SettingsSaved(), func(b []byte) error {
			var set library.Settings
			if err := json.Unmarshal(b, &set); err != nil {
				return err
			}
			return s.Lib.SaveSettings(set)
		})
	case "voicing.json":
		if s.Voicing == nil {
			return
		}
		put(exists(s.Voicing.Path), func(b []byte) error {
			var v piano.Voicing
			if err := json.Unmarshal(b, &v); err != nil {
				return err
			}
			_, err := s.Voicing.Save(v)
			return err
		})
	case "corrections.json":
		if s.Corrections == nil {
			return
		}
		put(exists(s.Corrections.Path), func(b []byte) error {
			var c piano.Corrections
			if err := json.Unmarshal(b, &c); err != nil {
				return err
			}
			_, err := s.Corrections.Save(c, c.Updated)
			return err
		})
	case "fits.json":
		if s.Fits == nil {
			return
		}
		put(exists(s.Fits.Path), func(b []byte) error {
			var fs piano.Fits
			if err := json.Unmarshal(b, &fs); err != nil {
				return err
			}
			_, err := s.Fits.Save(fs)
			return err
		})
	case "header-logo":
		// The logo at the top of the app (brand.go): only if none here.
		if s.DataDir == "" {
			return
		}
		put(exists(s.logoPath()), func(b []byte) error {
			if logoType(b) == "" {
				return fmt.Errorf("not a picture")
			}
			return library.WriteAtomic(s.logoPath(), b)
		})
	case "shapes.json":
		// The albums' contrast and loudness (shape.go): only if none here.
		st := s.shaping()
		if st.store == nil {
			return
		}
		put(exists(st.store.Path), s.restoreShapes)
	case "favorites.json":
		// Starred albums and play lists: added to any starred here.
		b, err := a.Read(p)
		var f library.Favorites
		if err == nil {
			err = json.Unmarshal(b, &f)
		}
		var n int
		if err == nil {
			n, err = s.Lib.MergeFavorites(f)
		}
		if err != nil {
			rep.Errors = append(rep.Errors, p+": "+err.Error())
			return
		}
		if n > 0 {
			rep.Restored = append(rep.Restored, p)
		} else {
			rep.Kept++
		}
	case "history.json":
		// The play history: taken only when this Pi has none.
		b, err := a.Read(p)
		var took bool
		if err == nil {
			took, err = s.hist().restore(b)
		}
		switch {
		case err != nil:
			rep.Errors = append(rep.Errors, p+": "+err.Error())
		case took:
			rep.Restored = append(rep.Restored, p)
		default:
			rep.Kept++
		}
	case "backup-state.json":
		// The backup's own record of backups: this Pi keeps its own.
	default:
		rep.Skipped = append(rep.Skipped, p+" (not a file sepianod restores)")
	}
}
