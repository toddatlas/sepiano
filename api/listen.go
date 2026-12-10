package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/listen"
	"sepiano/piano"
	"sepiano/se"
)

// Listening: recordings of the piano, uploaded from a phone or the PC,
// checked against the file that played (package listen; docs/LISTEN.md).
// Each is analysed on the Pi, one at a time, only while the piano is idle,
// as the loudness measuring is: the piano's playing comes first.

func (s *Server) listenRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/listen", s.listListen)
	m.HandleFunc("POST /api/v1/listen", s.addListen)
	m.HandleFunc("GET /api/v1/listen/compare", s.compareListen)
	m.HandleFunc("GET /api/v1/listen/calibration", s.getCalibration)
	m.HandleFunc("POST /api/v1/listen/calibration", s.makeCalibration)
	m.HandleFunc("GET /api/v1/listen/{id}", s.getListen)
	m.HandleFunc("GET /api/v1/listen/{id}/audio", s.listenAudio)
	m.HandleFunc("POST /api/v1/listen/{id}/analyse", s.reanalyseListen)
	m.HandleFunc("DELETE /api/v1/listen/{id}", s.deleteListen)
}

// listenState is the analysis worker's: a wake-up channel, and the
// recording being analysed.
type listenState struct {
	once  sync.Once
	store *listen.Store
	wake  chan struct{}
	mu    sync.Mutex
	now   string
}

func (s *Server) listening() *listenState {
	s.listen.once.Do(func() {
		dir := filepath.Join(s.DataDir, "listen")
		if s.DataDir == "" {
			dir = filepath.Join(os.TempDir(), "sepiano-listen")
		}
		s.listen.store = &listen.Store{Dir: dir}
		s.listen.wake = make(chan struct{}, 1)
	})
	return &s.listen
}

func (ls *listenState) nudge() {
	select {
	case ls.wake <- struct{}{}:
	default:
	}
}

func (s *Server) listListen(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"recordings": s.listening().store.List()})
}

func (s *Server) getListen(w http.ResponseWriter, r *http.Request) {
	ls := s.listening()
	rec, err := ls.store.Get(r.PathValue("id"))
	if err != nil {
		listenError(w, err)
		return
	}
	res, err := ls.store.Result(rec.ID)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"recording": rec, "result": res})
}

func listenError(w http.ResponseWriter, err error) {
	if errors.Is(err, listen.ErrNotFound) {
		fail(w, 404, err.Error())
		return
	}
	fail(w, 500, err.Error())
}

// addListen takes a recording (multipart: the fields label, kind, id,
// start, then the file) and queues it for analysis.
func (s *Server) addListen(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, listen.MaxUpload+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, 400, "expected multipart/form-data: label, kind, id, start, then the file")
		return
	}
	var rec listen.Recording
	ls := s.listening()
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			fail(w, 400, "upload interrupted: "+err.Error())
			return
		}
		field := func() string {
			b, _ := io.ReadAll(io.LimitReader(part, 1000))
			return strings.TrimSpace(string(b))
		}
		switch part.FormName() {
		case "label":
			rec.Label = field()
		case "kind":
			rec.What.Kind = field()
		case "id":
			rec.What.ID = field()
		case "start":
			rec.What.Start, _ = strconv.Atoi(field())
		case "file":
			if err := s.checkWhat(&rec.What); err != nil {
				part.Close()
				playError(w, err)
				return
			}
			rec.File = filepath.Base(part.FileName())
			added, err := ls.store.Add(rec, part)
			part.Close()
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			ls.nudge()
			s.logf("listen: %s added (%s, %d bytes), a recording of %s %q", added.ID, added.File, added.Size, added.What.Kind, added.What.Title)
			writeJSON(w, 201, map[string]any{"recording": added})
			return
		}
		part.Close()
	}
	fail(w, 400, "no file in the upload (it must come after label, kind and id)")
}

// checkWhat checks what was playing exists, and fills in its title.
func (s *Server) checkWhat(w *listen.What) error {
	ids, title, err := s.whatIDs(*w)
	if err != nil {
		return err
	}
	if w.Start < 0 || w.Start >= len(ids) {
		return httpError{400, "the starting track is outside the album or play list"}
	}
	w.Title = title
	return nil
}

