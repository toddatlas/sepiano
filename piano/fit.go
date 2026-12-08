package piano

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"

	"sepiano/se"
)

// A Fit adjusts one collection's pieces to this piano as they play
// (docs/LIBRARIES.md). Files from other pianos and sources come out a
// little "all over the place" here: a Bösendorfer's hammer speeds, or a
// Disklavier's MIDI loudness and pedal depth, are not this Steinway's. A
// fit is set by ear once per collection; the files never change, and it
// can be changed again at any time.
type Fit struct {
	// Speed is the loudness, in % hammer speed: +10 plays 10% faster
	// hammers (louder), −10 slower. Silent presses stay silent and audible
	// notes stay audible (at most velocity 639).
	Speed int `json:"speed"`
	// Damper and Soft scale the pedals' recorded depth, in %: 100 is as
	// recorded, 80 lifts the dampers 20% less, 120 more (up to fully).
	Damper int `json:"damper"`
	Soft   int `json:"soft"`
}

// Limits of a fit.
const (
	MinFitSpeed, MaxFitSpeed = -50, 100
	MinFitPedal, MaxFitPedal = 25, 200
)

// normal fills in an unset pedal scale as 100.
func (f Fit) normal() Fit {
	if f.Damper == 0 {
		f.Damper = 100
	}
	if f.Soft == 0 {
		f.Soft = 100
	}
	return f
}

// Active says whether the fit changes anything.
func (f Fit) Active() bool {
	f = f.normal()
	return f.Speed != 0 || f.Damper != 100 || f.Soft != 100
}

// Check checks a fit's ranges.
func (f Fit) Check() error {
	f = f.normal()
	if f.Speed < MinFitSpeed || f.Speed > MaxFitSpeed {
		return fmt.Errorf("loudness must be between %d%% and %+d%%", MinFitSpeed, MaxFitSpeed)
	}
	if f.Damper < MinFitPedal || f.Damper > MaxFitPedal || f.Soft < MinFitPedal || f.Soft > MaxFitPedal {
		return fmt.Errorf("pedal depth must be between %d%% and %d%%", MinFitPedal, MaxFitPedal)
	}
	return nil
}

// Apply fits p in place and returns how many notes and pedal samples it
// changed.
func (f Fit) Apply(p *se.Performance) int {
	f = f.normal()
	if !f.Active() {
		return 0
	}
	n := 0
	if f.Speed != 0 {
		for i := range p.KB.Events {
			e := &p.KB.Events[i]
			if !e.On || e.Key == 0 || e.Filler() || e.Vel == 0 || e.Vel >= SilentVelocity {
				continue
			}
			if v := f.speedVelocity(e.Vel); v != e.Vel {
				e.Vel = v
				n++
			}
		}
	}
	scale := func(ped *se.Pedal, pct int) {
		if ped == nil || pct == 100 {
			return
		}
		for i, s := range ped.Samples {
			if v := byte(math.Min(255, math.Round(float64(s)*float64(pct)/100))); v != s {
				ped.Samples[i] = v
				n++
			}
		}
	}
	scale(p.Damper, f.Damper)
	scale(p.Soft, f.Soft)
	return n
}

// Fits are the fits by collection name (library.Piece.Collection).
type Fits struct {
	On          bool           `json:"on"`
	Collections map[string]Fit `json:"collections"`
}

// For returns a collection's fit, if there is an active one.
func (fs Fits) For(collection string) (Fit, bool) {
	if !fs.On || collection == "" {
		return Fit{}, false
	}
	f, ok := fs.Collections[collection]
	if !ok || !f.Active() {
		return Fit{}, false
	}
	return f.normal(), true
}

// Active says whether any fit changes anything.
func (fs Fits) Active() bool {
	if !fs.On {
		return false
	}
	for _, f := range fs.Collections {
		if f.Active() {
			return true
		}
	}
	return false
}

// FitStore keeps the fits in a JSON file.
type FitStore struct {
	Path string
	mu   sync.Mutex
}

