package api

import (
	"net/http"
	"sort"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// Each collection's fit to this piano (docs/LIBRARIES.md): loudness and
// pedal depth, set by ear, applied to its pieces as they play.

func (s *Server) fitRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/fits", s.getFits)
	m.HandleFunc("PUT /api/v1/fits", s.putFits)
}

func (s *Server) fits() piano.Fits {
	if s.Fits == nil {
		return piano.Fits{}
	}
	f, err := s.Fits.Load()
	if err != nil {
		s.logf("fits: %v", err)
	}
	return f
}

// collectionInfo is a collection in the library, for the fits screen.
type collectionInfo struct {
	Name       string    `json:"name"`
	Pieces     int       `json:"pieces"`
	CapturedOn string    `json:"captured_on,omitempty"`
	Licence    string    `json:"licence,omitempty"`
	Sample     string    `json:"sample,omitempty"` // a piece to try the fit on
	Fit        piano.Fit `json:"fit"`
}

func (s *Server) getFits(w http.ResponseWriter, r *http.Request) {
	fs := s.fits()
	byName := map[string]*collectionInfo{}
	// One pass, no copy of the library (50,000 pieces).
	s.Lib.Each(func(p library.Piece) {
		if p.Collection == "" {
			return
		}
		c := byName[p.Collection]
		if c == nil {
			c = &collectionInfo{Name: p.Collection, CapturedOn: p.CapturedOn, Licence: p.Licence, Sample: p.ID}
			byName[p.Collection] = c
		} else if p.ID < c.Sample {
			c.Sample = p.ID // the same sample each time
		}
		c.Pieces++
	})
	out := []collectionInfo{}
	for _, c := range byName {
		c.Fit = fs.Collections[c.Name]
		if c.Fit.Damper == 0 {
			c.Fit.Damper = 100
		}
		if c.Fit.Soft == 0 {
			c.Fit.Soft = 100
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, 200, map[string]any{"on": fs.On, "collections": out,
		"limits": map[string]int{"min_speed": piano.MinFitSpeed, "max_speed": piano.MaxFitSpeed, "min_pedal": piano.MinFitPedal, "max_pedal": piano.MaxFitPedal}})
}

func (s *Server) putFits(w http.ResponseWriter, r *http.Request) {
	if s.Fits == nil {
		fail(w, 503, "no fits store")
		return
	}
	var req piano.Fits
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	saved, err := s.Fits.Save(req)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, saved)
}

// playFix is what playback does to each piece before the piano gets it:
// the recording corrections for a recording made here; for converted MIDI
// its collection's loudness map (piano/loudness.go); for a transcription
// of the owner's audio, Transkun's corrections (piano/transkun.go); its
// pedal map; its collection's fit;
// for converted MIDI the guard (no note louder than the native recordings'
// loudest); and always the pedal speed limits (piano.SafePedals), so no
// sudden full pedal move ever reaches the mechanism. An album's shaping
// (shape.go), the level and the strike limits follow in the deck.
func (s *Server) playFix() library.Fix { return s.playFixWith(nil) }

// playFixWith is playFix with the loudness settings changed first (a
// recording made before a setting existed is checked against what played
// then; listen.go).
func (s *Server) playFixWith(change func(*piano.Loudness)) library.Fix {
	corr := s.correctFix()
	fs, ls := s.fits(), s.loudness()
	if change != nil {
		change(&ls)
	}
	return func(p library.Piece, perf *se.Performance) (*se.Performance, bool, error) {
		changed := false
		if corr != nil {
			out, ch, err := corr(p, perf)
			if err != nil {
				return perf, false, err
			}
			perf, changed = out, ch
		}
		fitted, mapped := fitPiece(perf, p, fs, ls)
		if fitted {
			changed = true
		}
		if safePedals(perf, p, mapped) > 0 {
			changed = true
		}
		return perf, changed, nil
	}
}

// safePedals gives a piece's pedals what playback does to them: converted
// MIDI is slowed to safe speeds, with a gentle start and ending
// (piano.SafePedals). Native SE files (Wayne Stahnke's, Zenph's, the
// recordings made here) play exactly as recorded: "we don't want to
// manipulate Wayne's files since they were designed and encoded SE native"
// (the owner, 2026-12-07).
// mapped says which pedals the pedal map redrew (damper, soft): they move
// at the speed its lifts were made for (piano.SafeMappedPedals).
func safePedals(perf *se.Performance, p library.Piece, mapped [2]bool) int {
	if !piano.Converted(p.Grade) {
		return 0
	}
	return piano.SafeMappedPedals(perf, mapped[0], mapped[1])
}

// fitLoudness gives perf, a piece of p, its loudness for this piano: the
// collection's loudness map (converted MIDI), its fit, then the guard
// (converted MIDI). It reports whether any note changed.
func fitLoudness(perf *se.Performance, p library.Piece, fs piano.Fits, ls piano.Loudness) bool {
	fitted, _ := fitPiece(perf, p, fs, ls)
	return fitted
}

// fitPiece is fitLoudness, also saying which pedals the pedal map redrew
// (damper, soft), for their speed (safePedals).
func fitPiece(perf *se.Performance, p library.Piece, fs piano.Fits, ls piano.Loudness) (bool, [2]bool) {
	n := 0
	var mapped [2]bool
	// A version saved in the editor has all of this in its notes already
	// (it was opened as the piano plays it): only the guard, for safety.
	if p.AsDrawn {
		if piano.Converted(p.Grade) {
			n += piano.GuardConverted(perf)
		}
		return n > 0, mapped
	}
	// A transcription of the owner's own audio by Transkun takes its own
	// loudness scale, not its collection's map, then its soft pedal is
	// dropped, its treble softened and its damper retimed
	// (piano/transkun.go), each unless switched off.
	transkun := p.FromTranskun()
	if m, ok := ls.For(p.Collection, p.Grade); ok && (!transkun || ls.Audio.MapKept) {
		n += m.Apply(perf)
	}
	if transkun {
		r := piano.FixTranscription(perf, ls.Audio)
		n += r.Soft + r.Loudness + r.Treble + r.Damper
	}
	// The pedal map, piece by piece, before the fit (set by ear on top).
	if ls.MapsPedals(p.Collection, p.Grade) {
		r := piano.MapPedals(perf)
		n += r.Damper.Samples + r.Soft.Samples
		mapped = [2]bool{r.Damper.Samples > 0, r.Soft.Samples > 0}
	}
	if f, ok := fs.For(p.Collection); ok {
		n += f.Apply(perf)
	}
	if piano.Converted(p.Grade) {
		n += piano.GuardConverted(perf)
	}
	return n > 0, mapped
}

// markFixes sets a job's Corrected and Fitted from the pieces it plays.
// Fitted covers a collection's fit, its loudness map and its pedal map.
func (s *Server) markFixes(job *deck.Job, pieces []library.Piece) {
	c, fs, ls := s.corrections(), s.fits(), s.loudness()
	for _, p := range pieces {
		if c.Active() && p.NeedsCorrection() {
			job.Corrected = true
		}
		if p.AsDrawn {
			continue // plays as drawn: no fit, map or transcription correction
		}
		if _, ok := fs.For(p.Collection); ok {
			job.Fitted = true
		}
		if _, ok := ls.For(p.Collection, p.Grade); ok {
			job.Fitted = true
		}
		if ls.MapsPedals(p.Collection, p.Grade) {
			job.Fitted = true
		}
		if p.FromTranskun() && ls.Audio.Any() {
			job.Fitted = true
		}
	}
}