// whatIDs lists the pieces of what was playing, from its first track.
func (s *Server) whatIDs(w listen.What) ([]string, string, error) {
	switch w.Kind {
	case "piece":
		p, err := s.Lib.Get(w.ID)
		if err != nil {
			return nil, "", httpError{404, "no such piece"}
		}
		return []string{p.ID}, p.Title, nil
	case "album":
		a, err := s.Lib.Album(w.ID)
		if err != nil {
			return nil, "", httpError{404, "no such album"}
		}
		ids := make([]string, len(a.Tracks))
		for i, t := range a.Tracks {
			ids[i] = t.Piece.ID
		}
		return ids, a.Name, nil
	case "playlist":
		pl, pieces, err := s.Lib.GetPlaylist(w.ID)
		if err != nil {
			return nil, "", httpError{404, "no such play list"}
		}
		ids := make([]string, len(pieces))
		for i, p := range pieces {
			ids[i] = p.ID
		}
		return ids, pl.Name, nil
	}
	return nil, "", httpError{400, "say what was playing: kind piece, album or playlist, and its id"}
}

// transkunFixesSince is when the corrections for the owner's
// transcriptions began to play (installed 2026-12-09 20:45 EST): a
// recording added before it is checked against the transcriptions as they
// played then, on their collection's loudness map, uncorrected.
var transkunFixesSince = time.Date(2026, 12, 10, 1, 45, 0, 0, time.UTC)

// expectedFor is what played when rec was recorded: kept with the
// recording from its first analysis, so it never changes after; worked out
// (and kept) the first time.
func (s *Server) expectedFor(rec listen.Recording) (listen.Expected, error) {
	ls := s.listening()
	base, tracksPath := ls.store.Played(rec.ID)
	if b, err := os.ReadFile(tracksPath); err == nil {
		var tracks []listen.Track
		if err := json.Unmarshal(b, &tracks); err == nil {
			if perf, err := se.Load(base); err == nil {
				return listen.FromPerformance(perf, tracks), nil
			}
		}
	}
	var change func(*piano.Loudness)
	if rec.Added.Before(transkunFixesSince) {
		change = func(l *piano.Loudness) {
			l.Audio = piano.AudioFix{SoftKept: true, TrebleKept: true, DamperKept: true, MapKept: true}
		}
	}
	ex, perf, err := s.expectedWith(rec.What, s.playFixWith(change))
	if err != nil {
		return ex, err
	}
	if err := perf.Save(base); err == nil {
		if b, err := json.Marshal(ex.Tracks); err == nil {
			os.WriteFile(tracksPath, b, 0o644)
		}
	}
	return ex, nil
}

// expectedWith builds what the piano is told to play: the pieces joined
// as they play (with fix: playback's corrections, fits and pedal limits),
// and their places.
func (s *Server) expectedWith(w listen.What, fix library.Fix) (listen.Expected, *se.Performance, error) {
	ids, title, err := s.whatIDs(w)
	if err != nil {
		return listen.Expected{}, nil, err
	}
	if w.Start > 0 && w.Start < len(ids) {
		ids = ids[w.Start:]
	}
	base := s.DataDir
	if base == "" {
		base = os.TempDir()
	}
	work := filepath.Join(base, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		return listen.Expected{}, nil, err
	}
	dir, err := os.MkdirTemp(work, "listen-")
	if err != nil {
		return listen.Expected{}, nil, err
	}
	defer os.RemoveAll(dir)
	parts, _, err := s.Lib.Join(ids, dir, "q", title, fix)
	if err != nil {
		return listen.Expected{}, nil, err
	}
	perf, err := se.Load(filepath.Join(dir, "q"))
	if err != nil {
		return listen.Expected{}, nil, err
	}
	tracks := make([]listen.Track, len(parts))
	for i, p := range parts {
		t := listen.Track{PieceID: p.ID, Start: float64(p.StartMs) / 1000, End: float64(p.StartMs+p.DurationMs) / 1000}
		if piece, err := s.Lib.Get(p.ID); err == nil {
			t.Title = piece.Title
		}
		tracks[i] = t
	}
	return listen.FromPerformance(perf, tracks), perf, nil
}

func (s *Server) reanalyseListen(w http.ResponseWriter, r *http.Request) {
	ls := s.listening()
	rec, err := ls.store.Update(r.PathValue("id"), func(rec *listen.Recording) { rec.Status, rec.Error = listen.Queued, "" })
	if err != nil {
		listenError(w, err)
		return
	}
	ls.nudge()
	writeJSON(w, 202, map[string]any{"recording": rec})
}

