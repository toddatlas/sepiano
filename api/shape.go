package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// Shaping an album (piano/shape.go; docs/LIBRARIES.md, "Shaping an
// album"): contrast and loudness for the converted pieces of an album, kept
// by album name in shapes.json. Each piece of a shaped album gets them as
// it plays, alone, as the album, or in a play list: the deck asks for each
// note's velocity as it sends the key stream (deck.Shaper), so a change
// made while the album plays reaches the notes not yet sent, as the volume
// does. They come after the loudness map and the fit (in the files the
// piano reads), and before the level and the strike limits (in the deck),
// with the guard again.

func (s *Server) shapeRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/shapes", s.listShapes)
	m.HandleFunc("GET /api/v1/albums/{name}/shape", s.getShape)
	m.HandleFunc("PUT /api/v1/albums/{name}/shape", s.putShape)
	m.HandleFunc("GET /api/v1/albums/{name}/loudness", s.checkAlbum)
	m.HandleFunc("POST /api/v1/albums/{name}/loudness", s.checkAlbum)
}

// shapeState is the shapes in effect: read once from shapes.json, then
// kept here, so the deck can ask for every note without reading a file.
type shapeState struct {
	store *piano.ShapeStore // nil without a data folder
	cur   atomic.Pointer[piano.Shapes]
	mu    sync.Mutex // one change at a time, the file and cur in step
}

func (s *Server) shaping() *shapeState {
	s.shapeOnce.Do(func() {
		st := &shapeState{}
		sh := piano.Shapes{Albums: map[string]piano.Shape{}}
		if s.DataDir != "" {
			st.store = &piano.ShapeStore{Path: filepath.Join(s.DataDir, "shapes.json")}
			if l, err := st.store.Load(); err != nil {
				s.logf("shapes: %v", err)
			} else {
				sh = l
			}
		}
		st.cur.Store(&sh)
		s.shapeSt = st
	})
	return s.shapeSt
}

// shapeOf is an album's shape now (as it is, if none).
func (s *Server) shapeOf(album string) piano.Shape {
	return s.shaping().cur.Load().Albums[album]
}

// change saves a change to the shapes and puts it into effect. Callers
// hold st.mu.
func (st *shapeState) change(f func(*piano.Shapes) error) error {
	if st.store == nil {
		return errors.New("shapes cannot be saved: no data folder")
	}
	saved, err := st.store.Update(f)
	if err != nil {
		return err
	}
	st.cur.Store(&saved)
	return nil
}

// shapeable says whether a piece takes its album's shaping: converted MIDI
// (performances, transcriptions, rolls, sequenced) in an album. Native SE
// files never do.
func shapeable(p library.Piece) bool { return p.Album != "" && piano.Converted(p.Grade) }

// albumCounts counts an album's tracks (the renderings it plays) that take
// its shaping, and those that play as recorded.
func albumCounts(a library.Album) (converted, native int) {
	for _, t := range a.Tracks {
		if shapeable(t.Piece) {
			converted++
		} else {
			native++
		}
	}
	return converted, native
}

// albumMiddle measures an album's middle loudness as recorded: the median
// velocity of the audible notes of its converted tracks; 0 if none.
func (s *Server) albumMiddle(a library.Album) (uint16, int) {
	var h piano.Histogram
	n := 0
	for _, t := range a.Tracks {
		if !shapeable(t.Piece) {
			continue
		}
		n++
		b, err := os.ReadFile(filepath.Join(s.Lib.Dir(), t.Piece.ID+".kb"))
		if err != nil {
			s.logf("shape of %q: %v", a.Name, err)
			continue
		}
		if k, err := se.ParseKB(b); err == nil {
			h.Add(k)
		}
	}
	if h.Notes == 0 {
		return 0, n
	}
	return h.Anchors().Median, n
}

// remeasure measures the album's middle again if its converted tracks have
// changed in number since (a disc of a set added later). Callers hold
// st.mu; sh is the album's shape now.
func (s *Server) remeasure(a library.Album, sh *piano.Shape) {
	if n, _ := albumCounts(a); sh.Middle > 0 && n == sh.Tracks {
		return
	}
	sh.Middle, sh.Tracks = s.albumMiddle(a)
}

// shapeLimits are a shape's ranges, for the app's sliders.
type shapeLimits struct {
	MinContrast  int `json:"min_contrast"`
	MaxContrast  int `json:"max_contrast"`
	ContrastStep int `json:"contrast_step"`
	MinLoudness  int `json:"min_loudness"`
	MaxLoudness  int `json:"max_loudness"`
	StepPercent  int `json:"loudness_step_percent"` // hammer speed per loudness step
}

var theShapeLimits = shapeLimits{piano.MinContrast, piano.MaxContrast, piano.ContrastStep,
	piano.MinShapeLoudness, piano.MaxShapeLoudness, 6}

