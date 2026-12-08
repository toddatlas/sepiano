package api

import (
	"fmt"
	"net/http"
	"path/filepath"
	"sync"

	"sepiano/align"
	"sepiano/edit"
	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// Where a work a set's recording holds starts in it (the owner,
// 2026-12-06: "Holds No. 15" should play from there). The work's notes, as
// the best performance of it alone plays them (Best first), are aligned
// with the recording's (package align). Results are worked out when first
// asked for and kept in memory: nothing is written to the data folder.

// insideRefs is how many performances of a work alone are tried, best
// first, before the place is given up for unknown.
const insideRefs = 3

// insideReply is where a held work plays in a set's recording.
type insideReply struct {
	WorkID     string  `json:"work_id"`
	StartMs    int64   `json:"start_ms"`   // its first note
	EndMs      int64   `json:"end_ms"`     // where it stops sounding
	Confidence float64 `json:"confidence"` // 0 to 1: the share of notes found both ways
	// The performance of the work alone it was found by.
	ReferenceID        string `json:"reference_id"`
	ReferenceTitle     string `json:"reference_title"`
	ReferencePerformer string `json:"reference_performer,omitempty"`
}

// insideCache keeps alignments (by recording and reference) and the notes
// of the recordings last read (Server.inside).
type insideCache struct {
	mu      sync.Mutex // one alignment at a time: the Pi has other work
	matches map[string]insideMatch
	notes   map[string]*align.Piece
	order   []string // notes, oldest first
}

type insideMatch struct {
	m  align.Match
	ok bool
}

const (
	insideMatches = 4000 // alignments kept
	insideNotes   = 6    // recordings' notes kept
)

// notesOf reads a piece's notes, or takes them from the cache. The caller
// holds c.mu.
func (c *insideCache) notesOf(s *Server, p library.Piece) (*align.Piece, error) {
	if c.notes == nil {
		c.notes = map[string]*align.Piece{}
	}
	if n := c.notes[p.ID]; n != nil {
		return n, nil
	}
	dir, base, err := s.Lib.Files(p.ID)
	if err != nil {
		return nil, err
	}
	perf, err := se.Load(filepath.Join(dir, base))
	if err != nil {
		return nil, err
	}
	n := align.FromPerformance(perf)
	if len(c.order) >= insideNotes {
		delete(c.notes, c.order[0])
		c.order = c.order[1:]
	}
	c.notes[p.ID] = n
	c.order = append(c.order, p.ID)
	return n, nil
}

// findInside finds where work workID plays in set (a recording that holds
// it): ok is false when no performance of it alone was found there with
// enough confidence; tried is how many were compared.
func (s *Server) findInside(set library.Piece, workID string) (res insideReply, ok bool, tried int) {
	c := &s.inside
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.matches == nil {
		c.matches = map[string]insideMatch{}
	}
	for _, ref := range s.Lib.Alone(workID, insideRefs, set.ID) {
		// tried counts the references there are: a recording too short for
		// all of them does not hold the piece (not_found), which is not
		// the same as having nothing to compare with (no_reference).
		tried++
		if ref.DurationMs > 2*set.DurationMs {
			continue // far longer than the whole recording: not in it
		}
		key := set.ID + "\x00" + ref.ID
		r, done := c.matches[key]
		if !done {
			sn, err := c.notesOf(s, set)
			if err != nil {
				s.logf("inside %s: %v", set.ID, err)
				return insideReply{}, false, tried
			}
			rn, err := c.notesOf(s, ref)
			if err != nil {
				s.logf("inside %s: reference %s: %v", set.ID, ref.ID, err)
				continue
			}
			r.m, r.ok = align.Find(sn, rn)
			if len(c.matches) >= insideMatches {
				clear(c.matches)
			}
			c.matches[key] = r
		}
		if r.ok {
			return insideReply{WorkID: workID, StartMs: int64(r.m.StartMs), EndMs: int64(r.m.EndMs), Confidence: r.m.Confidence,
				ReferenceID: ref.ID, ReferenceTitle: ref.Title, ReferencePerformer: ref.Performer}, true, tried
		}
	}
	return insideReply{}, false, tried
}

// getInside answers GET /pieces/{id}/inside/{work}: where the work starts
// and ends in this recording of a set that holds it.
func (s *Server) getInside(w http.ResponseWriter, r *http.Request) {
	set, err := s.Lib.Get(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "no such piece")
		return
	}
	workID := r.PathValue("work")
	if s.Lib.Holds(set.ID, workID) == nil {
		fail(w, 404, "this recording does not hold that piece")
		return
	}
	res, ok, tried := s.findInside(set, workID)
	switch {
	case tried == 0:
		// reason: why, for the app to say.
		writeJSON(w, 404, map[string]string{"error": "the library has no recording of this piece alone to compare with", "reason": "no_reference"})
	case !ok:
		writeJSON(w, 404, map[string]string{"error": "this piece could not be found in this recording", "reason": "not_found"})
	default:
		writeJSON(w, 200, res)
	}
}

// listInside answers GET /pieces/{id}/inside: the works this recording of
// a set holds, in the set's order (none for a recording of one work).
// Where each starts is asked for one at a time (getInside), each taking a
// moment the first time.
func (s *Server) listInside(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.Lib.Get(id); err != nil {
		fail(w, 404, "no such piece")
		return
	}
	works := s.Lib.HeldWorks(id)
	if works == nil {
		works = []library.Work{}
	}
	writeJSON(w, 200, map[string]any{"works": works})
}

// checkRange checks a play request's stretch (from_ms, to_ms): with a
// piece only, and within it.
func (s *Server) checkRange(req playRequest) error {
	if req.FromMs == 0 && req.ToMs == 0 {
		return nil
	}
	if req.Piece == "" {
		return httpError{400, "from_ms and to_ms go with a piece"}
	}
	p, err := s.Lib.Get(req.Piece)
	if err != nil {
		return httpError{404, "no such piece"}
	}
	if req.FromMs < 0 || req.FromMs >= p.DurationMs || req.ToMs < 0 || req.ToMs > 0 && req.ToMs <= req.FromMs {
		return httpError{400, "the stretch to play is outside the piece"}
	}
	return nil
}

// clock is a time in a piece as the app shows it: "19:31", "1:02:05".
func clock(ms int64) string {
	sec := (ms + 500) / 1000
	if sec >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// playRange cuts a performance to fromMs..toMs: from fromMs as playFrom
// does (0: from its beginning), then up to toMs and a second to ring off,
// the pedals let up gently (piano.GentleEnding: an ending the app makes, so
// native files too). toMs 0 plays to the end, as recorded.
func playRange(perf *se.Performance, fromMs, toMs int64) (*se.Performance, error) {
	part, err := playFrom(perf, fromMs)
	if err != nil || toMs <= 0 {
		return part, err
	}
	lead := int64(0)
	if fromMs > 0 {
		lead = PreviewLead
	}
	d := edit.FromPerformance(part)
	cut := uint32((toMs-fromMs)*se.TicksPerSecond/1000 + lead)
	if cut >= d.End {
		return part, nil
	}
	out, err := d.Until(cut, se.TicksPerSecond).Performance()
	if err != nil {
		return nil, err
	}
	piano.GentleEnding(out)
	return out, nil
}