func (s *Server) deleteListen(w http.ResponseWriter, r *http.Request) {
	if err := s.listening().store.Delete(r.PathValue("id")); err != nil {
		listenError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"recordings": s.listening().store.List()})
}

// listenAudio serves a recording's audio, to listen to it in the app.
func (s *Server) listenAudio(w http.ResponseWriter, r *http.Request) {
	path, err := s.listening().store.Audio(r.PathValue("id"))
	if err != nil {
		listenError(w, err)
		return
	}
	http.ServeFile(w, r, path)
}

// compareListen compares two tracks (a=ID, at=track, b=ID, bt=track; the
// same recording twice is allowed).
func (s *Server) compareListen(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ls := s.listening()
	side := func(idKey, trackKey string) (*listen.Result, listen.Recording, int, error) {
		rec, err := ls.store.Get(q.Get(idKey))
		if err != nil {
			return nil, rec, 0, err
		}
		res, err := ls.store.Result(rec.ID)
		if err != nil {
			return nil, rec, 0, err
		}
		if res == nil {
			return nil, rec, 0, httpError{409, "“" + rec.File + "” is not analysed yet"}
		}
		t, _ := strconv.Atoi(q.Get(trackKey))
		if t < 0 || t >= len(res.Tracks) {
			return nil, rec, 0, httpError{400, "no such track"}
		}
		return res, rec, t, nil
	}
	ra, reca, ta, err := side("a", "at")
	if err == nil {
		var rb *listen.Result
		var recb listen.Recording
		var tb int
		rb, recb, tb, err = side("b", "bt")
		if err == nil {
			c := listen.Compare(ra.TrackNotes(ta), rb.TrackNotes(tb))
			writeJSON(w, 200, map[string]any{"compare": c,
				"a": map[string]any{"recording": reca, "track": ta, "title": ra.Tracks[ta].Title},
				"b": map[string]any{"recording": recb, "track": tb, "title": rb.Tracks[tb].Title}})
			return
		}
	}
	if errors.Is(err, listen.ErrNotFound) {
		fail(w, 404, err.Error())
		return
	}
	playError(w, err)
}

// watchListen analyses queued recordings, one at a time, while the piano
// is idle. A recording left analysing (the service stopped) starts again,
// and one analysed by an older analysis (listen.ResultVersion) is
// analysed again.
func (s *Server) watchListen() {
	ls := s.listening()
	if n := ls.store.Requeue(); n > 0 {
		s.logf("listen: %d recording(s) to analyse again", n)
	}
	go func() {
		tick := time.NewTicker(time.Minute)
		defer tick.Stop()
		for {
			s.analyseQueued()
			select {
			case <-ls.wake:
			case <-tick.C:
			}
		}
	}()
}

// analyseQueued analyses every queued recording, oldest first.
func (s *Server) analyseQueued() {
	ls := s.listening()
	for {
		recs := ls.store.List()
		next := ""
		for i := len(recs) - 1; i >= 0; i-- {
			if recs[i].Status == listen.Queued {
				next = recs[i].ID
				break
			}
		}
		if next == "" {
			return
		}
		for busy(s.Deck.Status().State) {
			time.Sleep(2 * time.Second)
		}
		s.analyseOne(next)
	}
}

