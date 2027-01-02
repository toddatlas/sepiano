// Package api is the HTTP interface of sepianod: the REST API and event
// stream described in openapi.yaml, and the web UI.
package api

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"sepiano/deck"
	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
	"sepiano/sim"
)

// OpenAPI is the API description, served at /api/v1/openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte

func init() {
	// Not in Go's built-in table, and the Pi's /etc/mime.types may lack it.
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
	mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
}

// Server serves the API and the UI.
type Server struct {
	Deck     *deck.Deck
	Lib      *library.Library
	Programs *Programs
	Sim      *sim.Instrument // set only when simulating
	UI       fs.FS
	Version  string
	Log      func(format string, args ...any)

	// PlayDir holds the joined performances of albums and play lists.
	PlayDir string
	// DataDir is the whole data folder: what a backup holds (backup.go).
	DataDir string

	// Piano keeps the backups of the piano's stored settings.
	Piano   *piano.Store
	Voicing *piano.VoicingStore
	// Corrections keeps the per-key corrections for recordings.
	Corrections *piano.CorrectionsStore
	// Fits keeps each collection's fit to this piano (fits.go).
	Fits *piano.FitStore
	// Loudness keeps each converted collection's loudness map (loudness.go).
	Loudness    *piano.LoudnessStore
	measureOnce sync.Once
	measure     *measureState // the loudness being measured (loudness.go)
	backupMu    sync.Mutex    // one settings backup (getlut) at a time
	stateMu     sync.Mutex    // backup-state.json
	libBackupMu sync.Mutex    // one library backup at a time

	// Library events, bundled during a burst (libraryChanged).
	libEvMu      sync.Mutex
	libEvLast    time.Time
	libEvTimer   *time.Timer
	libEvPending bool
	libEvID      string

	// The data folder's sizes, for the Backups card (dataSizes).
	sizeMu           sync.Mutex
	sizesAt          time.Time
	sizeAll, sizeOwn int64
	sizing           bool          // a background walk is under way
	sizeGen          uint64        // the library's generation when measured
	sizeWalk         time.Duration // how long the last walk took

	qmu   sync.Mutex
	queue queue

	// The play history (history.go).
	histOnce  sync.Once
	histStore *history

	// strike: the loudest velocity each key can strike (work.go).
	strikeMu sync.Mutex
	strike   *piano.StrikeLimits

	// rec: the details for the recording being made (recording.go).
	recMu sync.Mutex
	rec   recordingDetails

	// upNext: what plays when the current performance ends (queue.go).
	// skipMu guards skipping, a choice made with Next or Previous waiting
	// to settle (skip.go).
	skipMu   sync.Mutex
	skipping *skipState
	skipSeq  int

	unMu   sync.Mutex
	upNext []upNextItem

	// Album shaping: contrast and loudness by album (shape.go).
	shapeOnce sync.Once
	shapeSt   *shapeState

	// inside: where works a set's recording holds start in it (inside.go).
	inside insideCache

	// listen: recordings of the piano and their analysis (listen.go).
	listen listenState
}

