package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/se"
)

// queue remembers the album or play list being played, for next/previous.
type queue struct {
	ids  []string
	coll *deck.Collection // nil for a single piece
}

type playRequest struct {
	Piece    string   `json:"piece"`
	Album    string   `json:"album"`
	Playlist string   `json:"playlist"`
	Pieces   []string `json:"pieces"`
	Title    string   `json:"title"`
	Start    int      `json:"start"`
	// Interrupt stops what is playing (the person chose "Play now");
	// without it a request while the piano plays is refused (mayStart).
	Interrupt bool `json:"interrupt"`
	// Context, with Piece: where the piece was chosen from, so Next and
	// Previous move through it (playContext).
	Context *playContext `json:"context,omitempty"`
	// FromMs and ToMs, with Piece: play only that stretch of it (a work a
	// set's recording holds: GET /pieces/{id}/inside/{work}). ToMs 0 plays
	// on to its end.
	FromMs int64 `json:"from_ms,omitempty"`
	ToMs   int64 `json:"to_ms,omitempty"`
}

// part is the stretch a request plays (from_ms, to_ms, named by title), or
// nil for the whole piece.
func (req playRequest) part() *deck.Part {
	if req.Piece == "" || req.FromMs <= 0 && req.ToMs <= 0 {
		return nil
	}
	return &deck.Part{Title: req.Title, FromMs: req.FromMs, ToMs: req.ToMs}
}

// playContext is the list a piece was chosen from: the play history
// (kind "history"; the service knows it) or a list the app shows (kind
// "list": its pieces, in the order shown, and a title). The piece plays on
// its own; Next and Previous take the piece after or before it there.
type playContext struct {
	Kind   string   `json:"kind"`
	Title  string   `json:"title,omitempty"`
	Pieces []string `json:"pieces,omitempty"`
}

// MaxContext is how many pieces a list context may hold.
const MaxContext = 5000

// contextFor turns a piece's context into the pieces around it, with the
// piece among them. History runs oldest first: Previous is the piece
// played before it. Pieces no longer in the library are left out; with no
// usable context the piece plays alone.
func (s *Server) contextFor(piece string, c *playContext) ([]string, *deck.Collection) {
	var ids []string
	coll := &deck.Collection{Kind: c.Kind, Title: c.Title, OneByOne: true}
	switch c.Kind {
	case "history":
		ids = s.hist().pieces()
		coll.ID, coll.Title = "history", "Play history"
	case "list":
		ids = c.Pieces
		if len(ids) > MaxContext {
			ids = ids[:MaxContext]
		}
		coll.ID = "list"
		if coll.Title == "" {
			coll.Title = "List"
		}
	default:
		return []string{piece}, nil
	}
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		if _, err := s.Lib.Get(id); err == nil {
			out = append(out, id)
			seen[id] = true
		}
	}
	if !seen[piece] || len(out) < 2 {
		return []string{piece}, nil
	}
	return out, coll
}

type httpError struct {
	code int
	msg  string
}

func (e httpError) Error() string { return e.msg }

// resolve turns a play request into piece ids and what they belong to.
func (s *Server) resolve(req playRequest) ([]string, *deck.Collection, error) {
	given := 0
	for _, v := range []bool{req.Piece != "", req.Album != "", req.Playlist != "", len(req.Pieces) > 0} {
		if v {
			given++
		}
	}
	if given != 1 {
		return nil, nil, httpError{400, "give exactly one of piece, album, playlist or pieces"}
	}
	switch {
	case req.Piece != "":
		if _, err := s.Lib.Get(req.Piece); err != nil {
			return nil, nil, httpError{404, "no such piece"}
		}
		if req.Context != nil {
			ids, coll := s.contextFor(req.Piece, req.Context)
			return ids, coll, nil
		}
		return []string{req.Piece}, nil, nil
	case req.Album != "":
		a, err := s.Lib.Album(req.Album)
		if err != nil {
			return nil, nil, httpError{404, "no such album"}
		}
		ids := make([]string, len(a.Tracks))
		for i, t := range a.Tracks {
			ids[i] = t.Piece.ID
		}
		return ids, &deck.Collection{Kind: "album", ID: a.Name, Title: a.Name}, nil
	case req.Playlist != "":
		pl, pieces, err := s.Lib.GetPlaylist(req.Playlist)
		if err != nil {
			return nil, nil, httpError{404, "no such play list"}
		}
		if len(pieces) == 0 {
			return nil, nil, httpError{409, "this play list has no pieces in the library"}
		}
		ids := make([]string, len(pieces))
		for i, p := range pieces {
			ids[i] = p.ID
		}
		return ids, &deck.Collection{Kind: "playlist", ID: pl.ID, Title: pl.Name}, nil
	}
	for _, id := range req.Pieces {
		if _, err := s.Lib.Get(id); err != nil {
			return nil, nil, httpError{404, "no such piece: " + id}
		}
	}
	title := req.Title
	if title == "" {
		p, _ := s.Lib.Get(req.Pieces[0])
		title = p.Title
	}
	return req.Pieces, &deck.Collection{Kind: "list", Title: title}, nil
}

