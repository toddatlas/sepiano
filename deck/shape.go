package deck

import (
	"context"
	"io"
)

// Shaping an album as it plays (api/shape.go, piano/shape.go). The service
// gives a job a Shaper; the deck asks it for each audible note's velocity
// as the key stream is sent, before the level and the strike limits. It is
// read at that moment, so a change reaches every note not yet sent, as the
// volume does: a few seconds, as the player reads ahead.

// Shaper changes the loudness of a performance's notes as they are sent.
type Shaper interface {
	// Velocity is what an audible note (1 to 639) at tick, in the
	// performance, plays at, before the level and the strike limits.
	Velocity(tick uint32, v uint16) uint16
	// Shaped names the album whose shaping track i (Status.TrackIndex)
	// plays with now, or "" if none.
	Shaped(track int) string
}

// Reshape tells the clients again whether what plays is shaped, after a
// shaping change. The change itself needs nothing more: it reaches the
// notes not yet sent.
func (d *Deck) Reshape(ctx context.Context) error { return d.do(ctx, command{op: "reshape"}) }

// shapedNow names the album whose shaping the track playing now has, or "".
// Run loop only.
func (d *Deck) shapedNow() string {
	s := d.sess
	if s == nil || s.kind != "play" || s.job == nil || s.job.Shape == nil {
		return ""
	}
	return s.job.Shape.Shaped(d.st.TrackIndex)
}

// shapedOpener is openPerf with a job's Shaper.
func (d *Deck) shapedOpener(sh Shaper) func(int, string) (io.ReadCloser, error) {
	return func(i int, path string) (io.ReadCloser, error) { return d.openShaped(i, path, sh) }
}

// shapeVelocity is v through sh, kept audible.
func shapeVelocity(sh Shaper, tick uint32, v uint16) uint16 {
	if sh == nil || v == 0 || v >= silentVelocity {
		return v
	}
	return min(max(sh.Velocity(tick, v), 1), silentVelocity-1)
}
