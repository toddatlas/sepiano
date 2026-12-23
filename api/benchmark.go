package api

import (
	"math"
	"net/http"
	"path/filepath"
	"time"

	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// The loudness check (piano/benchmark.go; docs/LIBRARIES.md, "The loudness
// check"): an album's converted pieces, as they play, against Zenph's
// recordings for a Steinway. The converter asks for it (POST) once it has
// added an album's tracks: an album louder than Zenph's range is turned
// down with its shaping's loudness, unless the owner has set that by hand.

// albumCheck is the check's answer.
type albumCheck struct {
	Album string `json:"album"`
	piano.LoudnessCheck
	Loudness int  `json:"loudness"` // the album's loudness now (its shaping)
	ByHand   bool `json:"by_hand"`  // set, or put back as it is, by the owner: left alone
	Set      bool `json:"set"`      // this request changed it
}

// measureAlbum counts the album's converted notes as they play, before its
// shaping and the level, and their minutes.
func (s *Server) measureAlbum(a library.Album) (*piano.Histogram, float64) {
	fs, ls := s.fits(), s.loudness()
	h := &piano.Histogram{}
	minutes := 0.0
	for _, t := range a.Tracks {
		if !shapeable(t.Piece) {
			continue
		}
		perf, err := se.Load(filepath.Join(s.Lib.Dir(), t.Piece.ID))
		if err != nil {
			s.logf("loudness of %q: %v", a.Name, err)
			continue
		}
		fitPiece(perf, t.Piece, fs, ls)
		h.Add(perf.KB)
		minutes += float64(t.Piece.DurationMs) / 60000
	}
	return h, minutes
}

// checkAlbum compares an album's loudness with Zenph's; POST also turns a
// too loud one down.
func (s *Server) checkAlbum(w http.ResponseWriter, r *http.Request) {
	a, err := s.Lib.Album(r.PathValue("name"))
	if err != nil {
		fail(w, 404, "no such album")
		return
	}
	if n, _ := albumCounts(a); n == 0 {
		fail(w, 409, "this album holds only SE recordings, which always play as recorded")
		return
	}
	h, minutes := s.measureAlbum(a)
	out := albumCheck{Album: a.Name, LoudnessCheck: piano.CheckLoudness(h, minutes)}
	st := s.shaping()
	st.mu.Lock()
	cur := st.cur.Load()
	sh := cur.Albums[a.Name]
	out.ByHand = cur.ByHand(a.Name)
	want := 0
	if out.Verdict == piano.LoudnessTooLoud {
		want = out.Suggest
	}
	// Turned down, or an earlier check's setting changed: more tracks may
	// have been added since.
	if r.Method == http.MethodPost && !out.ByHand && sh.Loudness != want {
		sh = piano.Shape{Loudness: want, Auto: true, Updated: time.Now().UTC().Truncate(time.Second)}
		s.remeasure(a, &sh)
		if err = st.change(func(x *piano.Shapes) error { x.Albums[a.Name] = sh; return nil }); err == nil {
			out.Set = true
		}
	}
	out.Loudness = sh.Loudness
	st.mu.Unlock()
	if err != nil {
		fail(w, 503, err.Error())
		return
	}
	if out.Set {
		s.logf("loudness check of %q: %+.1f steps against Zenph's (limit %.1f, %.0f min): loudness set to %+d",
			a.Name, out.Steps, out.Limit, math.Round(minutes), want)
		s.reshape()
	}
	writeJSON(w, 200, out)
}