// shapeView is an album's shaping, for its page.
type shapeView struct {
	Album    string `json:"album"`
	Contrast int    `json:"contrast"`
	Loudness int    `json:"loudness"`
	Shaped   bool   `json:"shaped"` // it changes anything
	Auto     bool   `json:"auto"`   // set by the loudness check, not by hand
	// Converted: tracks it applies to; Native: SE recordings, which play as
	// recorded.
	Converted int `json:"converted"`
	Native    int `json:"native"`
	// Middle: the album's middle loudness as it plays (SE velocity, smaller
	// is louder), what Contrast widens and narrows around; null until
	// shaped.
	Middle *int `json:"middle"`
	// Playing: a piece of this album is playing now, so a change is heard
	// within a few seconds; otherwise from the next time one plays.
	Playing bool        `json:"playing"`
	Updated *time.Time  `json:"updated"`
	Limits  shapeLimits `json:"limits"`
}

func (s *Server) viewShape(a library.Album) shapeView {
	sh := s.shapeOf(a.Name)
	v := shapeView{Album: a.Name, Contrast: 100, Loudness: sh.Loudness, Shaped: sh.Active(), Auto: sh.Active() && sh.Auto, Limits: theShapeLimits}
	if sh.Contrast != 0 {
		v.Contrast = sh.Contrast
	}
	v.Converted, v.Native = albumCounts(a)
	if v.Shaped {
		t := sh.Updated
		v.Updated = &t
		fs, ls := s.fits(), s.loudness()
		for _, tr := range a.Tracks {
			if p := tr.Piece; shapeable(p) && sh.Middle > 0 {
				m, _ := ls.For(p.Collection, p.Grade)
				f, _ := fs.For(p.Collection)
				mid := int(piano.AsPlayed(sh.Middle, m, f))
				v.Middle = &mid
				break
			}
		}
	}
	v.Playing = s.albumPlaying(a.Name)
	return v
}

// albumPlaying says whether a converted piece of the album is playing (or
// loading, or paused) now.
func (s *Server) albumPlaying(album string) bool {
	st := s.Deck.Status()
	switch st.State {
	case deck.Loading, deck.Playing, deck.Paused:
	default:
		return false
	}
	for _, t := range st.Tracks {
		if p, err := s.Lib.Get(t.Piece.ID); err == nil && p.Album == album && shapeable(p) {
			return true
		}
	}
	return false
}

func (s *Server) getShape(w http.ResponseWriter, r *http.Request) {
	a, err := s.Lib.Album(r.PathValue("name"))
	if err != nil {
		fail(w, 404, "no such album")
		return
	}
	writeJSON(w, 200, s.viewShape(a))
}