func ref(p library.Piece) deck.PieceRef {
	return deck.PieceRef{ID: p.ID, Title: p.Title, Composer: p.Composer, Performer: p.Performer, SourceName: p.SourceName}
}

// startQueue plays ids[start:] as one continuous performance, the first of
// them from fromMs into it (0: from the beginning).
func (s *Server) startQueue(ctx context.Context, ids []string, coll *deck.Collection, start int, fromMs int64) error {
	return s.startQueueRange(ctx, ids, coll, start, fromMs, nil)
}

// startQueueRange is startQueue, the first piece playing only part of it:
// from fromMs (within the part) to the part's end. A nil part is the whole
// piece.
func (s *Server) startQueueRange(ctx context.Context, ids []string, coll *deck.Collection, start int, fromMs int64, part *deck.Part) error {
	var toMs int64
	if part != nil {
		toMs = part.ToMs
		if fromMs <= 0 {
			fromMs = part.FromMs
		}
	}
	if start < 0 || start >= len(ids) {
		return httpError{400, fmt.Sprintf("start must be between 0 and %d", len(ids)-1)}
	}
	sel := ids[start:]
	if coll != nil && coll.OneByOne {
		sel = sel[:1] // chosen from a list: that piece alone
	}
	var job deck.Job
	var shapePieces []library.Piece // the tracks, for their albums' shaping (shape.go)
	if len(sel) == 1 && fromMs <= 0 && toMs <= 0 {
		p, err := s.Lib.Get(sel[0])
		if err != nil {
			return httpError{404, "no such piece"}
		}
		dir, base, _ := s.Lib.Files(p.ID)
		job = deck.Job{Piece: ref(p), Dir: dir, Name: base, Duration: time.Duration(p.DurationMs) * time.Millisecond}
		if err := s.correct(&job, p); err != nil {
			return fmt.Errorf("corrections: %w", err)
		}
		shapePieces = []library.Piece{p}
	} else {
		dir, err := s.playDir()
		if err != nil {
			return err
		}
		fix := s.playFix()
		var fromTrack int64 // where in its piece the first track starts
		if fromMs > 0 || toMs > 0 {
			// The first piece from a point, after a second for the pedals
			// to take their places (as the editor's "Play from cursor"), and
			// to toMs if given.
			base, first := fix, true
			fix = func(p library.Piece, perf *se.Performance) (*se.Performance, bool, error) {
				perf, changed, err := base(p, perf)
				if err != nil || !first {
					return perf, changed, err
				}
				first = false
				part, err := playRange(perf, fromMs, toMs)
				return part, true, err
			}
			fromTrack = max(0, fromMs-int64(PreviewLead)*1000/se.TicksPerSecond)
		}
		title := ""
		if coll != nil {
			title = coll.Title
		} else if part != nil && part.Title != "" {
			title = part.Title
		} else if p, err := s.Lib.Get(sel[0]); err == nil {
			title = p.Title
		}
		parts, _, err := s.Lib.Join(sel, dir, "q", title, fix)
		if err != nil {
			return err
		}
		var total int64
		var played []library.Piece
		for i, jp := range parts {
			p, _ := s.Lib.Get(jp.ID)
			played = append(played, p)
			t := deck.TrackRef{Piece: ref(p), StartMs: jp.StartMs, DurationMs: jp.DurationMs}
			if i == 0 {
				t.FromMs = fromTrack
				if part != nil {
					pt := *part
					t.Part = &pt
				}
			}
			job.Tracks = append(job.Tracks, t)
			total = jp.StartMs + jp.DurationMs
		}
		job.Piece, job.Dir, job.Name = job.Tracks[0].Piece, dir, "q"
		s.markFixes(&job, played)
		job.Duration = time.Duration(total) * time.Millisecond
		shapePieces = played
	}
	s.shapeJob(&job, shapePieces)
	if err := s.voice(&job, len(sel) > 1 || fromMs > 0 || toMs > 0 || job.Corrected || job.Fitted); err != nil {
		return fmt.Errorf("voicing: %w", err)
	}
	if coll != nil {
		c := *coll
		c.Start, c.Count = start, len(ids)
		job.Collection = &c
		if len(job.Tracks) == 0 {
			job.Tracks = []deck.TrackRef{{Piece: job.Piece, DurationMs: job.Duration.Milliseconds()}}
		}
	}
	if err := s.Deck.Play(ctx, job); err != nil {
		return err
	}
	s.qmu.Lock()
	s.queue = queue{ids: ids, coll: coll}
	s.qmu.Unlock()
	return nil
}

// playDir makes a fresh folder for a joined performance, removing all but
// the newest older one: the piano may still be reading the one being stopped.
func (s *Server) playDir() (string, error) {
	if s.PlayDir == "" {
		return "", errors.New("no folder configured for joined performances")
	}
	if err := os.MkdirAll(s.PlayDir, 0o755); err != nil {
		return "", err
	}
	entries, _ := os.ReadDir(s.PlayDir)
	var old []string
	for _, e := range entries {
		if e.IsDir() {
			old = append(old, e.Name())
		}
	}
	sort.Strings(old)
	for i := 0; i+1 < len(old); i++ {
		os.RemoveAll(filepath.Join(s.PlayDir, old[i]))
	}
	return os.MkdirTemp(s.PlayDir, strconv.FormatInt(time.Now().UnixNano(), 36)+"-")
}

