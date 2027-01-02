package piano

import (
	"fmt"
	"strings"

	"sepiano/lut"
	"sepiano/se"
)

// Lost hammer readings (docs/RECORDING-EDITOR.md, "Hammer readings lost").
// The piano's hammer sensors twice stopped reading some keys altogether
// until its system was switched off and on (2026-12-23 and 2026-12-31): the
// recorder then writes velocity 0 for those keys, which the player plays as
// silent presses. About 1 press in 100 comes without a reading anyway,
// scattered over the keyboard, so a fault is told by its keys: the same key
// failing again and again.

// KeyLoss is one key's presses that came without a hammer reading.
type KeyLoss struct {
	Note    int    `json:"note"`
	Name    string `json:"name"`
	Lost    int    `json:"lost"`    // presses with velocity 0
	Presses int    `json:"presses"` // all of its presses
}

// LostReadings returns the keys whose hammer readings a recording has lost,
// low to high, or none when what is missing is only the usual scatter.
//
// It is a fault when one key has lost three readings or more, at least a
// third of its presses, or when two keys have each lost two or more, at
// least half of theirs. In the owner's 30 sound recordings (12,000 presses)
// no key comes to either; both faulty ones pass the first. Once it is a
// fault, every key that lost at least half its presses is listed too, a key
// played only once among them.
func LostReadings(p *se.Performance) []KeyLoss {
	if p == nil || p.KB == nil {
		return nil
	}
	var lost, presses [128]int
	for _, e := range p.KB.Events {
		if !e.On || e.Filler() || e.Key < 21 || e.Key > 108 {
			continue
		}
		presses[e.Key]++
		if e.Vel == 0 {
			lost[e.Key]++
		}
	}
	certain := func(k int) bool { return lost[k] >= 3 && lost[k]*3 >= presses[k] }
	half := func(k int) bool { return lost[k] > 0 && lost[k]*2 >= presses[k] }
	fault, pairs := false, 0
	for k := range lost {
		fault = fault || certain(k)
		if lost[k] >= 2 && half(k) {
			pairs++
		}
	}
	if !fault && pairs < 2 {
		return nil
	}
	var out []KeyLoss
	for k := range lost {
		if certain(k) || half(k) {
			out = append(out, KeyLoss{Note: k, Name: lut.NoteName(k), Lost: lost[k], Presses: presses[k]})
		}
	}
	return out
}

// LostReadingsText says which keys lost their readings and what to do, for
// the message as a recording is saved.
func LostReadingsText(lost []KeyLoss) string {
	if len(lost) == 0 {
		return ""
	}
	names := make([]string, len(lost))
	notes := 0
	for i, k := range lost {
		names[i] = k.Name
		notes += k.Lost
	}
	list := names[0]
	if n := len(names); n > 1 {
		list = strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return fmt.Sprintf("Hammer readings lost on %s: %d notes will not sound. Switch the piano’s system off and on, then record again.", list, notes)
}
