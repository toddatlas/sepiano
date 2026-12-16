package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// The loudness map for converted MIDI (piano/loudness.go; docs/LIBRARIES.md,
// "The loudness map"). Each converted collection's figures are measured once
// from its pieces, here on the Pi, while the piano is idle, and kept in
// loudness.json; again only if the collection grows by more than a tenth
// (an import) or the owner asks.

func (s *Server) loudnessRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/loudness", s.getLoudness)
	m.HandleFunc("PUT /api/v1/loudness", s.putLoudness)
	m.HandleFunc("POST /api/v1/loudness/measure", s.measureLoudness)
}

func (s *Server) loudness() piano.Loudness {
	if s.Loudness == nil {
		return piano.Loudness{}
	}
	l, err := s.Loudness.Load()
	if err != nil {
		s.logf("loudness: %v", err)
	}
	return l
}

// measureState is the measuring under way, for the Fits screen.
type measureState struct {
	mu         sync.Mutex
	collection string
	done       int
	total      int
	asked      map[string]bool // measure again, asked by the owner
	wake       chan struct{}
}

// convertedCollections counts each collection's converted pieces (edited
// copies left out: they hold edits, not the source's playing).
func (s *Server) convertedCollections() map[string][]string {
	out := map[string][]string{}
	s.Lib.Each(func(p library.Piece) {
		if piano.Converted(p.Grade) && p.Origin != library.OriginEdited {
			out[p.Collection] = append(out[p.Collection], p.ID)
		}
	})
	return out
}

// loudnessView is one converted collection on the Fits screen.
type loudnessView struct {
	Name     string        `json:"name"` // "" for converted pieces in no collection
	Pieces   int           `json:"pieces"`
	On       bool          `json:"on"`
	ByEar    bool          `json:"by_ear"` // to be decided by listening
	Anchors  piano.Anchors `json:"anchors"`
	Measured *time.Time    `json:"measured"`
	// Map shows what the collection's anchors become (the native figures)
	// and a few velocities between.
	Map [][2]int `json:"map"`
	// PedalsOn: the pedal map is on for this collection; Pedals how its
	// pedals measured, as recorded and as mapped (null until measured).
	PedalsOn bool                `json:"pedals_on"`
	Pedals   *piano.PedalSummary `json:"pedals"`
}