func (s *Server) analyseOne(id string) {
	ls := s.listening()
	rec, err := ls.store.Update(id, func(r *listen.Recording) { r.Status = listen.Analysing })
	if err != nil {
		return
	}
	ls.mu.Lock()
	ls.now = id
	ls.mu.Unlock()
	defer func() {
		ls.mu.Lock()
		ls.now = ""
		ls.mu.Unlock()
	}()
	failWith := func(err error) {
		s.logf("listen: %s: %v", id, err)
		ls.store.Update(id, func(r *listen.Recording) { r.Status, r.Error = listen.Failed, err.Error() })
	}
	t0 := time.Now()
	ex, err := s.expectedFor(rec)
	if err != nil {
		failWith(err)
		return
	}
	path, err := ls.store.Audio(id)
	if err != nil {
		failWith(err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	samples, err := listen.Decode(ctx, path)
	cancel()
	if err != nil {
		failWith(err)
		return
	}
	res := listen.Analyze(samples, ex)
	if listen.IsCalibration(res) {
		prev, prevID := s.calibrationBefore(rec)
		res.Calibration = listen.Calibrate(res, prev, prevID)
	}
	if _, err := ls.store.SaveResult(id, res); err != nil {
		failWith(err)
		return
	}
	s.logf("listen: %s analysed in %.1f s: %.0f s of recording, %d of %d tracks found, %.0f%% of the notes heard",
		id, time.Since(t0).Seconds(), res.Seconds, countFound(res), len(res.Tracks), 100*res.Heard)
	s.Deck.Publish(deck.Event{Type: "listen", Data: map[string]string{"id": id}})
}

func countFound(res listen.Result) int {
	n := 0
	for _, t := range res.Tracks {
		if t.Found {
			n++
		}
	}
	return n
}

// The calibration test (listen/calibration.go; docs/LISTEN.md): a piece
// the service makes, every key alone at five loudnesses and the pedal, kept
// hidden in the library ("Calibration tests") and played from the Listen
// tab; each recording of it compared with the one before.

// calibrationPiece is the test for this piano now (its notes kept within
// the keys' strike limits), added to the library if it is not there yet.
func (s *Server) calibrationPiece() (library.Piece, error) {
	lim := s.strikeLimits()
	perf := listen.CalibrationTest(func(k int) int {
		if lim == nil || k < 0 || k >= len(lim) {
			return 0
		}
		return int(lim[k])
	})
	kb, lp, sp, err := perf.Encode()
	if err != nil {
		return library.Piece{}, err
	}
	p, _, err := s.Lib.AddSet(fmt.Sprintf("Calibration test %d", listen.CalibrationVersion), kb, lp, sp, library.OriginImport, "Calibration test")
	if err != nil {
		return library.Piece{}, err
	}
	if p.Collection == listen.CalibrationCollection {
		return p, nil
	}
	title, coll, grade, notes, hidden := "Calibration test", listen.CalibrationCollection, library.GradeNative,
		"Made by the app: every key alone at five loudnesses (ff, f, mf, p, pp), held and let go with the pedal up, then chords held by the damper pedal and let go by its lift. Play it from the Listen tab and record it there.", true
	kw := []string{"calibration"}
	return s.Lib.Update(p.ID, library.Patch{Title: &title, Collection: &coll, Grade: &grade, Notes: &notes, Hidden: &hidden, Keywords: &kw})
}

// calibrationBefore is the calibration figures of the last test recorded
// before rec, if any.
func (s *Server) calibrationBefore(rec listen.Recording) (*listen.Calibration, string) {
	ls := s.listening()
	var best listen.Recording
	for _, r := range ls.store.List() {
		if r.ID == rec.ID || !r.Calibration || r.Status != listen.Done || !r.Added.Before(rec.Added) {
			continue
		}
		if best.ID == "" || r.Added.After(best.Added) {
			best = r
		}
	}
	if best.ID == "" {
		return nil, ""
	}
	res, err := ls.store.Result(best.ID)
	if err != nil || res == nil || res.Calibration == nil {
		return nil, ""
	}
	return res.Calibration, best.ID
}

// getCalibration says whether the test is in the library (without adding
// it), how long it plays, and the tests recorded so far, newest first.
func (s *Server) getCalibration(w http.ResponseWriter, r *http.Request) {
	var newest *library.Piece
	s.Lib.Each(func(p library.Piece) {
		if p.Collection == listen.CalibrationCollection && (newest == nil || p.AddedAt.After(newest.AddedAt)) {
			newest = &p
		}
	})
	var piece any
	seconds := 0.0
	if newest != nil {
		piece, seconds = *newest, float64(newest.DurationMs)/1000
	}
	tests := []listen.Recording{}
	for _, rec := range s.listening().store.List() {
		if rec.Calibration {
			tests = append(tests, rec)
		}
	}
	writeJSON(w, 200, map[string]any{"piece": piece, "seconds": seconds, "tests": tests,
		"levels": listen.CalibrationLevels, "names": listen.CalibrationLevelNames})
}

// makeCalibration adds the test to the library (or finds it) and returns it.
func (s *Server) makeCalibration(w http.ResponseWriter, r *http.Request) {
	p, err := s.calibrationPiece()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"piece": p, "seconds": float64(p.DurationMs) / 1000})
}
