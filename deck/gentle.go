package deck

import (
	"os"
	"time"

	"sepiano/se"
)

// Gentle stops (the owner, 2026-11-29): Stop, Next, or choosing something
// else let the pedals down "abruptly with a bang". When the player quits,
// the piano lets both pedals go at once, from wherever they are; and the
// player holds 8 s of pedal samples ahead of what it plays
// (docs/SE-SERIAL-PROTOCOL.md, "A play session"), so the service cannot
// slip a slow release in front of it. Instead the deck keeps playing until
// the piece's own next lift, a moment when both pedals are up, and quits
// the player then: nothing is left to drop. Pianists lift the damper every
// second or two (the Zenph files: 29 times a minute), so a stop usually
// waits well under a second; never more than Config.GentleStop. With no
// lift that long (a pedal held through), it quits where the pedals are
// lowest in that time.

// quietPedal is the deepest a pedal can be and still count as up for a
// stop: the dampers are still on the strings, so letting go moves the
// pedal a little and drops nothing. The Zenph files rest the foot lightly
// at 16 to 95, most of that below 64; a Gershwin roll in the owner's
// collection rests at 42 for most of the piece.
const quietPedal = 64

// quietFor is how long both pedals must stay up: the quit key's way to the
// player (the link writes every few milliseconds, the player looks for keys
// as it plays) lands inside it.
const quietFor = 50 * time.Millisecond

// quietSearchFrom skips the first moment: the key needs that long to
// arrive.
const quietSearchFrom = 20 * time.Millisecond

// QuietPoint finds, in a performance's pedals, the first moment from tick
// `from` within `window` ticks when both pedals stay at quietPedal or below
// for quietFor: the tick to quit the player at. With no such moment it
// gives the tick in the window where the deeper of the two is lowest, and
// ok false. Past the end of a pedal's samples it counts as up.
func QuietPoint(damper, soft []byte, from, window int64) (at int64, ok bool) {
	at2 := func(s []byte, i int64) int {
		if i < 0 || i >= int64(len(s)) {
			return 0
		}
		return int(s[i])
	}
	depth := func(tick int64) int {
		return max(at2(damper, tick/se.DamperPeriod), at2(soft, tick/se.SoftPeriod))
	}
	step := int64(se.DamperPeriod)
	need := int64(quietFor.Seconds()*se.TicksPerSecond+float64(step)-1) / step // samples
	start := from + int64(quietSearchFrom.Seconds()*se.TicksPerSecond)
	start = (start + step - 1) / step * step
	end := from + window
	best, bestTick := 1<<30, start
	run, runStart := int64(0), int64(0)
	for t := start; t <= end; t += step {
		d := depth(t)
		if d < best {
			best, bestTick = d, t
		}
		if d <= quietPedal {
			if run == 0 {
				runStart = t
			}
			if run++; run >= need {
				return runStart, true
			}
			continue
		}
		run = 0
	}
	return bestTick, false
}

// gentlePoll is how often a gentle stop looks at the piano's clock.
const gentlePoll = 5 * time.Millisecond

// gentleStart begins a gentle stop if one is due: the player plays on to
// the piece's next quiet moment (QuietPoint), followed on the piano's own
// clock, and gentleQuit sends the quit key there. False: quit now (the
// gentle stop is off, the player is paused, or the pedals are up).
func (d *Deck) gentleStart() bool {
	s := d.sess
	if d.cfg.GentleStop <= 0 || s == nil || s.job == nil || d.st.State != Playing {
		return false
	}
	d.updatePosition()
	if !d.havePos {
		return false
	}
	if s.damper == nil && s.soft == nil {
		base := s.job.Dir + string(os.PathSeparator) + s.job.Name
		for _, f := range []struct {
			ext string
			dst *[]byte
		}{{".lp", &s.damper}, {".sp", &s.soft}} {
			if b, err := os.ReadFile(base + f.ext); err == nil {
				if p, err := se.ParsePedal(b); err == nil {
					*f.dst = p.Samples
				}
			}
		}
		if s.damper == nil {
			s.damper = []byte{} // read once
		}
	}
	window := int64(d.cfg.GentleStop.Seconds() * se.TicksPerSecond)
	at, ok := QuietPoint(s.damper, s.soft, d.pos, window)
	if !ok {
		d.logf("deck: no pedal lift in the next %v; stopping where the pedals are lowest", d.cfg.GentleStop)
	}
	if at-d.pos <= int64((quietSearchFrom+time.Millisecond).Seconds()*se.TicksPerSecond) {
		return false
	}
	d.gentleSess, d.gentleAt = s, at
	d.gentleUntil = time.Now().Add(d.cfg.GentleStop + time.Second) // should the clock stop
	d.gentleTimer = time.NewTimer(gentlePoll)
	return true
}

// gentleQuit sends the quit key once the piano's clock reaches the quiet
// moment (or the wait has gone on too long).
func (d *Deck) gentleQuit() {
	s := d.sess
	d.gentleTimer = nil
	if s == nil || s != d.gentleSess || s.aborted || !s.started {
		d.gentleSess = nil
		return
	}
	d.updatePosition()
	if d.pos < d.gentleAt && time.Now().Before(d.gentleUntil) {
		d.gentleTimer = time.NewTimer(gentlePoll)
		return
	}
	d.gentleSess = nil
	if d.pend != nil && d.pend.what == "stop" {
		d.pend.deadline = time.Now().Add(d.cfg.ConfirmTimeout)
	}
	d.st.Message = ""
	d.key([]byte{0x0D})
	d.publish()
}

// gentleC is the gentle stop's timer channel (nil, never ready, without one).
func (d *Deck) gentleC() <-chan time.Time {
	if d.gentleTimer == nil {
		return nil
	}
	return d.gentleTimer.C
}
