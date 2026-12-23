package piano

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Shaping an album (docs/LIBRARIES.md, "Shaping an album"; the owner's
// request of 2026-12-06): two simple controls for an album of pieces
// converted from a CD, YouTube or MIDI, like a photo's contrast and
// exposure, set by ear while comparing transcriptions at the piano.
//
//   - Contrast widens or narrows the dynamic range around the album's middle
//     loudness: 100% as it is, 50% half as wide, 200% twice as wide.
//   - Loudness moves everything louder or softer, in steps of 6% hammer
//     speed: the volume's step.
//
// Both work on the loudness map's scale: an SE velocity is a time, the
// inverse of hammer speed, so they are worked out on its logarithm, where
// equal ratios stay equal ratios. A note at velocity v (after the loudness
// map and the collection's fit) becomes
//
//	v' = m · (v/m)^(c/100) / 1.06^L
//
// with m the album's middle on the same footing, c the contrast and L the
// loudness. 100% and 0 change nothing at all. Then three limits, each
// keeping the notes' order:
//   - no note is made softer than ShapeSoftest (400, the softest this
//     piano's calibration covers), or than it was if softer already, so
//     quiet notes still sound;
//   - the guard: no note louder than ConvertedLoudest (24), the native
//     recordings' loudest;
//   - audible notes stay audible (1 to 639); silent presses (0, or 640 and
//     more) are never touched.
//
// The level and the per-key strike limits follow, in the deck. Only the
// converted pieces of an album are shaped (Converted); native SE files
// (Zenph, Vienna, recordings made here) never are. The files never change.

// Limits of a shape.
const (
	MinContrast, MaxContrast           = 50, 200 // %
	ContrastStep                       = 5       // the app's slider steps
	MinShapeLoudness, MaxShapeLoudness = -8, 8   // steps
	// ShapeStep is one loudness step: 6% hammer speed, the volume's step
	// (deck.Subdue).
	ShapeStep = 1.06
	// ShapeSoftest: shaping makes no note softer than this, or than it was
	// if softer already: 400 is the softest velocity this piano's
	// calibration covers (deck.SoftLimit).
	ShapeSoftest = 400
)

// Shape is one album's shaping.
type Shape struct {
	// Contrast is the dynamic range around the album's middle, in %: 100 as
	// it is (0 is taken as 100).
	Contrast int `json:"contrast"`
	// Loudness is in steps of 6% hammer speed: +2 louder, −2 softer.
	Loudness int `json:"loudness"`
	// Middle is the album's middle loudness as recorded: the median SE
	// velocity of the audible notes of its converted tracks, before the
	// loudness map and the fit (which move it as they move the notes;
	// AsPlayed). Tracks is how many converted tracks it was measured from.
	Middle  uint16    `json:"middle"`
	Tracks  int       `json:"tracks"`
	Updated time.Time `json:"updated"`
	// Auto: set by the loudness check (benchmark.go) when the album was
	// added, not by hand; the check may set it again as tracks are added.
	Auto bool `json:"auto,omitempty"`
}

func (s Shape) normal() Shape {
	if s.Contrast == 0 {
		s.Contrast = 100
	}
	return s
}

// Active says whether the shape changes anything.
func (s Shape) Active() bool {
	s = s.normal()
	return s.Contrast != 100 || s.Loudness != 0
}

// Check checks a shape's ranges.
func (s Shape) Check() error {
	s = s.normal()
	if s.Contrast < MinContrast || s.Contrast > MaxContrast {
		return fmt.Errorf("contrast must be between %d%% and %d%%", MinContrast, MaxContrast)
	}
	if s.Loudness < MinShapeLoudness || s.Loudness > MaxShapeLoudness {
		return fmt.Errorf("loudness must be between %d and %+d steps", MinShapeLoudness, MaxShapeLoudness)
	}
	return nil
}

// Velocity shapes one velocity v of a converted piece around middle, both
// as played (after the loudness map and the fit). See the package comment
// above for the formula and the limits.
func (s Shape) Velocity(v, middle uint16) uint16 {
	s = s.normal()
	if !s.Active() || v == 0 || v >= SilentVelocity || middle == 0 || middle >= SilentVelocity {
		return v
	}
	lm := math.Log(float64(middle))
	y := lm + float64(s.Contrast)/100*(math.Log(float64(v))-lm) - float64(s.Loudness)*math.Log(ShapeStep)
	w := math.Round(math.Exp(y))
	w = min(w, max(float64(v), ShapeSoftest)) // still sounding
	w = max(w, ConvertedLoudest)              // the guard
	return uint16(min(max(w, 1), SilentVelocity-1))
}

// AsPlayed is a velocity of a converted piece as its collection's loudness
// map (nil: none) and fit play it: the album's middle on the same footing
// as the notes it is compared with.
func AsPlayed(v uint16, m *LoudnessMap, f Fit) uint16 {
	if v == 0 || v >= SilentVelocity {
		return v
	}
	if m != nil {
		v = m.Velocity(v)
	}
	return f.speedVelocity(v)
}

// speedVelocity is an audible velocity with the fit's loudness (Speed).
func (f Fit) speedVelocity(v uint16) uint16 {
	if f.Speed == 0 {
		return v
	}
	return clampVel(float64(v) * 100 / float64(100+f.Speed))
}

// Shapes are the albums' shapes, by album name (library.Piece.Album, the
// name albums are known by, as favorites.json keeps them).
type Shapes struct {
	Albums map[string]Shape `json:"albums"`
	// AsIs are the albums put back as they are by hand, and when: the
	// loudness check leaves them alone.
	AsIs map[string]time.Time `json:"as_is,omitempty"`
}

// ByHand says whether the owner has set the album's shaping, or put it back
// as it is: the loudness check then leaves it alone.
func (s Shapes) ByHand(album string) bool {
	if _, ok := s.AsIs[album]; ok {
		return true
	}
	sh, ok := s.Albums[album]
	return ok && sh.Active() && !sh.Auto
}

// ShapeStore keeps the shapes in a JSON file (shapes.json in the data
// folder: in the data backups, restored when absent).
type ShapeStore struct {
	Path string
	mu   sync.Mutex
}

// Load returns the saved shapes (none yet: an empty set).
func (s *ShapeStore) Load() (Shapes, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *ShapeStore) load() (Shapes, error) {
	out := Shapes{Albums: map[string]Shape{}}
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return Shapes{Albums: map[string]Shape{}}, fmt.Errorf("%s: %w", s.Path, err)
	}
	if out.Albums == nil {
		out.Albums = map[string]Shape{}
	}
	return out, nil
}

// Update changes the saved shapes under the store's lock, checks them, and
// drops those that change nothing.
func (s *ShapeStore) Update(change func(*Shapes) error) (Shapes, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.load()
	if err != nil {
		return cur, err
	}
	if err := change(&cur); err != nil {
		return cur, err
	}
	for name, sh := range cur.Albums {
		if name == "" {
			return cur, errors.New("a shape needs an album")
		}
		if err := sh.Check(); err != nil {
			return cur, fmt.Errorf("%s: %w", name, err)
		}
		if !sh.Active() {
			delete(cur.Albums, name)
		}
	}
	b, err := json.MarshalIndent(cur, "", "  ")
	if err != nil {
		return cur, err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return cur, err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return cur, err
	}
	return cur, os.Rename(tmp, s.Path)
}
