package piano

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"sepiano/se"
)

// The loudness map (docs/LIBRARIES.md, "The loudness map"; approved by the
// owner on 2026-11-28). Converted collections are far louder at the top
// than this piano's own recordings: MAESTRO's loudest notes are SE 12, its
// top 1% 27, where the owner's 305 Zenph Steinway files never go past 24
// and have their top 1% at 43. Each converted collection gets a smooth,
// order-preserving map, applied as it plays, that puts its loudest, top
// 0.1%, top 1%, median and softest 1% on the native figures. It is worked
// out on a log scale (an SE velocity is a time: the inverse of hammer
// speed), so equal ratios stay equal ratios. The files never change.
//
// At playback the order is: the map, the collection's fit (fit.go), the
// level (deck.Subdue), the guard (GuardConverted: no converted note louder
// than ConvertedLoudest, no audible note at SilentVelocity or more), and
// the strike limits last (deck.openPerf). The guard is applied before the
// level, with the fit; the level only ever makes notes softer and keeps
// them audible, so that never lets a louder note through. An album's
// shaping (shape.go) comes after the fit and before the level, in the deck,
// with the guard again.
//
// Native SE (Zenph, Vienna) and SE recordings exported as MIDI (Batik,
// grade se-midi) are this kind of data already and never mapped. Stahnke's
// own MIDI player (Tools → playmidi) plays the original MIDI file itself
// and bypasses all of this.

// Anchors are a collection's loudness figures, in SE velocity (smaller is
// louder), over every audible note of its pieces.
type Anchors struct {
	Loudest  uint16 `json:"loudest"`   // the loudest note
	Top01    uint16 `json:"top_0_1"`   // 0.1% of notes are this loud or louder
	Top1     uint16 `json:"top_1"`     // 1% are this loud or louder
	Median   uint16 `json:"median"`    // half are louder
	Softest1 uint16 `json:"softest_1"` // 1% are this soft or softer
	Notes    int    `json:"notes"`     // audible notes measured
	Pieces   int    `json:"pieces"`    // pieces measured
}

// Native are the owner's 305 Zenph Steinway files (542,595 audible notes),
// the figures every map aims at.
var Native = Anchors{Loudest: 24, Top01: 35, Top1: 43, Median: 91, Softest1: 288, Notes: 542595, Pieces: 305}

// ConvertedLoudest is the loudest a converted note may play: the loudest
// note of the native recordings.
const ConvertedLoudest = 24

// Valid says whether the anchors can make a map: measured, in order, and
// audible.
func (a Anchors) Valid() bool {
	return a.Notes > 0 && a.Loudest > 0 && a.Loudest <= a.Top01 && a.Top01 <= a.Top1 && a.Top1 <= a.Median &&
		a.Median <= a.Softest1 && a.Softest1 < SilentVelocity
}

// Histogram counts audible notes by velocity, for Anchors.
type Histogram struct {
	Counts [SilentVelocity]int
	Notes  int
	Pieces int
}

// Add counts the audible notes of a .kb.
func (h *Histogram) Add(k *se.KB) {
	h.Pieces++
	for _, e := range k.Events {
		if !e.On || e.Filler() || e.Vel == 0 || e.Vel >= SilentVelocity {
			continue
		}
		h.Counts[e.Vel]++
		h.Notes++
	}
}

// Anchors works the figures out: each is the velocity of the note at that
// rank, counted from the loudest (nearest rank).
func (h *Histogram) Anchors() Anchors {
	a := Anchors{Notes: h.Notes, Pieces: h.Pieces}
	if h.Notes == 0 {
		return a
	}
	at := h.At
	a.Loudest, a.Top01, a.Top1, a.Median, a.Softest1 = at(0), at(0.001), at(0.01), at(0.5), at(0.99)
	return a
}

// At is the velocity of the note at rank q (0 the loudest, 1 the softest),
// counted from the loudest (nearest rank).
func (h *Histogram) At(q float64) uint16 {
	rank := max(int(math.Ceil(q*float64(h.Notes))), 1)
	n := 0
	for v, c := range h.Counts {
		if n += c; n >= rank {
			return uint16(v)
		}
	}
	return SilentVelocity - 1
}

// LoudnessMap moves a collection's velocities onto the native figures.
type LoudnessMap struct {
	xs, ys []float64 // anchor points, log velocity: the collection's, the native
}

// NewLoudnessMap maps from a collection's anchors onto to (Native). Anchors
// that coincide (a collection whose loudest notes are all one velocity)
// keep the softer of their targets.
func NewLoudnessMap(from, to Anchors) (*LoudnessMap, error) {
	if !from.Valid() || !to.Valid() {
		return nil, errors.New("the loudness figures are not usable")
	}
	src := []uint16{from.Loudest, from.Top01, from.Top1, from.Median, from.Softest1}
	dst := []uint16{to.Loudest, to.Top01, to.Top1, to.Median, to.Softest1}
	m := &LoudnessMap{}
	for i := range src {
		x, y := math.Log(float64(src[i])), math.Log(float64(dst[i]))
		if n := len(m.xs); n > 0 && x == m.xs[n-1] {
			m.ys[n-1] = y // the later, softer target
			continue
		}
		m.xs, m.ys = append(m.xs, x), append(m.ys, y)
	}
	return m, nil
}

