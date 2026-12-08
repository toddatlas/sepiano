package piano

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sepiano/se"
)

// TestSafePedalsLeaveNativeAlone: native SE files never go through
// SafePedals as they play (api.safePedals): they play exactly as recorded.
// This runs it over the owner's collection (SE_CORPUS) anyway, as real
// pedal data: the Zenph files, whose moves never pass 60 a sample and which
// never begin with a pedal down, would come through unchanged but for a
// gentle ending where one drops a pedal at the end (Oscar Peterson's "Who
// Can I Turn To"); and every file, Wayne Stahnke's included, comes out
// within the limits (CheckPlayedPedal).
func TestSafePedalsLeaveNativeAlone(t *testing.T) {
	dir := os.Getenv("SE_CORPUS")
	if dir == "" {
		t.Skip("set SE_CORPUS to the folder of .kb/.lp/.sp recordings")
	}
	files, zenph, changed, slowed := 0, 0, 0, 0
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.EqualFold(filepath.Ext(p), ".lp") || strings.Contains(p, "sepiano") {
			return nil
		}
		base := strings.TrimSuffix(p, filepath.Ext(p))
		perf, err := se.Load(base)
		if err != nil {
			return nil
		}
		files++
		raw := map[*se.Pedal][]byte{}
		for _, ped := range []*se.Pedal{perf.Damper, perf.Soft} {
			if ped != nil && len(ped.Samples) > 0 {
				raw[ped] = append([]byte(nil), ped.Samples...)
			}
		}
		// An ending the gentle ending changes (a pedal left down, or dropped
		// in one step at the end) is allowed to change.
		cp := &se.Performance{KB: perf.KB}
		if perf.Damper != nil {
			cp.Damper = &se.Pedal{Samples: append([]byte(nil), perf.Damper.Samples...)}
		}
		if perf.Soft != nil {
			cp.Soft = &se.Pedal{Samples: append([]byte(nil), perf.Soft.Samples...)}
		}
		leftDown := GentleEnding(cp) > 0
		n := SafePedals(perf)
		if n > 0 {
			slowed++
		}
		if strings.Contains(perf.KB.Text, "Zenph") {
			zenph++
			if n > 0 && !leftDown {
				changed++
				t.Logf("%s: %d samples changed", filepath.Base(base), n)
			}
		}
		for ped, r := range raw {
			if msg := pedalsAsPlayed(r, ped.Samples); msg != "" {
				t.Errorf("%s: %s", filepath.Base(base), msg)
			}
		}
		return nil
	})
	if files == 0 || zenph == 0 {
		t.Fatalf("%d recordings found, %d of them Zenph's", files, zenph)
	}
	if changed > 0 {
		t.Errorf("%d of %d Zenph recordings would not play exactly as recorded", changed, zenph)
	}
	t.Logf("%d native recordings: %d Zenph, unchanged by the limit; %d changed somewhere by it, all within the limits", files, zenph, slowed)
}

func pedalsAsPlayed(raw, got []byte) string { return CheckPlayedPedal(raw, got, false, true) }

// A binary pedal (only 0 and 255) is slowed to a ramp centred on each
// change: half-way, where the dampers meet the strings, at the moment the
// file gives, so they lift and land when they did; the ramp begins 30 ms
// before and ends 40 ms after. A jump no foot makes in a
// pedal with depth moves the same way; the rest of it stays as recorded.
func TestPedalRampsLandOnTime(t *testing.T) {
	// A note sounding past the pedal moves, so none of them is the ending.
	kb := func() *se.KB {
		return &se.KB{End: 200 * se.DamperPeriod, Events: []se.Event{{Tick: 8, Key: 60, On: true, Vel: 100}, {Tick: 190 * se.DamperPeriod, Key: 60}}}
	}
	s := make([]byte, 200)
	for i := 20; i < 40; i++ {
		s[i] = 255 // down at sample 20, up at sample 40
	}
	p := &se.Performance{KB: kb(), Damper: &se.Pedal{Samples: append([]byte(nil), s...)}}
	SafePedals(p)
	g := p.Damper.Samples
	if g[20] < 112 || g[20] > 144 || g[40] < 112 || g[40] > 144 {
		t.Errorf("at the recorded moments: %d (down), %d (up); want about 128", g[20], g[40])
	}
	// Begins 30 ms before (3 samples), full 40 ms after; the same up.
	if g[16] != 0 || g[17] == 0 || g[24] != 255 || g[36] != 255 || g[37] == 255 || g[44] != 0 {
		t.Errorf("ramps %v", g[14:46])
	}
	if msg := pedalsAsPlayed(s, g); msg != "" {
		t.Error(msg)
	}

	// A pedal with depth: a slow press to 100 (as a foot moves), then a jump
	// to 250 in one sample.
	d := make([]byte, 200)
	copy(d, []byte{0, 20, 40, 60, 80, 100, 100, 100, 100, 100, 100, 100, 250, 250, 250, 250, 250, 250, 250, 250, 250})
	q := &se.Performance{KB: kb(), Damper: &se.Pedal{Samples: append([]byte(nil), d...)}}
	SafePedals(q)
	h := q.Damper.Samples
	for i := 0; i < 6; i++ {
		if h[i] != d[i] {
			t.Errorf("the foot's own press changed at %d: %v", i, h[:8])
		}
	}
	if h[12] < 160 || h[12] > 190 {
		t.Errorf("the jump at its moment: %d, want about 175", h[12])
	}
	if msg := pedalsAsPlayed(d, h); msg != "" {
		t.Error(msg)
	}
}

// A pedal left down at the end of a piece with a jump no foot makes: the
// gentle ending makes it longer, and the steps reach past the recording.
func TestSafePedalsJumpAndEndingDown(t *testing.T) {
	d := make([]byte, 100)
	for i := 50; i < len(d); i++ {
		d[i] = 200 // a jump of 200, and left down
	}
	p := &se.Performance{KB: &se.KB{End: 100 * se.DamperPeriod, Events: []se.Event{{Tick: 8, Key: 60, On: true, Vel: 100}, {Tick: 90 * se.DamperPeriod, Key: 60}}},
		Damper: &se.Pedal{Samples: append([]byte(nil), d...)}}
	SafePedals(p)
	if len(p.Damper.Samples) <= len(d) {
		t.Fatalf("not made longer for the release: %d samples", len(p.Damper.Samples))
	}
	if msg := pedalsAsPlayed(d, p.Damper.Samples); msg != "" {
		t.Error(msg)
	}
}
