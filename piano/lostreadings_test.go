package piano

import (
	"strings"
	"testing"

	"sepiano/se"
)

// keyCounts makes a recording from "lost of presses" counts by key.
func keyCounts(c map[uint8][2]int) *se.Performance {
	kb := &se.KB{}
	t := uint32(800)
	for k := uint8(21); k <= 108; k++ {
		for i := 0; i < c[k][1]; i++ {
			v := uint16(200)
			if i < c[k][0] {
				v = 0
			}
			kb.Events = append(kb.Events, se.Event{Tick: t, Key: k, On: true, Vel: v}, se.Event{Tick: t + 80, Key: k})
			t += 100
		}
	}
	kb.End = t
	return &se.Performance{KB: kb}
}

// The counts are the owner's recordings' (lost of presses, by key): the two
// with the fault, and the sound ones that come nearest to it.
func TestLostReadings(t *testing.T) {
	for _, c := range []struct {
		name string
		keys map[uint8][2]int
		want string
	}{
		{"2026-12-31, the fault", map[uint8][2]int{74: {5, 5}, 76: {2, 2}, 86: {1, 1}, 72: {0, 6}, 73: {0, 1}, 60: {0, 20}}, "D5 E5 D6"},
		{"2026-12-23, the fault", map[uint8][2]int{82: {31, 31}, 80: {27, 54}, 85: {10, 17}, 90: {7, 13}, 81: {5, 14}, 83: {0, 20}, 60: {1, 40}}, "G#5 A5 A#5 C#6 F#6"},
		{"two keys, a short take", map[uint8][2]int{74: {2, 3}, 76: {2, 2}, 60: {0, 9}}, "D5 E5"},
		{"2026-11-29, E2 twice", map[uint8][2]int{40: {2, 3}, 45: {1, 21}, 56: {1, 14}, 59: {1, 69}, 64: {1, 63}}, ""},
		{"2026-12-06, scattered", map[uint8][2]int{40: {1, 9}, 41: {1, 1}, 48: {1, 1}, 64: {2, 157}, 71: {2, 390}, 75: {1, 3}, 76: {3, 135}}, ""},
		{"2026-12-24, three of one key", map[uint8][2]int{48: {1, 5}, 63: {3, 37}, 82: {1, 1}}, ""},
		{"nothing lost", map[uint8][2]int{60: {0, 10}}, ""},
		{"no notes", nil, ""},
	} {
		p := keyCounts(c.keys)
		var names []string
		for _, k := range LostReadings(p) {
			names = append(names, k.Name)
			if got := c.keys[uint8(k.Note)]; got != [2]int{k.Lost, k.Presses} {
				t.Errorf("%s: %s counted %d of %d, want %v", c.name, k.Name, k.Lost, k.Presses, got)
			}
		}
		if got := strings.Join(names, " "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		if got := len(CheckKeys(p).Lost); got != len(names) {
			t.Errorf("%s: the Key check lists %d keys, want %d", c.name, got, len(names))
		}
	}
	if LostReadings(nil) != nil || LostReadingsText(nil) != "" {
		t.Error("nothing to check, yet something said")
	}
	// A recording with every reading lost has no velocities at all.
	if got := CheckKeys(keyCounts(map[uint8][2]int{74: {5, 5}})).Lost; len(got) != 1 {
		t.Errorf("every reading lost: %v", got)
	}
	got := LostReadingsText([]KeyLoss{{74, "D5", 5, 5}, {76, "E5", 2, 2}, {86, "D6", 1, 1}})
	if !strings.HasPrefix(got, "Hammer readings lost on D5, E5 and D6: 8 notes will not sound.") {
		t.Errorf("text: %s", got)
	}
}
