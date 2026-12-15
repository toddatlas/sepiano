package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"

	"sepiano/deck"
	"sepiano/edit"
	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// The piano-roll editor: a piece as notes and pedal curves, saved as an
// edited copy (the original is never changed), and heard from any point.
// docs/RECORDING-EDITOR.md.

// PreviewLead is the silence before a preview from the middle of a piece,
// while the pedals take their places.
const PreviewLead = se.TicksPerSecond

// PreviewPerformer marks a preview in the deck's status, so the editor can
// follow it with its playhead.
const PreviewPerformer = "Editor preview"

// maxEditBody limits an editor request: a long piece's notes and pedal
// curves as JSON.
const maxEditBody = 32 << 20

type performanceJSON struct {
	Piece        library.Piece `json:"piece"`
	TickHz       int           `json:"tick_hz"`
	End          uint32        `json:"end"`
	Text         string        `json:"text"`
	Notes        [][4]uint32   `json:"notes"` // key, on, off, velocity
	Damper       []int         `json:"damper"`
	DamperPeriod int           `json:"damper_period"`
	Soft         []int         `json:"soft"`
	SoftPeriod   int           `json:"soft_period"`
	Kept         int           `json:"kept"`   // events that are not notes: the sostenuto pedal, marks outside the keyboard
	Others       [][4]uint32   `json:"others"` // those events: tick, key, 1 if a press (sostenuto down), velocity
	// AsPlayed: the notes and pedals are as the piano plays them, the
	// piece's playback corrections in them (loadAsPlayed).
	AsPlayed bool `json:"as_played,omitempty"`
}

type editRequest struct {
	Notes  [][4]int64 `json:"notes"`
	Damper []int      `json:"damper"`
	Soft   []int      `json:"soft"`
	End    int64      `json:"end"`
	Title  string     `json:"title"`
	// Replace (saving): the new version takes the piece's place in its
	// album, its play lists, its star and Up next; otherwise it is a
	// separate copy. Note: what was changed, for the version's notes.
	Replace bool   `json:"replace"`
	Note    string `json:"note"`
	From    int64  `json:"from"`
	To      int64  `json:"to"` // preview: stop here (0: to the end)
	// Corrected says the recording corrections are in these notes.
	Corrected bool `json:"corrected"`
	// Interrupt (preview): stop what is playing, if it is not a preview.
	Interrupt bool `json:"interrupt"`
	// Others replaces the events that are not notes (as GET gives them),
	// moved with the time edits; left out, they stay as they are.
	Others *[][4]int64 `json:"others"`

	// asPlayed and mapped: the piece was opened as the piano plays it
	// (loadAsPlayed), so its corrections are in the notes already.
	asPlayed bool
	mapped   [2]bool
}

func ints(b []byte) []int {
	out := make([]int, len(b))
	for i, v := range b {
		out[i] = int(v)
	}
	return out
}

// loadDoc reads a piece's performance as the editor sees it.
func (s *Server) loadDoc(id string) (library.Piece, edit.Doc, error) {
	p, err := s.Lib.Get(id)
	if err != nil {
		return library.Piece{}, edit.Doc{}, err
	}
	dir, base, err := s.Lib.Files(id)
	if err != nil {
		return library.Piece{}, edit.Doc{}, err
	}
	perf, err := se.Load(filepath.Join(dir, base))
	if err != nil {
		return library.Piece{}, edit.Doc{}, err
	}
	return p, edit.FromPerformance(perf), nil
}

// loadAsPlayed is loadDoc with the piece as the piano plays it: the
// playback corrections that belong to the piece (a transcription's, its
// collection's loudness and pedal maps and fit, the guard) put into its
// notes and pedals, so what the editor shows, "Hear here" plays and a
// saved version (AsDrawn) plays are what the piano plays (the owner,
// 2026-12-15: editing a transcription had dropped its corrections). Global
// settings (the level, software voicing) and an album's shaping stay
// outside. asPlayed says whether anything changed; mapped, which pedals
// the pedal map redrew (for their speed, safePedals). Recordings made here
// keep their own way: their corrections are applied in the editor.
func (s *Server) loadAsPlayed(id string) (p library.Piece, d edit.Doc, asPlayed bool, mapped [2]bool, err error) {
	p, err = s.Lib.Get(id)
	if err != nil {
		return
	}
	dir, base, err := s.Lib.Files(id)
	if err != nil {
		return
	}
	perf, err := se.Load(filepath.Join(dir, base))
	if err != nil {
		return
	}
	asPlayed, mapped = fitPiece(perf, p, s.fits(), s.loudness())
	return p, edit.FromPerformance(perf), asPlayed, mapped, nil
}