func (s *Server) play(w http.ResponseWriter, r *http.Request) {
	var req playRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if s.mayStart(req.Interrupt, "") != nil {
		failPlaying(w)
		return
	}
	s.cancelSkip() // something else was chosen
	ids, coll, err := s.resolve(req)
	if err == nil {
		err = s.checkRange(req)
	}
	if err == nil {
		start := req.Start
		if coll != nil && coll.OneByOne {
			start = slices.Index(ids, req.Piece)
		}
		ctx, cancel := cmdContext(r)
		defer cancel()
		err = s.startQueueRange(ctx, ids, coll, start, 0, req.part())
	}
	if err != nil {
		playError(w, err)
		return
	}
	writeJSON(w, 202, s.Deck.Status())
}

func playError(w http.ResponseWriter, err error) {
	var he httpError
	if errors.As(err, &he) {
		fail(w, he.code, he.msg)
		return
	}
	deckError(w, err)
}

// albums lists the albums: all of them, or with q (words in the name,
// performer or composer), favorite=1, offset and limit, one page.
func (s *Server) albums(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	all := s.Lib.Albums()
	words := strings.Fields(library.Fold(q.Get("q")))
	fav := flag(q, "favorite")
	out := make([]library.AlbumSummary, 0, len(all))
	for _, a := range all {
		if fav && !a.Favorite {
			continue
		}
		if len(words) > 0 {
			text := library.Fold(a.Name + " " + a.Performer + " " + a.Composer)
			match := true
			for _, w := range words {
				if !strings.Contains(text, w) {
					match = false
					break
				}
			}
			if !match {
				continue
			}
		}
		out = append(out, a)
	}
	total, offset := len(out), 0
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			fail(w, 400, "offset must be a whole number")
			return
		}
		offset = min(n, total)
	}
	out = out[offset:]
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			fail(w, 400, "limit must be a whole number, 0 for all")
			return
		}
		if n > 0 && n < len(out) {
			out = out[:n]
		}
	}
	writeJSON(w, 200, map[string]any{"albums": out, "total": total, "offset": offset})
}

func (s *Server) album(w http.ResponseWriter, r *http.Request) {
	a, err := s.Lib.Album(r.PathValue("name"))
	if err != nil {
		fail(w, 404, "no such album")
		return
	}
	writeJSON(w, 200, a)
}

func (s *Server) playlists(w http.ResponseWriter, r *http.Request) {
	ps, err := s.Lib.Playlists()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"playlists": ps})
}

func (s *Server) playlistReply(w http.ResponseWriter, code int, id string) {
	pl, pieces, err := s.Lib.GetPlaylist(id)
	if err != nil {
		fail(w, 404, "no such play list")
		return
	}
	var total int64
	for _, p := range pieces {
		total += p.DurationMs
	}
	if pieces == nil {
		pieces = []library.Piece{}
	}
	writeJSON(w, code, map[string]any{"id": pl.ID, "name": pl.Name, "source": pl.Source, "duration_ms": total, "pieces": pieces,
		"favorite": slices.Contains(s.Lib.Favorites().Playlists, pl.ID)})
}

func (s *Server) getPlaylist(w http.ResponseWriter, r *http.Request) {
	s.playlistReply(w, 200, r.PathValue("id"))
}

func (s *Server) createPlaylist(w http.ResponseWriter, r *http.Request) {
	var req library.Playlist
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	req.ID = ""
	pl, err := s.Lib.SavePlaylist(req)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.libraryChanged("")
	s.playlistReply(w, 201, pl.ID)
}

func (s *Server) updatePlaylist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   *string  `json:"name"`
		Pieces []string `json:"pieces"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	pl, _, err := s.Lib.GetPlaylist(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "no such play list")
		return
	}
	if req.Name != nil {
		pl.Name = *req.Name
	}
	if req.Pieces != nil {
		pl.Pieces = req.Pieces
	}
	if _, err := s.Lib.SavePlaylist(pl); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.libraryChanged("")
	s.playlistReply(w, 200, pl.ID)
}

func (s *Server) deletePlaylist(w http.ResponseWriter, r *http.Request) {
	if err := s.Lib.DeletePlaylist(r.PathValue("id")); errors.Is(err, library.ErrNotFound) {
		fail(w, 404, "no such play list")
		return
	} else if err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.libraryChanged("")
	w.WriteHeader(204)
}

// addToPlaylist appends pieces to a play list, skipping those already in it.
func (s *Server) addToPlaylist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pieces []string `json:"pieces"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	pl, added, err := s.Lib.AddToPlaylist(r.PathValue("id"), req.Pieces)
	if errors.Is(err, library.ErrNotFound) {
		fail(w, 404, "no such play list")
		return
	} else if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if added > 0 {
		s.libraryChanged("")
	}
	w.Header().Set("X-Added", strconv.Itoa(added))
	s.playlistReply(w, 200, pl.ID)
}