func (s *Server) logf(format string, args ...any) {
	if s.Log != nil {
		s.Log(format, args...)
	}
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	s.Deck.OnPerformanceEnd(s.playUpNext)
	s.loadStrikeLimits()
	s.watchHistory()
	s.watchLoudness()
	s.watchListen()
	if s.DataDir != "" {
		go s.measureSizes() // the Backups card's sizes, ready before it is opened
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.Deck.Status()) })
	m.HandleFunc("GET /api/v1/events", s.events)
	m.HandleFunc("POST /api/v1/deck/play", s.play)
	m.HandleFunc("POST /api/v1/deck/next", s.skip(true))
	m.HandleFunc("POST /api/v1/deck/previous", s.skip(false))
	m.HandleFunc("POST /api/v1/deck/seek", s.seek)
	m.HandleFunc("GET /api/v1/queue", s.getUpNext)
	m.HandleFunc("POST /api/v1/queue", s.addUpNext)
	m.HandleFunc("POST /api/v1/queue/play", s.startUpNext)
	m.HandleFunc("POST /api/v1/queue/{n}/play", s.playUpNextItem)
	m.HandleFunc("DELETE /api/v1/queue", s.clearUpNext)
	m.HandleFunc("DELETE /api/v1/queue/{n}", s.removeUpNext)
	m.HandleFunc("GET /api/v1/albums", s.albums)
	m.HandleFunc("GET /api/v1/albums/{name}", s.album)
	m.HandleFunc("GET /api/v1/playlists", s.playlists)
	m.HandleFunc("POST /api/v1/playlists", s.createPlaylist)
	m.HandleFunc("GET /api/v1/playlists/{id}", s.getPlaylist)
	m.HandleFunc("PUT /api/v1/playlists/{id}", s.updatePlaylist)
	m.HandleFunc("POST /api/v1/playlists/{id}/pieces", s.addToPlaylist)
	m.HandleFunc("DELETE /api/v1/playlists/{id}", s.deletePlaylist)
	m.HandleFunc("GET /api/v1/history", s.getHistory)
	m.HandleFunc("DELETE /api/v1/history", s.clearHistory)
	m.HandleFunc("DELETE /api/v1/history/{id}", s.deleteHistoryEntry)
	m.HandleFunc("GET /api/v1/favorites", s.getFavorites)
	m.HandleFunc("POST /api/v1/favorites", s.setFavorite)
	m.HandleFunc("POST /api/v1/deck/pause", s.deckCmd(s.Deck.Pause))
	m.HandleFunc("POST /api/v1/deck/resume", s.deckCmd(s.Deck.Resume))
	m.HandleFunc("POST /api/v1/deck/stop", s.deckCmd(s.withCancelSkip(s.Deck.Stop)))
	m.HandleFunc("POST /api/v1/deck/restart", s.deckCmd(s.withCancelSkip(s.Deck.Restart)))
	m.HandleFunc("POST /api/v1/deck/level", s.level)
	m.HandleFunc("POST /api/v1/record/arm", s.arm)
	m.HandleFunc("GET /api/v1/record/details", s.getRecordingDetails)
	m.HandleFunc("PUT /api/v1/record/details", s.putRecordingDetails)
	m.HandleFunc("POST /api/v1/record/start", s.deckCmd(s.Deck.StartRecording))
	m.HandleFunc("POST /api/v1/record/stop", s.deckCmd(s.Deck.StopRecording))
	m.HandleFunc("POST /api/v1/record/discard", s.deckCmd(s.Deck.Discard))
	m.HandleFunc("GET /api/v1/pieces", s.listPieces)
	m.HandleFunc("POST /api/v1/pieces", s.upload)
	m.HandleFunc("GET /api/v1/pieces/{id}", s.getPiece)
	m.HandleFunc("PATCH /api/v1/pieces/{id}", s.patchPiece)
	m.HandleFunc("DELETE /api/v1/pieces/{id}", s.deletePiece)
	m.HandleFunc("GET /api/v1/pieces/{id}/download", s.download)
	m.HandleFunc("GET /api/v1/pieces/{id}/keys", s.pieceKeys)
	m.HandleFunc("GET /api/v1/pieces/{id}/work", s.pieceWork)
	m.HandleFunc("GET /api/v1/pieces/{id}/inside", s.listInside)
	m.HandleFunc("GET /api/v1/pieces/{id}/inside/{work}", s.getInside)
	m.HandleFunc("GET /api/v1/keycheck", s.keyCheckMany)
	m.HandleFunc("GET /api/v1/pieces/{id}/performance", s.getPerformance)
	m.HandleFunc("GET /api/v1/pieces/{id}/versions", s.getVersions)
	m.HandleFunc("POST /api/v1/pieces/{id}/use", s.useVersion)
	m.HandleFunc("POST /api/v1/pieces/{id}/edits", s.saveEdit)
	m.HandleFunc("POST /api/v1/pieces/{id}/preview", s.preview)
	m.HandleFunc("GET /api/v1/export", s.export)
	m.HandleFunc("GET /api/v1/library/values", s.libraryValues)
	m.HandleFunc("GET /api/v1/composers", s.getComposers)
	m.HandleFunc("GET /api/v1/works", s.listWorks)
	m.HandleFunc("GET /api/v1/works/{id}", s.getWork)
	m.HandleFunc("POST /api/v1/library/rescan", s.rescan)
	m.HandleFunc("GET /api/v1/instrument", s.instrument)
	m.HandleFunc("PUT /api/v1/programs/{name}", s.installProgram)
	m.HandleFunc("GET /api/v1/settings", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.Lib.Settings()) })
	m.HandleFunc("PUT /api/v1/settings", s.putSettings)
	m.HandleFunc("GET /api/v1/settings/logo", s.getLogo)
	m.HandleFunc("PUT /api/v1/settings/logo", s.putLogo)
	m.HandleFunc("DELETE /api/v1/settings/logo", s.deleteLogo)
	m.HandleFunc("POST /api/v1/sim/power", s.simPower)
	m.HandleFunc("GET /api/v1/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(OpenAPI)
	})
	s.pianoRoutes(m)
	s.voicingRoutes(m)
	m.HandleFunc("GET /api/v1/corrections", s.getCorrections)
	m.HandleFunc("PUT /api/v1/corrections", s.putCorrections)
	m.HandleFunc("POST /api/v1/corrections/apply", s.applyCorrections)
	m.HandleFunc("POST /api/v1/pieces/{id}/corrected", s.correctedCopy)
	s.toolRoutes(m)
	s.fitRoutes(m)
	s.loudnessRoutes(m)
	s.listenRoutes(m)
	s.shapeRoutes(m)
	s.backupRoutes(m)
	s.soundRoutes(m)
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "no such API endpoint") })
	m.HandleFunc("GET /apple-touch-icon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(touchIcon())
	})
	if s.UI != nil {
		files := http.FileServer(http.FS(s.UI))
		m.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				http.Error(w, "method not allowed", 405)
				return
			}
			// Always revalidate: the service worker provides offline start-up,
			// and a new deploy must show up at once.
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
		}))
	}
	return s.logged(s.versioned(compressed(m)))
}