func (s *Server) getPerformance(w http.ResponseWriter, r *http.Request) {
	p, d, asPlayed, _, err := s.loadAsPlayed(r.PathValue("id"))
	if errors.Is(err, library.ErrNotFound) {
		fail(w, 404, "no such piece")
		return
	}
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	out := performanceJSON{Piece: p, TickHz: se.TicksPerSecond, End: d.End, Text: d.Text, AsPlayed: asPlayed,
		Notes: make([][4]uint32, len(d.Notes)), Damper: ints(d.Damper), DamperPeriod: se.DamperPeriod,
		Soft: ints(d.Soft), SoftPeriod: se.SoftPeriod, Kept: len(d.Other), Others: make([][4]uint32, len(d.Other))}
	for i, e := range d.Other {
		on := uint32(0)
		if e.On {
			on = 1
		}
		out.Others[i] = [4]uint32{e.Tick, uint32(e.Key), on, uint32(e.Vel)}
	}
	for i, n := range d.Notes {
		out.Notes[i] = [4]uint32{uint32(n.Key), n.On, n.Off, uint32(n.Vel)}
	}
	writeJSON(w, 200, out)
}

// editedDoc reads an editor request and applies it to the piece's own
// performance, which supplies what the editor does not show.
func (s *Server) editedDoc(w http.ResponseWriter, r *http.Request) (library.Piece, edit.Doc, editRequest, bool) {
	var req editRequest
	body := http.MaxBytesReader(w, r.Body, maxEditBody)
	if err := json.NewDecoder(body).Decode(&req); err != nil && err != io.EOF {
		fail(w, 400, "bad request body: "+err.Error())
		return library.Piece{}, edit.Doc{}, req, false
	}
	// The piece as the editor showed it: as the piano plays it. Pedals the
	// request leaves out (unchanged) are those, not the stored ones.
	p, d, asPlayed, mapped, err := s.loadAsPlayed(r.PathValue("id"))
	if errors.Is(err, library.ErrNotFound) {
		fail(w, 404, "no such piece")
		return p, d, req, false
	}
	if err != nil {
		fail(w, 500, err.Error())
		return p, d, req, false
	}
	req.asPlayed, req.mapped = asPlayed, mapped
	bad := func(msg string) (library.Piece, edit.Doc, editRequest, bool) {
		fail(w, 400, msg)
		return p, d, req, false
	}
	notes, err := notesFrom(req.Notes)
	if err != nil {
		return bad(err.Error())
	}
	d.Notes = notes
	for _, c := range []struct {
		src  []int
		dst  *[]byte
		name string
	}{{req.Damper, &d.Damper, "damper"}, {req.Soft, &d.Soft, "soft pedal"}} {
		if c.src == nil {
			continue // unchanged
		}
		*c.dst = make([]byte, len(c.src))
		for i, v := range c.src {
			if v < 0 || v > 255 {
				return bad(fmt.Sprintf("%s sample %d is out of range (0 to 255)", c.name, i))
			}
			(*c.dst)[i] = byte(v)
		}
	}
	if req.Others != nil {
		// The sostenuto pedal (key 0) and the marks outside the keyboard,
		// as the editor moved them. A note's key (21–108) or the filler
		// (127) is not one of them.
		others := *req.Others
		if len(others) > edit.MaxNotes {
			return bad("too many events that are not notes")
		}
		d.Other = make([]se.Event, 0, len(others))
		for i, o := range others {
			tick, key, on, vel := o[0], o[1], o[2], o[3]
			if tick < 0 || tick > edit.MaxTicks || key < 0 || key >= se.FillerKey || (key >= edit.Lowest && key <= edit.Highest) || vel < 0 || vel > se.MaxVelocity {
				return bad(fmt.Sprintf("event %d (not a note) is out of range", i+1))
			}
			e := se.Event{Tick: uint32(tick), Key: uint8(key), On: on != 0}
			if e.On && e.Key != 0 {
				e.Vel = uint16(vel)
			}
			d.Other = append(d.Other, e)
		}
	}
	if req.End > 0 && req.End <= edit.MaxTicks {
		d.End = uint32(req.End)
	}
	if err := d.Check(); err != nil {
		return bad(err.Error())
	}
	return p, d, req, true
}

