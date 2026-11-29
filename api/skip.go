package api

import (
	"context"
	"net/http"
	"time"

	"sepiano/deck"
)

// Skipping (the owner, 2026-11-29): Next and Previous no longer give the
// piano each track as they are pressed. Each press moves a choice along the
// album or play list (and on into Up next), shown at once; the piano plays
// on until the presses stop for SkipSettle, and only then stops (gently,
// deck/gentle.go) and takes the chosen track. Skipping three tracks is one
// load, not three, and the buttons never wait.

// SkipSettle is how long after the last Next or Previous the chosen track
// is given to the piano.
var SkipSettle = 1500 * time.Millisecond

// skipState is a choice made with Next or Previous, waiting to settle.
type skipState struct {
	seq    int
	upNext bool             // an item of Up next (index into it), not a track
	index  int              // the track (0-based, in ids) or the Up next item
	ids    []string         // the album or play list
	coll   *deck.Collection // nil when not in one
	kind   string           // the Up next item: its kind and id, checked again when it settles
	id     string
	title  string
	at     time.Time // when it settles
	timer  *time.Timer
}

// skipView is a waiting choice, for the apps (event "skip", GET /queue).
type skipView struct {
	Track      int    `json:"track"`   // 1-based in the album or play list; 0 for Up next
	Of         int    `json:"of"`      // tracks in it
	UpNext     int    `json:"up_next"` // 1-based in Up next; 0 for a track
	Title      string `json:"title"`
	StartsInMs int64  `json:"starts_in_ms"`
}

func (k *skipState) view() *skipView {
	if k == nil {
		return nil
	}
	v := &skipView{Title: k.title, StartsInMs: max(0, time.Until(k.at).Milliseconds())}
	if k.upNext {
		v.UpNext = k.index + 1
	} else {
		v.Track, v.Of = k.index+1, len(k.ids)
	}
	return v
}

func (s *Server) skipView() *skipView {
	s.skipMu.Lock()
	defer s.skipMu.Unlock()
	return s.skipping.view()
}

func (s *Server) publishSkip(v *skipView) {
	s.Deck.Publish(deck.Event{Type: "skip", Data: map[string]any{"skip": v}})
}

// cancelSkip drops a waiting choice: something else was asked for (Stop,
// another piece, a seek).
func (s *Server) cancelSkip() {
	s.skipMu.Lock()
	k := s.skipping
	s.skipping = nil
	s.skipMu.Unlock()
	if k != nil {
		k.timer.Stop()
		s.publishSkip(nil)
	}
}

// skip answers Next (next) and Previous: it moves the choice and (re)starts
// the wait.
func (s *Server) skip(next bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st := s.Deck.Status()
		s.qmu.Lock()
		q := s.queue
		s.qmu.Unlock()
		up := s.upNextList()

		s.skipMu.Lock()
		k := s.skipping
		var cur skipState // where the choice moves from
		inColl := st.Collection != nil && q.coll != nil && q.coll.Kind == st.Collection.Kind && q.coll.ID == st.Collection.ID &&
			len(st.Tracks) > 0
		switch {
		case k != nil:
			cur = *k
		case inColl:
			cur = skipState{index: st.Collection.Start + st.TrackIndex, ids: q.ids, coll: q.coll}
		case busy(st.State) && (next && len(up) > 0):
			cur = skipState{index: -1, ids: nil} // a single piece: Next goes to Up next
		default:
			s.skipMu.Unlock()
			fail(w, 409, "not playing an album or play list, and nothing is up next")
			return
		}
		nk := cur
		nk.timer = nil
		switch {
		case next && cur.upNext:
			if cur.index+1 >= len(up) {
				s.skipMu.Unlock()
				fail(w, 409, "nothing further in up next")
				return
			}
			nk.index = cur.index + 1
		case next && cur.index+1 < len(cur.ids):
			nk.index = cur.index + 1
		case next && len(up) > 0:
			nk.upNext, nk.index = true, 0
		case next:
			s.skipMu.Unlock()
			fail(w, 409, "this is the last track")
			return
		case cur.upNext && cur.index > 0:
			nk.index = cur.index - 1
		case cur.upNext:
			// Back from Up next to what is playing: nothing to wait for.
			s.skipMu.Unlock()
			s.cancelSkip()
			writeJSON(w, 200, map[string]any{"skip": nil})
			return
		case k == nil && inColl && st.PositionMs-st.Tracks[st.TrackIndex].StartMs >= 5000:
			// Well into a track: back to its start.
		case cur.index > 0:
			nk.index = cur.index - 1
		}
		if nk.upNext {
			it := up[nk.index]
			nk.kind, nk.id, nk.title = it.Kind, it.ID, it.Title
		} else if p, err := s.Lib.Get(nk.ids[nk.index]); err == nil {
			nk.title = p.Title
		}
		if k != nil {
			k.timer.Stop()
		}
		s.skipSeq++
		nk.seq = s.skipSeq
		nk.at = time.Now().Add(SkipSettle)
		seq := nk.seq
		nk.timer = time.AfterFunc(SkipSettle, func() { s.settleSkip(seq) })
		s.skipping = &nk
		v := nk.view()
		s.skipMu.Unlock()
		s.publishSkip(v)
		writeJSON(w, 202, map[string]any{"skip": v})
	}
}

// settleSkip gives the piano the chosen track once the presses have
// stopped.
func (s *Server) settleSkip(seq int) {
	s.skipMu.Lock()
	k := s.skipping
	if k == nil || k.seq != seq {
		s.skipMu.Unlock()
		return
	}
	s.skipping = nil
	s.skipMu.Unlock()
	s.publishSkip(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var err error
	if k.upNext {
		// The items skipped over leave Up next with the one chosen.
		s.unMu.Lock()
		n := -1
		for i, it := range s.upNext {
			if it.Kind == k.kind && it.ID == k.id {
				n = i
				break
			}
		}
		if n > 0 {
			s.upNext = s.upNext[n:]
		}
		s.unMu.Unlock()
		if n < 0 {
			s.logf("skip: %s is no longer up next", k.title)
			return
		}
		err = s.playUpNextAt(ctx, 0, k.kind, k.id)
	} else {
		err = s.startQueue(ctx, k.ids, k.coll, k.index, 0)
	}
	if err != nil {
		s.logf("skip to %s: %v", k.title, err)
		s.Deck.Publish(deck.Event{Type: "notice", Data: deck.Notice{Level: "warn", Text: "Could not play " + k.title + ": " + err.Error()}})
	}
}

// withCancelSkip drops a waiting choice before a deck command (Stop,
// Restart).
func (s *Server) withCancelSkip(fn func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		s.cancelSkip()
		return fn(ctx)
	}
}
