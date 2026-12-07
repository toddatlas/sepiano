package deck

import (
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"sepiano/se"
	"sepiano/sim"
)

// fakeShaper makes every note louder by `by` (SE velocity, smaller is
// louder), changed at any moment, as a shaping changed while a piece plays.
type fakeShaper struct{ by atomic.Int32 }

func (f *fakeShaper) Velocity(tick uint32, v uint16) uint16 { return uint16(int32(v) - f.by.Load()) }
func (f *fakeShaper) Shaped(track int) string {
	if f.by.Load() == 0 {
		return ""
	}
	return "Album"
}

// A shaping change reaches the notes not yet sent: the key stream asks the
// shaper for each note as it is read. Silent presses are never shaped, and
// what comes back is kept audible.
func TestShapeReachesNotesNotYetSent(t *testing.T) {
	f := newFixture(t, nil)
	p := sim.Phrase(30 * se.TicksPerSecond)
	p.KB.Events = append(p.KB.Events, se.Event{Tick: 20 * se.TicksPerSecond, Key: 60, On: true, Vel: 700},
		se.Event{Tick: 20*se.TicksPerSecond + 100, Key: 60})
	base := filepath.Join(f.dir, "SHAPED")
	if err := p.Save(base); err != nil {
		t.Fatal(err)
	}
	orig, err := se.Load(base)
	if err != nil {
		t.Fatal(err)
	}
	sh := &fakeShaper{}
	r, err := f.d.openShaped(0, base+".kb", sh)
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 200) // the player has read the start
	if _, err := io.ReadFull(r, head); err != nil {
		t.Fatal(err)
	}
	sh.by.Store(5) // then the shaping changes
	rest, _ := io.ReadAll(r)
	kb, err := se.ParseKB(append(head, rest...))
	if err != nil {
		t.Fatal(err)
	}
	var a, b []uint16
	for _, e := range orig.KB.Events {
		if e.On && !e.Filler() {
			a = append(a, e.Vel)
		}
	}
	for _, e := range kb.Events {
		if e.On && !e.Filler() {
			b = append(b, e.Vel)
		}
	}
	if len(a) < 10 || len(a) != len(b) {
		t.Fatalf("%d notes became %d", len(a), len(b))
	}
	if b[0] != a[0] {
		t.Errorf("the first note, already sent, changed: %d → %d", a[0], b[0])
	}
	changed, silent := 0, 0
	for i := range a {
		switch {
		case a[i] >= silentVelocity:
			silent++
			if b[i] != a[i] {
				t.Errorf("a silent press became %d", b[i])
			}
		case b[i] == a[i]-5:
			changed++
		}
	}
	if silent != 1 || changed < len(a)/2 || b[len(b)-1] != a[len(a)-1]-5 {
		t.Fatalf("%d of %d notes shaped after the change (silent presses: %d)", changed, len(a), silent)
	}

	// Kept audible whatever the shaper says.
	if v := shapeVelocity(constShaper(0), 0, 100); v != 1 {
		t.Errorf("shaped to %d, want 1", v)
	}
	if v := shapeVelocity(constShaper(900), 0, 100); v != silentVelocity-1 {
		t.Errorf("shaped to %d, want %d", v, silentVelocity-1)
	}
}

// constShaper shapes every note to one velocity.
type constShaper uint16

func (c constShaper) Velocity(uint32, uint16) uint16 { return uint16(c) }
func (c constShaper) Shaped(int) string              { return "Album" }

// The status says whether the track playing is shaped, and says it again
// when the shaping changes (Reshape).
func TestShapedStatus(t *testing.T) {
	f := newFixture(t, nil)
	j := f.piece(30)
	sh := &fakeShaper{}
	sh.by.Store(3)
	j.Shape = sh
	if err := f.d.Play(f.ctx(), j); err != nil {
		t.Fatal(err)
	}
	if st := f.wait(Playing, 5*time.Second); !st.Shaped || st.ShapedAlbum != "Album" {
		t.Fatalf("playing: shaped %v %q", st.Shaped, st.ShapedAlbum)
	}
	sh.by.Store(0)
	if err := f.d.Reshape(f.ctx()); err != nil {
		t.Fatal(err)
	}
	if st := f.d.Status(); st.Shaped || st.ShapedAlbum != "" {
		t.Fatalf("after the change: shaped %v %q", st.Shaped, st.ShapedAlbum)
	}
	f.d.Stop(f.ctx())
	if st := f.wait(Idle, 5*time.Second); st.Shaped {
		t.Fatal("still shaped after the piece")
	}
}
