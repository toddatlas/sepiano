package se

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Found is a performance as a transcriber found it in audio, before any
// MIDI file (docs/AUDIO.md, "Straight to SE"): each note's times in
// seconds as found, its loudness on the transcriber's 0–127 scale with
// the fractions kept, and the stretches each pedal was down.
type Found struct {
	Notes  []FoundNote
	Damper [][2]float64 // start, end in seconds
	Soft   [][2]float64
}

// FoundNote is one note: start and end in seconds, the key (MIDI number,
// 21 to 108) and the loudness (Transkun's weighted estimate, 66.4 say).
type FoundNote struct {
	Start, End float64
	Key        byte
	Loudness   float64
}

// FromFound builds a performance straight from a transcriber's notes:
// each time rounded once to the SE clock (1.25 ms), each loudness taken
// through curve to the SE scale and rounded once, each pedal sampled as
// the SE files keep it (10 ms damper, 20 ms soft), down where it was
// found down. Nothing passes through MIDI's 128 levels or its time grid.
// A lead-in is added before the first note, as FromMIDI does.
func FromFound(f Found, curve VelocityCurve, leadIn time.Duration, text string) (*Performance, error) {
	if curve == nil {
		curve = DefaultCurve
	}
	lead := leadIn.Seconds()
	tick := func(s float64) uint32 {
		return uint32(math.Round(max(s+lead, 0) * TicksPerSecond))
	}
	notes := make([]FoundNote, 0, len(f.Notes))
	for _, n := range f.Notes {
		if n.Key == 0 || n.Key == FillerKey || n.Key > 127 || !(n.End >= n.Start) {
			continue
		}
		notes = append(notes, n)
	}
	if len(notes) == 0 {
		return nil, fmt.Errorf("se: no notes found")
	}
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].Start < notes[j].Start })
	kb := &KB{Format: 0x0F, Model: 0x11, Text: text}
	var end uint32
	last := map[byte]int{} // key -> its latest press in kb.Events
	for _, n := range notes {
		on, off := tick(n.Start), tick(n.End)
		if off <= on {
			off = on + 1 // a note is held at least one tick
		}
		vel := curve.ToSEFrom(n.Loudness)
		if i, ok := last[n.Key]; ok {
			press, release := &kb.Events[i], &kb.Events[i+1]
			if press.Tick >= on {
				// Struck twice at once: one note, the louder, held the longer.
				press.Vel = min(press.Vel, vel)
				release.Tick = max(release.Tick, off)
				end = max(end, off)
				continue
			}
			// The key's previous note must be let go before it is struck
			// again: cut it short where they overlap.
			if release.Tick > on {
				release.Tick = on
			}
		}
		last[n.Key] = len(kb.Events)
		kb.Events = append(kb.Events,
			Event{Tick: on, Key: n.Key, On: true, Vel: vel},
			Event{Tick: off, Key: n.Key})
		end = max(end, off)
	}
	// In time order; at the same tick a release before a press, so a key
	// let go and struck again at once repeats.
	sort.SliceStable(kb.Events, func(i, j int) bool {
		a, b := kb.Events[i], kb.Events[j]
		if a.Tick != b.Tick {
			return a.Tick < b.Tick
		}
		return !a.On && b.On
	})
	for _, p := range append(append([][2]float64{}, f.Damper...), f.Soft...) {
		end = max(end, tick(p[1]))
	}
	kb.End = end + TicksPerSecond/2
	sample := func(down [][2]float64, period uint32) *Pedal {
		n := int((kb.End+TicksPerSecond)/period) + 1
		s := make([]byte, n)
		for _, p := range down {
			// The nearest samples to where the pedal went down and came up.
			a := int(math.Round(float64(tick(p[0])) / float64(period)))
			b := int(math.Round(float64(tick(p[1])) / float64(period)))
			b = max(b, a+1)
			for i := max(a, 0); i < min(b, n); i++ {
				s[i] = 255
			}
		}
		return &Pedal{Samples: s}
	}
	return &Performance{KB: kb, Damper: sample(f.Damper, DamperPeriod), Soft: sample(f.Soft, SoftPeriod)}, nil
}