func (s *Server) getLoudness(w http.ResponseWriter, r *http.Request) {
	l := s.loudness()
	cols := s.convertedCollections()
	out := []loudnessView{}
	for name, ids := range cols {
		c, ok := l.Collections[name]
		v := loudnessView{Name: name, Pieces: len(ids), On: ok && c.On, ByEar: piano.ByEar[name], Anchors: c.Anchors, Map: [][2]int{},
			PedalsOn: !c.PedalsOff, Pedals: c.Pedals}
		if ok && !c.Measured.IsZero() {
			t := c.Measured
			v.Measured = &t
		}
		if m, err := piano.NewLoudnessMap(c.Anchors, piano.Native); err == nil {
			a := c.Anchors
			for _, x := range []uint16{a.Loudest, a.Top01, a.Top1, a.Median, a.Softest1, 400, 600} {
				if len(v.Map) == 0 || int(x) > v.Map[len(v.Map)-1][0] {
					v.Map = append(v.Map, [2]int{int(x), int(m.Velocity(x))})
				}
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	ms := s.measures()
	ms.mu.Lock()
	var measuring any
	if ms.collection != "" || ms.total > 0 {
		measuring = map[string]any{"collection": ms.collection, "done": ms.done, "total": ms.total}
	}
	ms.mu.Unlock()
	transkun := 0
	s.Lib.Each(func(p library.Piece) {
		if p.FromTranskun() && !p.AsDrawn && !p.Hidden {
			transkun++
		}
	})
	writeJSON(w, 200, map[string]any{"on": l.On, "collections": out, "native": piano.Native,
		"loudest": piano.ConvertedLoudest, "measuring": measuring,
		"pedals_on": !l.PedalsOff, "zenph_pedals": piano.ZenphPedals,
		"audio": audioView{Soft: !l.Audio.SoftKept, Treble: !l.Audio.TrebleKept, Damper: !l.Audio.DamperKept, Loudness: !l.Audio.MapKept, Pieces: transkun,
			LiftEarlierMs: piano.LiftEarlierMs, PressLaterMs: piano.PressLaterMs,
			TrebleC5: piano.TrebleFactor(76), TrebleC7: piano.TrebleFactor(96)}})
}

// audioView is the corrections for transcriptions of the owner's audio
// (piano/transkun.go): each on or off, and how many pieces they apply to.
type audioView struct {
	Soft          bool    `json:"soft"`     // the soft pedal dropped
	Treble        bool    `json:"treble"`   // the treble softened
	Damper        bool    `json:"damper"`   // the damper retimed
	Loudness      bool    `json:"loudness"` // Transkun's own loudness scale, not the collection's map
	Pieces        int     `json:"pieces"`
	LiftEarlierMs int     `json:"lift_earlier_ms"`
	PressLaterMs  int     `json:"press_later_ms"`
	TrebleC5      float64 `json:"treble_c5"` // the factor on velocity from C5 to C6
	TrebleC7      float64 `json:"treble_c7"` // at C7
}

// putLoudness switches the maps on or off: all of them ("on"), or one
// collection's ("collections": {name: {"on": …}}). The figures stay.
func (s *Server) putLoudness(w http.ResponseWriter, r *http.Request) {
	if s.Loudness == nil {
		fail(w, 503, "no loudness store")
		return
	}
	var req struct {
		On          *bool `json:"on"`
		PedalsOn    *bool `json:"pedals_on"`
		Collections map[string]struct {
			On       *bool `json:"on"`
			PedalsOn *bool `json:"pedals_on"`
		} `json:"collections"`
		Audio *struct {
			Soft     *bool `json:"soft"`
			Treble   *bool `json:"treble"`
			Damper   *bool `json:"damper"`
			Loudness *bool `json:"loudness"`
		} `json:"audio"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	cols := s.convertedCollections()
	l, err := s.Loudness.Update(func(l *piano.Loudness) error {
		if req.On != nil {
			l.On = *req.On
		}
		if req.PedalsOn != nil {
			l.PedalsOff = !*req.PedalsOn
		}
		if a := req.Audio; a != nil {
			if a.Soft != nil {
				l.Audio.SoftKept = !*a.Soft
			}
			if a.Treble != nil {
				l.Audio.TrebleKept = !*a.Treble
			}
			if a.Damper != nil {
				l.Audio.DamperKept = !*a.Damper
			}
			if a.Loudness != nil {
				l.Audio.MapKept = !*a.Loudness
			}
		}
		for name, c := range req.Collections {
			cur, ok := l.Collections[name]
			if c.On != nil {
				if !ok || cur.Anchors.Notes == 0 {
					return errors.New("no loudness measured yet for “" + name + "”")
				}
				cur.On = *c.On
			}
			if c.PedalsOn != nil {
				if _, conv := cols[name]; !conv {
					return errors.New("no converted pieces in “" + name + "”")
				}
				cur.PedalsOff = !*c.PedalsOn
			}
			l.Collections[name] = cur
		}
		return nil
	})
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, l)
}

// measureLoudness measures a collection again (?collection=NAME), as soon
// as the piano is idle.
func (s *Server) measureLoudness(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("collection")
	if _, ok := s.convertedCollections()[name]; !ok {
		fail(w, 404, "no converted pieces in that collection")
		return
	}
	ms := s.measures()
	ms.mu.Lock()
	ms.asked[name] = true
	ms.mu.Unlock()
	select {
	case ms.wake <- struct{}{}:
	default:
	}
	writeJSON(w, 202, map[string]string{"collection": name})
}

func (s *Server) measures() *measureState {
	s.measureOnce.Do(func() { s.measure = &measureState{asked: map[string]bool{}, wake: make(chan struct{}, 1)} })
	return s.measure
}

// Measuring waits this long after the library last changed (an import in
// progress), and looks again this often.
var (
	measureQuiet = 10 * time.Minute
	measureEvery = time.Minute
)

// watchLoudness measures the converted collections that need it, in the
// background, for as long as the server runs.
func (s *Server) watchLoudness() {
	if s.Loudness == nil {
		return
	}
	ms := s.measures()
	go func() {
		lastGen, changed := s.Lib.Generation(), time.Time{}
		tick := time.NewTicker(measureEvery)
		defer tick.Stop()
		for {
			if g := s.Lib.Generation(); g != lastGen {
				lastGen, changed = g, time.Now()
			}
			ms.mu.Lock()
			asked := len(ms.asked) > 0
			ms.mu.Unlock()
			if asked || time.Since(changed) >= measureQuiet {
				s.measureDue()
			}
			select {
			case <-tick.C:
			case <-ms.wake:
			}
		}
	}()
}

// measureDue measures each collection that has no figures yet, has grown by
// more than a tenth since, or was asked for.
func (s *Server) measureDue() {
	ms := s.measures()
	l := s.loudness()
	cols := s.convertedCollections()
	names := make([]string, 0, len(cols))
	for name := range cols {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		ids := cols[name]
		c, ok := l.Collections[name]
		ms.mu.Lock()
		asked := ms.asked[name]
		ms.mu.Unlock()
		if ok && !asked && c.Anchors.Notes > 0 && c.Pedals != nil && float64(len(ids)) <= 1.1*float64(c.Anchors.Pieces) {
			continue
		}
		a, ped, err := s.measureCollection(name, ids)
		if err != nil {
			s.logf("loudness of %q: %v", name, err)
			continue
		}
		_, err = s.Loudness.Update(func(l *piano.Loudness) error {
			cur, had := l.Collections[name]
			if !had {
				cur.On = !piano.ByEar[name]
			}
			cur.Anchors, cur.Measured = a, time.Now().UTC().Truncate(time.Second)
			cur.Pedals = &ped
			l.Collections[name] = cur
			return nil
		})
		if err != nil {
			s.logf("loudness: %v", err)
		}
		ms.mu.Lock()
		delete(ms.asked, name)
		ms.mu.Unlock()
		s.logf("loudness of %q: %d pieces, %d notes: %d/%d/%d/%d/%d; damper rests at %d (%.0f%% part lifted), mapped %d (%.0f%%)", name, a.Pieces, a.Notes,
			a.Loudest, a.Top01, a.Top1, a.Median, a.Softest1, ped.Damper.Rest, ped.Damper.Half*100, ped.DamperMapped.Rest, ped.DamperMapped.Half*100)
	}
}

// busy says whether the piano is playing, recording or running a program:
// then the memory card is the player's, and measuring waits.
func busy(st deck.State) bool {
	switch st {
	case deck.Idle, deck.Offline, deck.Connecting, deck.Fault:
		return false
	}
	return true
}

// measureCollection reads the pieces' .kb files and works their figures
// out, and their pedal files (.lp, .sp) for their pedals' figures.
func (s *Server) measureCollection(name string, ids []string) (piano.Anchors, piano.PedalSummary, error) {
	ms := s.measures()
	ms.mu.Lock()
	ms.collection, ms.done, ms.total = name, 0, len(ids)
	ms.mu.Unlock()
	defer func() {
		ms.mu.Lock()
		ms.collection, ms.done, ms.total = "", 0, 0
		ms.mu.Unlock()
	}()
	var h piano.Histogram
	var pedals piano.PedalSurvey
	dir := s.Lib.Dir()
	for i, id := range ids {
		for busy(s.Deck.Status().State) {
			time.Sleep(2 * time.Second)
		}
		b, err := os.ReadFile(filepath.Join(dir, id+".kb"))
		if err == nil {
			if k, err := se.ParseKB(b); err == nil {
				h.Add(k)
			}
		}
		perf := &se.Performance{}
		for _, f := range []struct {
			ext string
			dst **se.Pedal
		}{{".lp", &perf.Damper}, {".sp", &perf.Soft}} {
			if b, err := os.ReadFile(filepath.Join(dir, id+f.ext)); err == nil {
				*f.dst, _ = se.ParsePedal(b)
			}
		}
		if perf.Damper != nil || perf.Soft != nil {
			pedals.Add(perf)
		}
		ms.mu.Lock()
		ms.done = i + 1
		ms.mu.Unlock()
	}
	a := h.Anchors()
	if !a.Valid() {
		return a, piano.PedalSummary{}, errors.New("no audible notes to measure")
	}
	return a, pedals.Summary(), nil
}