// Load returns the saved fits, or none (switched on, so the first fit set
// is heard).
func (s *FitStore) Load() (Fits, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fs := Fits{On: true, Collections: map[string]Fit{}}
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return fs, nil
	}
	if err != nil {
		return fs, err
	}
	if err := json.Unmarshal(b, &fs); err != nil {
		return Fits{On: true, Collections: map[string]Fit{}}, fmt.Errorf("%s: %w", s.Path, err)
	}
	if fs.Collections == nil {
		fs.Collections = map[string]Fit{}
	}
	return fs, nil
}

// Save checks and stores the fits, dropping those that change nothing.
func (s *FitStore) Save(fs Fits) (Fits, error) {
	out := Fits{On: fs.On, Collections: map[string]Fit{}}
	for name, f := range fs.Collections {
		if name == "" {
			return fs, errors.New("a fit needs a collection")
		}
		if err := f.Check(); err != nil {
			return fs, fmt.Errorf("%s: %w", name, err)
		}
		if f = f.normal(); f.Active() {
			out.Collections[name] = f
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fs, err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return fs, err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return fs, err
	}
	return out, os.Rename(tmp, s.Path)
}

// Pedal speed limits at playback (docs/LIBRARIES.md, "Pedals"). This is a
// vintage acoustic piano, not a MIDI instrument: a sudden full press or
// release is a hard knock for its pedal mechanism.
const (
	// PedalStep: no converted pedal moves more than this per sample (10 ms
	// for the damper, 20 ms for the soft pedal). It is how fast Wayne
	// Stahnke's own SE recordings move the damper (the owner, 2026-12-07:
	// the designer's speeds are the reference): 99.99% of their moves are
	// 115 or less (99.9%: 90; the Zenph files never pass 60). A few of his
	// moves are faster still, a full stroke in one sample at most; native
	// SE files are never limited (they play exactly as recorded).
	PedalStep = 115
	// OnOffPedalStep: a pedal that is only ever fully up or fully down (an
	// on/off MIDI pedal: rolls, transcriptions) carries no speed at all, so
	// it moves more gently, a full stroke over about 80 ms (damper) or
	// 160 ms (soft), about a pianist's usual pace.
	OnOffPedalStep = 32
)

// gentleReach: around a jump no foot makes (more than PedalStep in one
// sample), this many samples each side move at the gentle rate: enough for
// a full stroke at OnOffPedalStep, centred on the jump.
const gentleReach = (255/OnOffPedalStep)/2 + 2

// pedalSteps is how fast each sample of a converted pedal may move: an
// on/off pedal at the gentle rate throughout; any other at PedalStep,
// except around a jump of more than PedalStep in one sample (the owner,
// 2026-12-07: "not binary in all circumstances at all times"), which moves
// at the gentle rate like an on/off pedal's. Moves within Wayne's own
// speeds are left as recorded.
func pedalSteps(ped *se.Pedal) func(int) int {
	if ped.OnOff() {
		return func(int) int { return OnOffPedalStep }
	}
	s := ped.Samples
	var gentle []bool
	for i := 1; i < len(s); i++ {
		if d := int(s[i]) - int(s[i-1]); d > PedalStep || d < -PedalStep {
			if gentle == nil {
				gentle = make([]bool, len(s))
			}
			for k := max(0, i-gentleReach); k <= min(len(s)-1, i+gentleReach); k++ {
				gentle[k] = true
			}
		}
	}
	if gentle == nil {
		return func(int) int { return PedalStep }
	}
	return func(i int) int {
		// Past the recorded samples: the gentle ending's slow release.
		if i < len(gentle) && gentle[i] {
			return OnOffPedalStep
		}
		return PedalStep
	}
}

// SafePedals slows a converted performance's pedals to those limits, gives
// them a gentle ending (GentleEnding; it may make the piece longer) and a
// gentle start (GentleStart: from rest), and returns how many samples it
// changed. Every converted piece goes through it as it plays. Native SE
// files (Wayne's, Zenph's, recordings made here) never do: they play
// exactly as recorded (api.safePedals).
func SafePedals(p *se.Performance) int { return SafeMappedPedals(p, false, false) }

// MappedPedalStep: a pedal the pedal map redrew (MapPedals: a transcription
// drawn in steps, ATEPP's) moves at most this per sample, without the
// gentle rate at its jumps. The map's lifts (MinLiftMs, 80 ms) are made for
// it: at the gentle rate the ramps would eat them, and the dampers would
// never reach the strings. The owner heard ATEPP so mapped and approved it
// (2026-11-29: "dramatically improved").
const MappedPedalStep = 60

// SafeMappedPedals is SafePedals for a piece whose damper or soft pedal
// the pedal map redrew (those move at MappedPedalStep).
func SafeMappedPedals(p *se.Performance, damperMapped, softMapped bool) int {
	// The steps depend on the pedal as recorded (an on/off pedal, or a jump
	// no foot makes, moves more gently), so they are chosen before the
	// ending adds a slow release.
	steps := stepsOf(p, damperMapped, softMapped)
	n := GentleEnding(p)
	return n + limitWith(p, steps)
}

// LimitPedals is SafeMappedPedals without the gentle ending, which needs
// the notes: for measuring pedals as they play (sepianod pedals -mapped).
func LimitPedals(p *se.Performance, damperMapped, softMapped bool) int {
	return limitWith(p, stepsOf(p, damperMapped, softMapped))
}

func stepsOf(p *se.Performance, damperMapped, softMapped bool) map[*se.Pedal]func(int) int {
	steps := map[*se.Pedal]func(int) int{}
	for _, x := range []struct {
		ped    *se.Pedal
		mapped bool
	}{{p.Damper, damperMapped}, {p.Soft, softMapped}} {
		switch {
		case x.ped == nil:
		case x.mapped:
			steps[x.ped] = func(int) int { return MappedPedalStep }
		default:
			steps[x.ped] = pedalSteps(x.ped)
		}
	}
	return steps
}

// limitWith applies the steps, then the gentle start (after the limit,
// which keeps the first sample as it is).
func limitWith(p *se.Performance, steps map[*se.Pedal]func(int) int) int {
	n := 0
	for _, ped := range []*se.Pedal{p.Damper, p.Soft} {
		if ped != nil {
			n += ped.LimitSteps(steps[ped])
		}
	}
	return n + GentleStart(p)
}

// CheckPlayedPedal checks a converted pedal as it plays (played) against
// the pedal the speed limit was given (given): it starts from rest; it
// moves no faster than PedalStep anywhere, and no faster than
// OnOffPedalStep where the given pedal jumps more than PedalStep in one
// sample (or is on/off throughout); one the pedal map redrew (mapped) no
// faster than MappedPedalStep anywhere; with ended, it ends up. It returns
// what is wrong, or "".
func CheckPlayedPedal(given, played []byte, mapped, ended bool) string {
	if len(played) == 0 {
		return ""
	}
	if played[0] > OnOffPedalStep {
		return fmt.Sprintf("starts at %d, not from rest", played[0])
	}
	if ended && played[len(played)-1] > pedalUp {
		return "left down at the end"
	}
	onOff := (&se.Pedal{Samples: given}).OnOff()
	for i := 1; i < len(played); i++ {
		d := int(played[i]) - int(played[i-1])
		if d < 0 {
			d = -d
		}
		if d > PedalStep || mapped && d > MappedPedalStep {
			return fmt.Sprintf("moves %d in one sample at sample %d", d, i)
		}
		if i < len(given) && !mapped {
			r := int(given[i]) - int(given[i-1])
			if (onOff || r > PedalStep || r < -PedalStep) && d > OnOffPedalStep {
				return fmt.Sprintf("a jump of %d moves %d in one sample at sample %d", r, d, i)
			}
		}
	}
	return ""
}