// saveEdit stores an edited performance as a new version of the piece
// (library.SaveVersion: nothing is ever written over). With replace it
// takes the piece's place: its album and track, its star, its play lists
// and Up next; otherwise it is a separate copy.
func (s *Server) saveEdit(w http.ResponseWriter, r *http.Request) {
	p, d, req, ok := s.editedDoc(w, r)
	if !ok {
		return
	}
	perf, err := d.Performance()
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	saved, dup, err := s.Lib.SaveVersion(p, perf, library.NewVersion{Note: req.Note, Corrected: req.Corrected, Replace: req.Replace})
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	if !dup {
		if req.Replace {
			s.repointUpNext(p.ID, saved.ID)
			s.logf("version %d of %s saved (%s), in place of %s", saved.Version, saved.VersionOf, saved.ID, p.ID)
		} else {
			s.logf("version %d of %s saved (%s), a separate copy", saved.Version, saved.VersionOf, saved.ID)
		}
		s.libraryChanged(saved.ID)
	}
	writeJSON(w, 201, map[string]any{"piece": saved, "duplicate": dup, "replaced": req.Replace && !dup})
}

// getVersions lists the versions of a piece (the original first).
func (s *Server) getVersions(w http.ResponseWriter, r *http.Request) {
	vs, err := s.Lib.Versions(r.PathValue("id"))
	if errors.Is(err, library.ErrNotFound) {
		fail(w, 404, "no such piece")
		return
	}
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"versions": vs})
}

// useVersion puts a version back in place of the one in use: its album
// place, its star, its play lists and Up next.
func (s *Server) useVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, before, err := s.Lib.UseVersion(id)
	if errors.Is(err, library.ErrNotFound) {
		fail(w, 404, "no such piece")
		return
	}
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	if before != "" {
		s.repointUpNext(before, id)
	}
	s.logf("version %s of %s put back in use", id, p.VersionOf)
	s.libraryChanged(id)
	writeJSON(w, 200, map[string]any{"piece": p})
}

// preview plays an edited performance from a point, without saving it:
// from tick `from`, after a second for the pedals to take their places.
// Software voicing applies, as it does to every piece.
func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	p, d, req, ok := s.editedDoc(w, r)
	if !ok {
		return
	}
	if s.mayStart(req.Interrupt, PreviewPerformer) != nil {
		failPlaying(w)
		return
	}
	s.cancelSkip() // something else was chosen
	if req.From < 0 || req.From > int64(d.End) {
		fail(w, 400, "from is outside the piece")
		return
	}
	// A recording made here plays with the corrections, unless they are
	// already in the notes.
	corrected := false
	if c := s.corrections(); c.Active() && p.NeedsCorrection() && !req.Corrected {
		corrected = c.Apply(&d) > 0
	}
	part := d.From(uint32(req.From), PreviewLead)
	if req.To > req.From && req.To <= int64(d.End) {
		// Only the range from..to, then a second to ring off.
		cut := uint32(req.To)
		if req.From > 0 {
			cut = uint32(req.To-req.From) + PreviewLead
		}
		part = part.Until(cut, se.TicksPerSecond)
	}
	perf, err := part.Performance()
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	// The collection's loudness map and fit, and the guard, as playback
	// gives them; already in the notes when the editor opened the piece as
	// the piano plays it.
	fitted, mapped := req.asPlayed, req.mapped
	if !req.asPlayed {
		fitted, mapped = fitPiece(perf, p, s.fits(), s.loudness())
	}
	// Converted MIDI's pedals slowed as playback slows them; a start or end
	// the preview makes, eased for any piece (a native file's own pedals
	// play as recorded).
	safePedals(perf, p, mapped)
	if req.From > 0 {
		piano.GentleStart(perf)
	}
	if req.To > req.From && req.To < int64(d.End) {
		piano.GentleEnding(perf)
	}
	dir, err := s.playDir()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	if err := perf.Save(filepath.Join(dir, "e")); err != nil {
		fail(w, 500, err.Error())
		return
	}
	job := deck.Job{Piece: deck.PieceRef{ID: p.ID, Title: p.Title, Performer: PreviewPerformer},
		Dir: dir, Name: "e", Duration: perf.Duration(), Corrected: corrected, Fitted: fitted}
	s.shapeJob(&job, []library.Piece{p}) // its album's shaping, as playback gives it
	if err := s.voice(&job, true); err != nil {
		fail(w, 500, err.Error())
		return
	}
	ctx, cancel := cmdContext(r)
	defer cancel()
	if err := s.Deck.Play(ctx, job); err != nil {
		deckError(w, err)
		return
	}
	s.qmu.Lock()
	s.queue = queue{}
	s.qmu.Unlock()
	writeJSON(w, 202, s.Deck.Status())
}