// versioned labels every reply with the service's version
// (X-Sepiano-Version), so a page left open since before an install sees
// that it is out of date and reloads (the owner, 2026-11-29: an open page
// kept the old app after an install).
func (s *Server) versioned(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Version != "" {
			w.Header().Set("X-Sepiano-Version", s.Version)
		}
		h.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int)           { w.code = c; w.ResponseWriter.WriteHeader(c) }
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) logged(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, code: 200}
		t := time.Now()
		h.ServeHTTP(sw, r)
		if r.Method != http.MethodGet || sw.code >= 500 {
			s.logf("http: %s %s %d %v", r.Method, r.URL.Path, sw.code, time.Since(t).Round(time.Millisecond))
		}
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	body := http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(body).Decode(v); err != nil && err != io.EOF {
		return fmt.Errorf("bad request body: %v", err)
	}
	return nil
}

// deckError maps deck errors to HTTP replies.
func deckError(w http.ResponseWriter, err error) {
	code := 500
	switch {
	case errors.Is(err, deck.ErrState), errors.Is(err, deck.ErrBusy):
		code = 409
	case errors.Is(err, deck.ErrOffline), errors.Is(err, deck.ErrNoProgram):
		code = 503
	case errors.Is(err, deck.ErrNoConfirm), errors.Is(err, context.DeadlineExceeded):
		code = 504
	}
	fail(w, code, err.Error())
}

func cmdContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 15*time.Second)
}

func (s *Server) deckCmd(fn func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := cmdContext(r)
		defer cancel()
		if err := fn(ctx); err != nil {
			deckError(w, err)
			return
		}
		writeJSON(w, 200, s.Deck.Status())
	}
}

