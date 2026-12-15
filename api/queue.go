package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sepiano/deck"
)

// Up next: pieces, albums and play lists queued while the piano plays. When
// a performance finishes by itself, the first one starts (a few seconds, as
// the piano takes the player again). Stop, or choosing something else to
// play, leaves the queue as it is. It lives in memory: a restart of the
// service empties it.

// upNextItem is one thing queued: a piece, an album or a play list.
type upNextItem struct {
	Kind   string `json:"kind"` // piece, album or playlist
	ID     string `json:"id"`   // piece or play list id, or album name
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"` // composer · performer, or "12 tracks"
	// Start is the track an album or play list plays from (0, the first):
	// a track's own Play button queues the rest from there.
	Start int `json:"start,omitempty"`
	// FromMs and ToMs: a stretch of a piece (a work a set's recording
	// holds), as for /deck/play.
	FromMs int64 `json:"from_ms,omitempty"`
	ToMs   int64 `json:"to_ms,omitempty"`
	// PartTitle names the stretch (the app's title for it), for Now Playing.
	PartTitle string `json:"part_title,omitempty"`
}

func (it upNextItem) request() playRequest {
	switch it.Kind {
	case "album":
		return playRequest{Album: it.ID, Start: it.Start}
	case "playlist":
		return playRequest{Playlist: it.ID, Start: it.Start}
	}
	return playRequest{Piece: it.ID, FromMs: it.FromMs, ToMs: it.ToMs, Title: it.PartTitle}
}

// tracksDetail is a queued album's or play list's detail line: how many
// tracks will play, and where it starts when not at its first track
// ("From track 2, “I Got Rhythm” · 14 tracks").
func (s *Server) tracksDetail(ids []string, start int) string {
	n := tracksText(len(ids) - start)
	if start <= 0 || start >= len(ids) {
		return n
	}
	from := "From track " + strconv.Itoa(start+1)
	if p, err := s.Lib.Get(ids[start]); err == nil && p.Title != "" {
		from += ", “" + p.Title + "”"
	}
	return from + " · " + n
}

// MaxUpNext is how many things can wait in the queue.
const MaxUpNext = 200

func (s *Server) upNextList() []upNextItem {
	s.unMu.Lock()
	defer s.unMu.Unlock()
	return append([]upNextItem{}, s.upNext...)
}

// upNextChanged tells the apps (event "queue").
func (s *Server) upNextChanged() {
	s.Deck.Publish(deck.Event{Type: "queue", Data: map[string]any{"items": s.upNextList()}})
}

func (s *Server) getUpNext(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"items": s.upNextList(), "skip": s.skipView()})
}

// addUpNext queues a piece, album or play list (the body is as for
// /deck/play; an album or play list from track `start`): at the end, or
// first with ?next=1. When the piano is idle it plays at once.
func (s *Server) addUpNext(w http.ResponseWriter, r *http.Request) {
	var req playRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if len(req.Pieces) > 0 {
		fail(w, 400, "queue one piece, album or play list at a time")
		return
	}
	req.Context = nil // a queued piece plays on its own
	ids, _, err := s.resolve(req)
	if err == nil {
		err = s.checkRange(req)
	}
	if err != nil {
		playError(w, err)
		return
	}
	if req.Piece != "" {
		req.Start = 0
	}
	if req.Start < 0 || req.Start >= len(ids) {
		fail(w, 400, fmt.Sprintf("start must be between 0 and %d", len(ids)-1))
		return
	}
	it := upNextItem{}
	switch {
	case req.Piece != "":
		p, _ := s.Lib.Get(req.Piece)
		it = upNextItem{Kind: "piece", ID: p.ID, Title: p.Title, Detail: strings.Join(nonEmpty(p.Composer, p.Performer), " · ")}
		if req.FromMs > 0 || req.ToMs > 0 {
			// A stretch: what it is (the app's title), and where.
			it.FromMs, it.ToMs, it.PartTitle = req.FromMs, req.ToMs, req.Title
			if req.Title != "" {
				it.Title = req.Title
			}
			where := "From " + clock(req.FromMs)
			if req.ToMs > 0 {
				where += " to " + clock(req.ToMs)
			}
			it.Detail = strings.Join(nonEmpty(where+" of “"+p.Title+"”", p.Performer), " · ")
		}
	case req.Album != "":
		it = upNextItem{Kind: "album", ID: req.Album, Title: req.Album, Detail: s.tracksDetail(ids, req.Start), Start: req.Start}
	default:
		pl, _, _ := s.Lib.GetPlaylist(req.Playlist)
		it = upNextItem{Kind: "playlist", ID: pl.ID, Title: pl.Name, Detail: s.tracksDetail(ids, req.Start), Start: req.Start}
	}
	if st := s.Deck.Status().State; st == deck.Idle {
		// Nothing plays: play it now.
		ctx, cancel := cmdContext(r)
		defer cancel()
		ids, coll, _ := s.resolve(req)
		if err := s.startQueueRange(ctx, ids, coll, req.Start, 0, req.part()); err != nil {
			playError(w, err)
			return
		}
		writeJSON(w, 202, map[string]any{"items": s.upNextList(), "started": true})
		return
	}
	s.unMu.Lock()
	if len(s.upNext) >= MaxUpNext {
		s.unMu.Unlock()
		fail(w, 409, "up next is full")
		return
	}
	if r.URL.Query().Get("next") == "1" {
		s.upNext = append([]upNextItem{it}, s.upNext...) // play next, before the rest
	} else {
		s.upNext = append(s.upNext, it)
	}
	s.unMu.Unlock()
	s.upNextChanged()
	writeJSON(w, 200, map[string]any{"items": s.upNextList(), "started": false})
}