// putShape sets an album's contrast (%) and loudness (steps); 100 and 0
// put it back as it is. Either may be left out.
func (s *Server) putShape(w http.ResponseWriter, r *http.Request) {
	a, err := s.Lib.Album(r.PathValue("name"))
	if err != nil {
		fail(w, 404, "no such album")
		return
	}
	var req struct {
		Contrast *int `json:"contrast"`
		Loudness *int `json:"loudness"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	st := s.shaping()
	st.mu.Lock()
	sh := st.cur.Load().Albums[a.Name]
	if req.Contrast != nil {
		sh.Contrast = *req.Contrast
	}
	if req.Loudness != nil {
		sh.Loudness = *req.Loudness
	}
	sh.Auto = false // by hand now
	if err := sh.Check(); err != nil {
		st.mu.Unlock()
		fail(w, 400, err.Error())
		return
	}
	if sh.Active() {
		if n, _ := albumCounts(a); n == 0 {
			st.mu.Unlock()
			fail(w, 409, "this album holds only SE recordings, which always play as recorded: only pieces converted from CDs, YouTube or MIDI can be shaped")
			return
		}
		s.remeasure(a, &sh)
		if sh.Middle == 0 {
			st.mu.Unlock()
			fail(w, 409, "this album's converted pieces have no notes to shape")
			return
		}
		sh.Updated = time.Now().UTC().Truncate(time.Second)
	}
	err = st.change(func(x *piano.Shapes) error {
		x.Albums[a.Name] = sh // dropped by the store if it changes nothing
		delete(x.AsIs, a.Name)
		if !sh.Active() {
			if x.AsIs == nil {
				x.AsIs = map[string]time.Time{}
			}
			x.AsIs[a.Name] = time.Now().UTC().Truncate(time.Second)
		}
		return nil
	})
	st.mu.Unlock()
	if err != nil {
		code := 400
		if st.store == nil {
			code = 503
		}
		fail(w, code, err.Error())
		return
	}
	if sh.Active() {
		s.logf("shape of %q: contrast %d%%, loudness %+d (middle as recorded %d, %d tracks)", a.Name, sh.Contrast, sh.Loudness, sh.Middle, sh.Tracks)
	} else {
		s.logf("shape of %q: as it is", a.Name)
	}
	s.reshape()
	writeJSON(w, 200, s.viewShape(a))
}

// reshape tells the clients whether what plays is shaped now.
func (s *Server) reshape() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Deck.Reshape(ctx); err != nil {
		s.logf("shapes: %v", err)
	}
}

// listShapes lists the shaped albums.
func (s *Server) listShapes(w http.ResponseWriter, r *http.Request) {
	type entry struct {
		Album    string    `json:"album"`
		Contrast int       `json:"contrast"`
		Loudness int       `json:"loudness"`
		Updated  time.Time `json:"updated"`
	}
	out := []entry{}
	for name, sh := range s.shaping().cur.Load().Albums {
		c := sh.Contrast
		if c == 0 {
			c = 100
		}
		out = append(out, entry{name, c, sh.Loudness, sh.Updated})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Album < out[j].Album })
	writeJSON(w, 200, map[string]any{"albums": out, "limits": theShapeLimits})
}

// restoreShapes puts back shapes.json from a backup (only when this Pi has
// none; backup.go).
func (s *Server) restoreShapes(b []byte) error {
	var in piano.Shapes
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	st := s.shaping()
	st.mu.Lock()
	defer st.mu.Unlock()
	err := st.change(func(x *piano.Shapes) error {
		for name, sh := range in.Albums {
			x.Albums[name] = sh
		}
		if x.AsIs == nil {
			x.AsIs = in.AsIs
		}
		return nil
	})
	if err == nil {
		s.reshape()
	}
	return err
}

// shapeJob gives a job its albums' shaping (deck.Job.Shape), if any of its
// pieces (its tracks, in order) can take one: the shapes are read as the
// notes are sent, so one set while it plays is heard.
func (s *Server) shapeJob(job *deck.Job, pieces []library.Piece) {
	st := s.shaping()
	fs, ls := s.fits(), s.loudness()
	pl := &shapePlan{st: st}
	albums := map[string]bool{}
	for i, p := range pieces {
		var start uint32
		if i < len(job.Tracks) {
			start = uint32(job.Tracks[i].StartMs * se.TicksPerSecond / 1000)
		}
		t := shapeTrack{}
		if shapeable(p) {
			t.album = p.Album
			t.lmap, _ = ls.For(p.Collection, p.Grade)
			t.fit, _ = fs.For(p.Collection)
			albums[p.Album] = true
		}
		pl.starts = append(pl.starts, start)
		pl.tracks = append(pl.tracks, t)
	}
	if len(albums) == 0 {
		return
	}
	// A shaped album whose tracks changed since its middle was measured is
	// measured again (only then: it reads the album's files).
	for name := range albums {
		if !s.shapeOf(name).Active() {
			continue
		}
		a, err := s.Lib.Album(name)
		if err != nil {
			continue
		}
		st.mu.Lock()
		sh := st.cur.Load().Albums[name]
		before := sh
		if sh.Active() {
			s.remeasure(a, &sh)
		}
		if sh != before && sh.Middle > 0 && st.store != nil {
			if err := st.change(func(x *piano.Shapes) error { x.Albums[name] = sh; return nil }); err != nil {
				s.logf("shape of %q: %v", name, err)
			}
		}
		st.mu.Unlock()
	}
	job.Shape = pl
}

// shapePlan is one job's shaping: where each track starts, and its album.
type shapePlan struct {
	st     *shapeState
	starts []uint32 // ticks into the performance, in order
	tracks []shapeTrack
}

// shapeTrack is one track of a shapePlan.
type shapeTrack struct {
	album string             // "": never shaped
	lmap  *piano.LoudnessMap // its loudness map and fit, which the files
	fit   piano.Fit          // carry: the album's middle is put on their footing
}

// track is the track playing at tick.
func (pl *shapePlan) track(tick uint32) int {
	i := sort.Search(len(pl.starts), func(i int) bool { return pl.starts[i] > tick }) - 1
	return max(i, 0)
}

// Velocity shapes a note with its album's shape as it is now (deck.Shaper).
func (pl *shapePlan) Velocity(tick uint32, v uint16) uint16 {
	if len(pl.tracks) == 0 {
		return v
	}
	t := pl.tracks[pl.track(tick)]
	if t.album == "" {
		return v
	}
	sh, ok := pl.st.cur.Load().Albums[t.album]
	if !ok || !sh.Active() || sh.Middle == 0 {
		return v
	}
	return sh.Velocity(v, piano.AsPlayed(sh.Middle, t.lmap, t.fit))
}

// Shaped names the album whose shaping track i has now (deck.Shaper).
func (pl *shapePlan) Shaped(i int) string {
	if i < 0 || i >= len(pl.tracks) || pl.tracks[i].album == "" {
		return ""
	}
	name := pl.tracks[i].album
	if sh, ok := pl.st.cur.Load().Albums[name]; ok && sh.Active() && sh.Middle > 0 {
		return name
	}
	return ""
}