func (s *Server) level(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Delta *int `json:"delta"`
		Level *int `json:"level"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := cmdContext(r)
	defer cancel()
	var err error
	switch {
	case req.Level != nil:
		if *req.Level > 0 {
			fail(w, 400, "the level cannot be above 0 (as recorded)")
			return
		}
		err = s.Deck.SetLevel(ctx, *req.Level)
	case req.Delta != nil:
		err = s.Deck.ChangeLevel(ctx, *req.Delta)
	default:
		fail(w, 400, "give delta or level")
		return
	}
	if err != nil {
		deckError(w, err)
		return
	}
	writeJSON(w, 200, s.Deck.Status())
}

func (s *Server) arm(w http.ResponseWriter, r *http.Request) {
	// The title, and the other details for the catalogue (recording.go).
	var req recordingDetails
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.setRecDetails(req)
	ctx, cancel := cmdContext(r)
	defer cancel()
	if err := s.Deck.Arm(ctx, strings.TrimSpace(req.Title)); err != nil {
		deckError(w, err)
		return
	}
	writeJSON(w, 202, s.Deck.Status())
}

// libraryEventGap: during a burst of changes (an import adds a piece or two
// a second) the app hears of them at most this often. Each event makes
// every open app page ask again for what it shows; one per piece kept the
// Pi busy answering instead of importing (2026-11-28).
const libraryEventGap = 3 * time.Second

// libraryChanged tells the app the library changed (id: the piece, if one).
// A change on its own is told at once; a burst, once at its end, naming a
// piece only if it was one piece throughout.
func (s *Server) libraryChanged(id string) {
	s.libEvMu.Lock()
	defer s.libEvMu.Unlock()
	if s.libEvTimer == nil && time.Since(s.libEvLast) >= libraryEventGap {
		s.libEvLast = time.Now()
		s.Deck.Publish(deck.Event{Type: "library", Data: map[string]string{"id": id}})
		return
	}
	if !s.libEvPending {
		s.libEvPending, s.libEvID = true, id
	} else if s.libEvID != id {
		s.libEvID = ""
	}
	if s.libEvTimer == nil {
		s.libEvTimer = time.AfterFunc(max(libraryEventGap-time.Since(s.libEvLast), 0), func() {
			s.libEvMu.Lock()
			id := s.libEvID
			s.libEvPending, s.libEvID, s.libEvTimer, s.libEvLast = false, "", nil, time.Now()
			s.libEvMu.Unlock()
			s.Deck.Publish(deck.Event{Type: "library", Data: map[string]string{"id": id}})
		})
	}
}

func (s *Server) listPieces(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	hidden := q.Get("hidden")
	if hidden != "" && hidden != "only" && hidden != "all" {
		fail(w, 400, "hidden must be only or all")
		return
	}
	switch view := q.Get("view"); view {
	case "":
		// The whole list, as before pages (older app pages, sepianod tag).
		ps := s.Lib.List(library.Filter{Q: q.Get("q"), Composer: q.Get("composer"), Performer: q.Get("performer"), Instrument: q.Get("instrument"), Hidden: hidden})
		writeJSON(w, 200, map[string]any{"pieces": ps})
	case "rows", "ids":
		// One page of rows (docs/LIBRARY-SCALE.md), or every row's id.
		lq := library.Query{Q: q.Get("q"), Composer: q.Get("composer"), Performer: q.Get("performer"), Instrument: q.Get("instrument"),
			Origin: q.Get("origin"), Grade: q.Get("grade"), Collections: q["collection"],
			Favorite: flag(q, "favorite"), Recorded: flag(q, "recorded"), Hidden: hidden, Older: q.Get("older"), Sort: q.Get("sort"), BestFirst: flag(q, "best"),
			FavoritesFirst: flag(q, "favfirst"), Each: flag(q, "each"), Facets: flag(q, "facets"), Limit: 100,
			Work: q.Get("work"), ComposerKey: q.Get("composer_key"), NoWork: flag(q, "nowork")}
		if lq.Sort != "" && lq.Sort != "best" && lq.Sort != "az" && lq.Sort != "new" {
			fail(w, 400, "sort must be best, az or new")
			return
		}
		var err error
		if v := q.Get("limit"); v != "" {
			if lq.Limit, err = strconv.Atoi(v); err != nil || lq.Limit < 0 {
				fail(w, 400, "limit must be a whole number, 0 for all")
				return
			}
		}
		if v := q.Get("offset"); v != "" {
			if lq.Offset, err = strconv.Atoi(v); err != nil || lq.Offset < 0 {
				fail(w, 400, "offset must be a whole number")
				return
			}
		}
		if view == "ids" {
			writeJSON(w, 200, map[string]any{"ids": s.Lib.IDs(lq)})
			return
		}
		writeJSON(w, 200, s.Lib.Query(lq))
	default:
		fail(w, 400, "view must be rows or ids")
	}
}

// flag reads a yes/no query parameter: 1 or true.
func flag(q url.Values, name string) bool {
	v := q.Get(name)
	return v == "1" || strings.EqualFold(v, "true")
}

// libraryValues lists a field's distinct values, for suggestions.
func (s *Server) libraryValues(w http.ResponseWriter, r *http.Request) {
	vs, ok := s.Lib.Values(r.URL.Query().Get("field"))
	if !ok {
		fail(w, 400, "field must be composer, performer, album, instrument or collection")
		return
	}
	writeJSON(w, 200, map[string]any{"values": vs})
}

const maxUpload = 512 << 20

// maxRestore is the largest backup a restore takes.
const maxRestore = 8 << 30

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, 400, "expected multipart/form-data with file parts")
		return
	}
	var files []library.File
	var title, curve string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			fail(w, 400, "upload interrupted: "+err.Error())
			return
		}
		switch part.FormName() {
		case "file", "files", "file[]":
			b, err := io.ReadAll(part)
			if err != nil {
				fail(w, 400, "upload interrupted: "+err.Error())
				return
			}
			files = append(files, library.File{Name: part.FileName(), Data: b})
		case "title":
			b, _ := io.ReadAll(io.LimitReader(part, 1000))
			title = string(b)
		case "curve":
			b, _ := io.ReadAll(io.LimitReader(part, 100))
			curve = strings.TrimSpace(string(b))
		}
		part.Close()
	}
	if len(files) == 0 {
		fail(w, 400, "no files in the upload")
		return
	}
	if _, ok := se.Curves[curve]; curve != "" && !ok {
		fail(w, 400, "curve must be disklavier or bosendorfer")
		return
	}
	res := s.Lib.AddFilesWith(files, library.OriginUpload, title, curve)
	if res.Added == nil {
		res.Added = []library.Piece{}
	}
	if res.Duplicates == nil {
		res.Duplicates = []library.Piece{}
	}
	if res.Errors == nil {
		res.Errors = []library.ItemError{}
	}
	if len(res.Added) > 0 {
		id := ""
		if len(res.Added) == 1 {
			id = res.Added[0].ID
		}
		s.libraryChanged(id)
	}
	writeJSON(w, 200, res)
}

func (s *Server) getPiece(w http.ResponseWriter, r *http.Request) {
	p, err := s.Lib.Get(r.PathValue("id"))
	if err != nil {
		fail(w, 404, err.Error())
		return
	}
	// The work it plays, when the library knows it (library/works.go).
	work := s.Lib.WorkOf(p.ID)
	if flag(r.URL.Query(), "related") {
		// Its other renderings and versions, so the page needs no list.
		rel, err := s.Lib.Related(p.ID)
		if err != nil {
			fail(w, 404, err.Error())
			return
		}
		writeJSON(w, 200, struct {
			library.Piece
			Related library.Related `json:"related"`
			Work    *library.Work   `json:"work,omitempty"`
			Lost    []piano.KeyLoss `json:"lost_readings,omitempty"`
		}{p, rel, work, s.lostReadings(p)})
		return
	}
	writeJSON(w, 200, struct {
		library.Piece
		Work *library.Work   `json:"work,omitempty"`
		Lost []piano.KeyLoss `json:"lost_readings,omitempty"`
	}{p, work, s.lostReadings(p)})
}

func (s *Server) patchPiece(w http.ResponseWriter, r *http.Request) {
	var patch library.Patch
	if err := readJSON(r, &patch); err != nil {
		fail(w, 400, err.Error())
		return
	}
	p, err := s.Lib.Update(r.PathValue("id"), patch)
	if errors.Is(err, library.ErrNotFound) {
		fail(w, 404, err.Error())
		return
	} else if err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.libraryChanged(p.ID)
	writeJSON(w, 200, p)
}

func (s *Server) deletePiece(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if st := s.Deck.Status(); st.Piece != nil && st.Piece.ID == id {
		fail(w, 409, "this piece is playing; stop it first")
		return
	}
	if err := s.Lib.Delete(id); errors.Is(err, library.ErrNotFound) {
		fail(w, 404, err.Error())
		return
	} else if err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.libraryChanged(id)
	w.WriteHeader(204)
}

func attachment(w http.ResponseWriter, contentType, name string) {
	w.Header().Set("Content-Type", contentType)
	ascii := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": ascii})+
		"; filename*=UTF-8''"+url.PathEscape(name))
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.Lib.Get(id); err != nil {
		fail(w, 404, err.Error())
		return
	}
	name := s.Lib.DownloadName(id)
	switch f := r.URL.Query().Get("format"); f {
	case "", "se":
		attachment(w, "application/zip", name+".zip")
		if err := s.Lib.WriteSet(w, id); err != nil {
			s.logf("download %s: %v", id, err)
		}
	case "midi", "mid":
		b, err := s.Lib.MIDI(id)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		attachment(w, "audio/midi", name+".mid")
		w.Write(b)
	default:
		fail(w, 400, "format must be se or midi")
	}
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	attachment(w, "application/zip", "sepiano-library-"+time.Now().Format("2006-01-02")+".zip")
	if err := s.Lib.Export(w); err != nil {
		s.logf("export: %v", err)
	}
}

func (s *Server) rescan(w http.ResponseWriter, r *http.Request) {
	n, err := s.Lib.Rescan()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.libraryChanged("")
	writeJSON(w, 200, map[string]int{"pieces": n})
}

func (s *Server) instrument(w http.ResponseWriter, r *http.Request) {
	info := s.Deck.Info()
	type linkStats struct {
		RxBytes        int64      `json:"rx_bytes"`
		TxBytes        int64      `json:"tx_bytes"`
		Retransmits    int        `json:"retransmits"`
		Naks           int        `json:"naks"`
		ConnectedSince *time.Time `json:"connected_since"`
		LastError      string     `json:"last_error"`
	}
	console := info.Console
	if console == nil {
		console = []string{}
	}
	writeJSON(w, 200, map[string]any{
		"port":      info.Port,
		"baud":      info.Baud,
		"online":    info.Online,
		"simulated": info.Simulated,
		"link": linkStats{info.RxBytes, info.TxBytes, info.Retransmits, info.Naks,
			info.ConnectedSince, info.LastError},
		"programs": map[string]ProgramInfo{"play": s.Programs.Info("play"), "record": s.Programs.Info("record"), "getlut": s.Programs.Info("getlut")},
		"console":  console,
		"version":  s.Version,
	})
}

func (s *Server) installProgram(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := ProgramFiles[name]; !ok {
		fail(w, 404, "no such program: "+name)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	var data []byte
	var err error
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "multipart/form-data" {
		f, _, ferr := r.FormFile("file")
		if ferr != nil {
			fail(w, 400, "expected a file part")
			return
		}
		data, err = io.ReadAll(f)
		f.Close()
	} else {
		data, err = io.ReadAll(r.Body)
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	info, err := s.Programs.Install(name, data)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.logf("installed %s: %s", ProgramFiles[name], info.Banner)
	writeJSON(w, 200, info)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PreferredInstrument *string `json:"preferred_instrument"`
		Level               *int    `json:"level"`
		LevelMethod         *string `json:"level_method"`
		RecordingPerformer  *string `json:"recording_performer"`
		HeaderName          *string `json:"header_name"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	set := s.Lib.Settings()
	if req.PreferredInstrument != nil {
		set.PreferredInstrument = strings.TrimSpace(*req.PreferredInstrument)
	}
	if req.Level != nil {
		set.Level = *req.Level
	}
	if req.LevelMethod != nil {
		if m := *req.LevelMethod; m != "pi" && m != "piano" {
			fail(w, 400, "level_method must be pi or piano")
			return
		}
		set.LevelMethod = *req.LevelMethod
	}
	if req.RecordingPerformer != nil {
		set.RecordingPerformer = strings.TrimSpace(*req.RecordingPerformer)
	}
	if req.HeaderName != nil {
		n := strings.TrimSpace(*req.HeaderName)
		if len([]rune(n)) > 40 {
			fail(w, 400, "the name at the top is 40 letters at most")
			return
		}
		set.HeaderName = n
	}
	if err := s.Lib.SaveSettings(set); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if req.LevelMethod != nil {
		ctx, cancel := cmdContext(r)
		defer cancel()
		if err := s.Deck.SetLevelMethod(ctx, *req.LevelMethod == "piano"); err != nil {
			deckError(w, err)
			return
		}
	}
	if req.Level != nil {
		ctx, cancel := cmdContext(r)
		defer cancel()
		if err := s.Deck.SetLevel(ctx, *req.Level); err != nil {
			deckError(w, err)
			return
		}
	}
	writeJSON(w, 200, s.Lib.Settings())
}

func (s *Server) simPower(w http.ResponseWriter, r *http.Request) {
	if s.Sim == nil {
		fail(w, 404, "not running the simulator")
		return
	}
	var req struct {
		On *bool `json:"on"`
	}
	if err := readJSON(r, &req); err != nil || req.On == nil {
		fail(w, 400, `give {"on": true|false}`)
		return
	}
	s.Sim.SetPower(*req.On)
	writeJSON(w, 200, map[string]bool{"on": *req.On})
}

// events streams deck events as Server-Sent Events.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	rc.Flush()
	ch, unsubscribe := s.Deck.Subscribe()
	defer unsubscribe()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
		case e, ok := <-ch:
			if !ok {
				return
			}
			b, err := json.Marshal(e.Data)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, b); err != nil {
				return
			}
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}