// removeUpNext takes one thing out of the queue, by its place (0 first).
// kind and id must match what is there, so a stale tap removes nothing else.
func (s *Server) removeUpNext(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	q := r.URL.Query()
	s.unMu.Lock()
	if err != nil || n < 0 || n >= len(s.upNext) ||
		q.Get("id") != "" && (s.upNext[n].ID != q.Get("id") || s.upNext[n].Kind != q.Get("kind")) {
		s.unMu.Unlock()
		fail(w, 404, "no such item in up next")
		return
	}
	s.upNext = append(s.upNext[:n:n], s.upNext[n+1:]...)
	s.unMu.Unlock()
	s.upNextChanged()
	writeJSON(w, 200, map[string]any{"items": s.upNextList()})
}

// startUpNext plays the first thing waiting, when the piano is idle (after
// Stop, say).
func (s *Server) startUpNext(w http.ResponseWriter, r *http.Request) {
	if s.Deck.Status().State != deck.Idle {
		fail(w, 409, "the piano is busy; up next starts when the piece playing ends")
		return
	}
	if len(s.upNextList()) == 0 {
		fail(w, 409, "nothing is waiting in up next")
		return
	}
	s.playUpNext()
	writeJSON(w, 202, s.Deck.Status())
}

// playUpNextAt takes item n out of Up next and plays it now. kind and id,
// if given, must match the item there (a stale tap plays nothing else).
func (s *Server) playUpNextAt(ctx context.Context, n int, kind, id string) error {
	s.unMu.Lock()
	if n < 0 || n >= len(s.upNext) || id != "" && (s.upNext[n].ID != id || s.upNext[n].Kind != kind) {
		s.unMu.Unlock()
		return httpError{404, "no such item in up next"}
	}
	it := s.upNext[n]
	s.upNext = append(s.upNext[:n:n], s.upNext[n+1:]...)
	s.unMu.Unlock()
	s.upNextChanged()
	ids, coll, err := s.resolve(it.request())
	if err == nil {
		err = s.startQueueRange(ctx, ids, coll, it.startIn(ids), 0, it.request().part())
	}
	return err
}

// playUpNextItem plays one item of Up next now (POST /queue/{n}/play),
// taking it out of the list; the rest stay in order.
func (s *Server) playUpNextItem(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		fail(w, 404, "no such item in up next")
		return
	}
	if s.mayStart(flag(r.URL.Query(), "interrupt"), "") != nil {
		failPlaying(w)
		return
	}
	s.cancelSkip() // something else was chosen
	ctx, cancel := cmdContext(r)
	defer cancel()
	if err := s.playUpNextAt(ctx, n, r.URL.Query().Get("kind"), r.URL.Query().Get("id")); err != nil {
		playError(w, err)
		return
	}
	writeJSON(w, 202, s.Deck.Status())
}

func (s *Server) clearUpNext(w http.ResponseWriter, r *http.Request) {
	s.unMu.Lock()
	s.upNext = nil
	s.unMu.Unlock()
	s.upNextChanged()
	writeJSON(w, 200, map[string]any{"items": []upNextItem{}})
}

// playUpNext starts the first thing queued; the deck calls it when a
// performance finishes by itself. Something gone from the library is
// skipped.
func (s *Server) playUpNext() {
	for {
		s.unMu.Lock()
		if len(s.upNext) == 0 {
			s.unMu.Unlock()
			return
		}
		it := s.upNext[0]
		s.upNext = s.upNext[1:]
		s.unMu.Unlock()
		s.upNextChanged()
		ids, coll, err := s.resolve(it.request())
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err = s.startQueueRange(ctx, ids, coll, it.startIn(ids), 0, it.request().part())
			cancel()
		}
		if err == nil {
			return
		}
		s.logf("up next: %s: %v", it.Title, err)
		s.Deck.Publish(deck.Event{Type: "notice", Data: deck.Notice{Level: "warn", Text: "Up next: could not play " + it.Title + ": " + err.Error()}})
	}
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func tracksText(n int) string {
	if n == 1 {
		return "1 track"
	}
	return strconv.Itoa(n) + " tracks"
}

// startIn is the track to start from in ids: the item's own, or the first
// if the album or play list has since become shorter.
func (it upNextItem) startIn(ids []string) int {
	if it.Start < 0 || it.Start >= len(ids) {
		return 0
	}
	return it.Start
}

// repointUpNext moves Up next's entries for a piece to the version that
// took its place (Replace in the editor, or Use this version).
func (s *Server) repointUpNext(oldID, newID string) {
	s.unMu.Lock()
	changed := false
	for i := range s.upNext {
		if s.upNext[i].Kind == "piece" && s.upNext[i].ID == oldID {
			s.upNext[i].ID = newID
			changed = true
		}
	}
	s.unMu.Unlock()
	if changed {
		s.upNextChanged()
	}
}