// Velocity maps one audible velocity. Between anchors it follows the
// straight line on the log scale; past the ends, the end segments' slopes
// (one point only: the ratio). The result stays audible.
func (m *LoudnessMap) Velocity(v uint16) uint16 {
	if v == 0 || v >= SilentVelocity {
		return v
	}
	x := math.Log(float64(v))
	n := len(m.xs)
	var y float64
	switch {
	case n == 1:
		y = m.ys[0] + x - m.xs[0]
	default:
		i := sort.SearchFloat64s(m.xs, x) // first anchor at or above x
		i = min(max(i, 1), n-1)           // the segment, or an end one
		x0, x1, y0, y1 := m.xs[i-1], m.xs[i], m.ys[i-1], m.ys[i]
		y = y0 + (x-x0)*(y1-y0)/(x1-x0)
	}
	return uint16(min(max(math.Round(math.Exp(y)), 1), SilentVelocity-1))
}

// Apply maps every audible note of p and returns how many changed.
func (m *LoudnessMap) Apply(p *se.Performance) int {
	n := 0
	for i := range p.KB.Events {
		e := &p.KB.Events[i]
		if !e.On || e.Filler() || e.Vel == 0 || e.Vel >= SilentVelocity {
			continue
		}
		if v := m.Velocity(e.Vel); v != e.Vel {
			e.Vel = v
			n++
		}
	}
	return n
}

// GuardConverted keeps every audible note of a converted piece within what
// the native recordings use: none louder than ConvertedLoudest. Silent
// presses stay silent. It returns how many notes it changed.
func GuardConverted(p *se.Performance) int {
	n := 0
	for i := range p.KB.Events {
		e := &p.KB.Events[i]
		if !e.On || e.Filler() || e.Vel == 0 || e.Vel >= SilentVelocity {
			continue
		}
		if e.Vel < ConvertedLoudest {
			e.Vel = ConvertedLoudest
			n++
		}
	}
	return n
}

// Converted says whether a grade is converted from MIDI performance data,
// the kind the map and the guard are for (library.Grade*: performance,
// transcribed, roll, sequenced). Native SE and se-midi are not.
func Converted(grade string) bool {
	switch grade {
	case "performance", "transcribed", "roll", "sequenced":
		return true
	}
	return false
}

// CollectionLoudness is one collection's map: its measured anchors and
// whether the map is on.
type CollectionLoudness struct {
	Anchors  Anchors   `json:"anchors"`
	On       bool      `json:"on"`
	Measured time.Time `json:"measured"`
	// The pedal map (pedalmap.go) is on unless PedalsOff; Pedals is how
	// the collection's pedals measured, as recorded and as mapped.
	PedalsOff bool          `json:"pedals_off,omitempty"`
	Pedals    *PedalSummary `json:"pedals,omitempty"`
}

// Loudness is every converted collection's map, by collection name ("" for
// converted pieces in no collection). It holds the pedal maps' switches
// too: on unless PedalsOff.
type Loudness struct {
	On          bool                          `json:"on"`
	PedalsOff   bool                          `json:"pedals_off,omitempty"`
	Collections map[string]CollectionLoudness `json:"collections"`
	// Audio: the corrections for pieces transcribed from audio by
	// Transkun (transkun.go), each on unless switched off.
	Audio AudioFix `json:"audio,omitempty"`
}

// MapsPedals says whether the pedal map applies to a piece of collection
// and grade: converted MIDI, unless switched off for all or for its
// collection.
func (l Loudness) MapsPedals(collection, grade string) bool {
	if l.PedalsOff || !Converted(grade) {
		return false
	}
	return !l.Collections[collection].PedalsOff
}

// ByEar are the collections whose map starts off, to be decided by
// listening (the owner, 2026-11-28): SUPRA's Welte rolls, whose loudness
// is modelled from the roll's expression system, not measured.
var ByEar = map[string]bool{"SUPRA Welte-Mignon rolls": true}

// For returns the map for a piece of collection and grade, if one applies.
func (l Loudness) For(collection, grade string) (*LoudnessMap, bool) {
	if !l.On || !Converted(grade) {
		return nil, false
	}
	c, ok := l.Collections[collection]
	if !ok || !c.On {
		return nil, false
	}
	m, err := NewLoudnessMap(c.Anchors, Native)
	return m, err == nil
}

// LoudnessStore keeps the maps in a JSON file.
type LoudnessStore struct {
	Path string
	mu   sync.Mutex
}

// Load returns the saved maps (none yet: on, so a measured collection is
// mapped at once).
func (s *LoudnessStore) Load() (Loudness, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *LoudnessStore) load() (Loudness, error) {
	l := Loudness{On: true, Collections: map[string]CollectionLoudness{}}
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return Loudness{On: true, Collections: map[string]CollectionLoudness{}}, fmt.Errorf("%s: %w", s.Path, err)
	}
	if l.Collections == nil {
		l.Collections = map[string]CollectionLoudness{}
	}
	return l, nil
}

// Update changes the saved maps under the store's lock.
func (s *LoudnessStore) Update(change func(*Loudness) error) (Loudness, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.load()
	if err != nil {
		return l, err
	}
	if err := change(&l); err != nil {
		return l, err
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return l, err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return l, err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return l, err
	}
	return l, os.Rename(tmp, s.Path)
}
