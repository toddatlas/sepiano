// Package library stores the piano's performances.
//
// Files are the source of truth. Each piece is a set of files in one folder,
// named by an 8-character id (the longest name the Z80 programs accept, should
// one ask for it):
//
//	<id>.kb  <id>.lp  <id>.sp   the performance, byte for byte as uploaded
//	<id>.json                   metadata (written last)
//	<id>.mid                    the original MIDI file, for converted pieces
//
// The index is kept in memory and rebuilt from the folder at start, so there
// is no database to corrupt. Every write goes to a temporary file that is
// synced and renamed into place, because the Pi's power may be cut at any
// moment.
package library

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"sepiano/se"
)

// Origins of a piece.
const (
	OriginImport   = "import"
	OriginUpload   = "upload"
	OriginMIDI     = "midi"
	OriginRecorded = "recorded"
	OriginEdited   = "edited" // a copy changed in the editor
)

// DefaultInstrument is the rendering this piano is.
const DefaultInstrument = "Steinway_SED133291"

// ErrNotFound means no piece has that id.
var ErrNotFound = errors.New("no such piece")

// Piece is one performance in the library.
type Piece struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Composer      string    `json:"composer"`
	Performer     string    `json:"performer"`
	RecordedOn    string    `json:"recorded_on"`
	Instrument    string    `json:"instrument"`
	PerfKey       string    `json:"perf_key"`
	DurationMs    int64     `json:"duration_ms"`
	Notes         string    `json:"notes"`
	Origin        string    `json:"origin"`
	SourceName    string    `json:"source_name"`
	HeaderText    string    `json:"header_text"`
	KBSHA256      string    `json:"kb_sha256"`
	HasMIDISource bool      `json:"has_midi_source"`
	AddedAt       time.Time `json:"added_at"`
	Album         string    `json:"album"`
	Track         int       `json:"track"`

	// FromRecording marks an edited copy of a recording made on this
	// piano: like the recording, it holds what the sensors measured.
	FromRecording bool `json:"from_recording,omitempty"`
	// Corrected says the per-key recording corrections are already in the
	// performance, so they are not applied again when it plays.
	Corrected bool `json:"corrected,omitempty"`
	// EditedFrom is the piece an edited or corrected copy was made from.
	EditedFrom string `json:"edited_from,omitempty"`
	// Versions (versions.go; the owner, 2026-12-15): VersionOf is the
	// original a saved version belongs to, and Version its number (the
	// original is 1). ReplacedBy is the version that took this piece's
	// place in its album, its play lists and its star ("Replace"); a
	// replaced piece stays, out of the lists, under its Versions.
	VersionOf  string `json:"version_of,omitempty"`
	Version    int    `json:"version,omitempty"`
	ReplacedBy string `json:"replaced_by,omitempty"`
	// AsDrawn: a version saved in the editor plays exactly as drawn. The
	// editor opened its piece as the piano plays it (a transcription's
	// corrections, a collection's loudness and pedal maps and fit already in
	// the notes), so playback adds none of them again. Edited copies saved
	// before versions do not have it, and play as they always did.
	AsDrawn bool `json:"as_drawn,omitempty"`
	// Hidden keeps the piece out of the library's list and search. Its
	// files stay; it can be shown again at any time.
	Hidden bool `json:"hidden,omitempty"`
	// Favorite is the owner's star: favorites are listed first and have a
	// section of their own. Zenph's Steinway renderings start starred.
	Favorite bool `json:"favorite,omitempty"`
	// Keywords are more words search finds the piece by, beyond its details
	// ("holiday", "Christmas": the owner, 2026-12-07, in place of stars that
	// mean nothing out of season). Shown on its page as "Also found by".
	Keywords []string `json:"keywords,omitempty"`
	// Award is a prize the performance won, e.g. "1st prize, Piano-e-Competition
	// 2008 (shared)". Set by an importer; shown beside the piece.
	Award string `json:"award,omitempty"`
	// Score is the source's own grading of the data, 0 to 1 (PianoCoRe's
	// probability that a transcription is of high quality), where there is
	// one: "Best first" puts better-graded transcriptions first (query.go).
	Score float64 `json:"score,omitempty"`
	// UpdatedAt is when the performance itself last changed (an edited copy
	// saved over); zero if never since it was added.
	UpdatedAt time.Time `json:"updated_at,omitzero"`
	// Grade says where the performance data comes from (grade.go):
	// GradeNative, GradePerformance, GradeSequenced, or one an importer
	// sets (GradeSEMIDI, GradeRoll, GradeTranscribed); GradeWhy, in words.
	Grade    string `json:"grade,omitempty"`
	GradeWhy string `json:"grade_why,omitempty"`

	// Where the piece comes from, for sorting and filtering, set when it is
	// imported (docs/LIBRARIES.md): the collection ("MAESTRO v3", "Vienna
	// 4x22" …), the instrument that captured the playing ("Yamaha
	// Disklavier", "Bösendorfer SE290" …), its licence, and for a converted
	// MIDI file the velocity curve used ("disklavier", "bosendorfer"; se.Curves).
	Collection string `json:"collection,omitempty"`
	CapturedOn string `json:"captured_on,omitempty"`
	Licence    string `json:"licence,omitempty"`
	Curve      string `json:"curve,omitempty"`

	// Locked lists the fields set by hand or from a catalog (by Update);
	// re-deriving metadata from the files never changes them.
	Locked []string `json:"locked,omitempty"`
	// MetaVersion is the metadata parser that described the piece; older
	// pieces are described again when the library opens.
	MetaVersion int `json:"meta_version"`

	// keys are worked out once from the fields above, for searching and
	// sorting (query.go); never saved.
	keys *pieceKeys
}

// metaVersion is the current parser: 2 reads the .kb header text, the newer
// Zenph names and full performer names; 3 to 6 spell out known titles; 7 adds
// albums and tracks implied by names (the Goldberg Variations, "NN-" prefixes). 8
// titles converted MIDI files from their names, not "Converted from …". 9
// stars Zenph's Steinway renderings once (zenphSteinway); 10 again, now
// counting SE files added by upload (sepianod import), as the owner's were.
const metaVersion = 10

// favoritesSince is the metaVersion that first starred the Steinway
// renderings: pieces described before it are starred once when the library
// opens; the owner's own stars are never changed after that.
const favoritesSince = 10

func (p *Piece) locked(field string) bool {
	for _, f := range p.Locked {
		if f == field {
			return true
		}
	}
	return false
}

// describe re-derives the metadata of p from its files' names and header,
// leaving locked fields alone. It reports whether anything changed.
func (p *Piece) describe() bool {
	m := Describe(p.SourceName, p.HeaderText)
	if p.Origin == OriginEdited {
		// Its own row in the library, not another rendering of the original.
		m.PerfKey = "edited|" + p.ID
	}
	changed := p.MetaVersion != metaVersion
	for _, f := range []struct {
		name string
		dst  *string
		src  string
	}{
		{"title", &p.Title, m.Title}, {"composer", &p.Composer, m.Composer},
		{"performer", &p.Performer, m.Performer}, {"recorded_on", &p.RecordedOn, m.RecordedOn},
		{"instrument", &p.Instrument, m.Instrument}, {"perf_key", &p.PerfKey, m.PerfKey},
		{"notes", &p.Notes, m.Notes},
	} {
		if !p.locked(f.name) && *f.dst != f.src && (f.src != "" || f.name != "title") {
			*f.dst, changed = f.src, true
		}
	}
	// Album and track only when the name implies them; catalogs set the rest.
	if m.Album != "" && p.Album != m.Album && !p.locked("album") {
		p.Album, changed = m.Album, true
	}
	if m.Track != 0 && p.Track != m.Track && !p.locked("track") {
		p.Track, changed = m.Track, true
	}
	if p.Title == "" {
		p.Title = p.ID
	}
	p.MetaVersion = metaVersion
	return changed
}

// Patch changes metadata; nil fields are left alone. Every field it sets is
// locked against automatic re-description.
type Patch struct {
	Title      *string `json:"title"`
	Composer   *string `json:"composer"`
	Performer  *string `json:"performer"`
	RecordedOn *string `json:"recorded_on"`
	Instrument *string `json:"instrument"`
	Notes      *string `json:"notes"`
	Album      *string `json:"album"`
	Track      *int    `json:"track"`
	// PerfKey says which performance the piece is: pieces that share it are
	// renderings of one performance, one row in the lists. Set by an importer
	// whose file names cannot tell performances apart (CD tracks named
	// "02 - Track 2" on two different CDs, 2026-11-30).
	PerfKey *string `json:"perf_key"`
	// Hidden hides the piece from the library's list and search, or shows
	// it again.
	Hidden *bool `json:"hidden"`
	// Favorite stars or un-stars the piece.
	Favorite *bool `json:"favorite"`
	// Keywords replaces the piece's keywords (see Piece); [] clears them.
	Keywords *[]string `json:"keywords"`
	Award    *string   `json:"award"`
	// Score, 0 to 1 (see Piece).
	Score *float64 `json:"score"`
	// Provenance (see Piece), set by an importer. Grade overrides the grade
	// found from the data, when the source is known (GradeSEMIDI).
	Collection *string `json:"collection"`
	CapturedOn *string `json:"captured_on"`
	Licence    *string `json:"licence"`
	Grade      *string `json:"grade"`
	GradeWhy   *string `json:"grade_why"`
}

// Settings are the service's preferences.
type Settings struct {
	PreferredInstrument string `json:"preferred_instrument"`
	Level               int    `json:"level"`
	// LevelMethod: "piano" uses the player's own level command; anything
	// else (the default, "pi") has the Pi soften the notes it sends.
	LevelMethod string `json:"level_method,omitempty"`
	// RecordingPerformer is the pianist a recording made here gets when none
	// is given (the owner, usually).
	RecordingPerformer string `json:"recording_performer,omitempty"`
	// HeaderName is the name at the top of the app ("Piano" when empty);
	// HeaderLogo says an image was uploaded to show there instead (kept in
	// the data folder as header-logo, never in the code: a maker's logo is
	// the owner's to put on their own piano's app).
	HeaderName string `json:"header_name,omitempty"`
	HeaderLogo bool   `json:"header_logo,omitempty"`
}

// Filter selects pieces. Empty fields match everything.
type Filter struct {
	Q, Composer, Performer, Instrument string
	// Hidden: "" leaves hidden pieces out, "only" lists only them, "all"
	// lists both.
	Hidden string
}

// Library is the store. It is safe for concurrent use.
type Library struct {
	dir      string // the pieces
	settings string // settings file

	mu     sync.RWMutex
	pieces map[string]*Piece
	bySHA  map[string]string
	set    Settings

	plMu  sync.Mutex // play lists file
	favMu sync.Mutex // favorites file

	// Log, if set, reports problems that have no caller to return them to
	// (writing the index in the background).
	Log func(format string, args ...any)

	// The index (index.go). idxMu is taken after mu, never before it.
	idxMu     sync.Mutex
	gen       uint64 // changes so far (caches compare it)
	idxOnDisk bool   // the index file is there and up to date
	idxKeep   bool   // write a new index after changes (KeepIndex)
	idxTimer  *time.Timer
	idxSaves  int        // index writes tried (tests)
	saveMu    sync.Mutex // one index write at a time
	rescans   int        // Rescans running: no index is written meanwhile

	cache queryCache // recent list queries (query.go)
	lists listCache  // the library numbered for lists (query.go)
	albMu sync.Mutex
	alb   *albumIdx // every album, until the library changes (collections.go)
}

// Open opens (creating if needed) a library under dataDir: pieces go in
// dataDir/library, settings in dataDir/settings.json.
func Open(dataDir string) (*Library, error) {
	l := &Library{dir: filepath.Join(dataDir, "library"), settings: filepath.Join(dataDir, "settings.json")}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return nil, err
	}
	l.set = Settings{PreferredInstrument: DefaultInstrument}
	if b, err := os.ReadFile(l.settings); err == nil {
		if err := json.Unmarshal(b, &l.set); err != nil {
			return nil, fmt.Errorf("%s: %w", l.settings, err)
		}
	}
	if !l.loadIndex() {
		if _, err := l.Rescan(); err != nil {
			return nil, err
		}
	}
	if _, err := l.fillOldCopies(); err != nil {
		return nil, err
	}
	return l, nil
}

// Dir is the folder holding the pieces' files.
func (l *Library) Dir() string { return l.dir }

// Rescan rebuilds the index from the folder. Performance files without
// metadata (copied in by hand, or left by a power cut before the metadata was
// written) get metadata derived from their contents.
func (l *Library) Rescan() (int, error) {
	// No index while the folder is read: a power cut part way then means
	// reading the folder again at the next start.
	l.idxMu.Lock()
	l.rescans++
	l.idxMu.Unlock()
	defer func() {
		l.idxMu.Lock()
		l.rescans--
		l.idxMu.Unlock()
		l.unindex() // and a new index soon
	}()
	if err := l.unindex(); err != nil {
		return 0, err
	}
	pieces := map[string]*Piece{}
	bySHA := map[string]string{}
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	for _, e := range entries {
		have[e.Name()] = true
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		id, ext := strings.TrimSuffix(name, filepath.Ext(name)), strings.ToLower(filepath.Ext(name))
		switch {
		case ext == ".json":
			if !have[id+".kb"] {
				continue // metadata left over from a delete cut short
			}
			b, err := os.ReadFile(filepath.Join(l.dir, name))
			if err != nil {
				return 0, err
			}
			var p Piece
			if err := json.Unmarshal(b, &p); err != nil || p.ID != id {
				p = Piece{} // damaged: rebuilt below
				if built, err := l.describe(id, id, OriginImport); err == nil {
					p = *built
					l.writeMeta(&p)
				} else {
					continue
				}
			}
			pieces[id] = &p
		case ext == ".kb" && !have[id+".json"]:
			if !have[id+".lp"] || !have[id+".sp"] {
				continue
			}
			source := id
			if !isID(id) { // copied in under its own name: give it an id
				nid := newID(func(s string) bool { return pieces[s] != nil || have[s+".kb"] })
				for _, x := range []string{".kb", ".lp", ".sp", ".mid"} {
					if have[id+x] {
						if err := os.Rename(filepath.Join(l.dir, id+x), filepath.Join(l.dir, nid+x)); err != nil {
							return 0, err
						}
					}
				}
				have[nid+".kb"] = true
				id = nid
			}
			p, err := l.describe(id, source, OriginImport)
			if err != nil {
				continue
			}
			if err := l.writeMeta(p); err != nil {
				return 0, err
			}
			pieces[id] = p
		}
	}
	// Describe again the pieces an older parser described, then share the
	// full performer names around.
	dirty := map[*Piece]bool{}
	for _, p := range pieces {
		if p.MetaVersion < favoritesSince && !p.Favorite && zenphSteinway(p) {
			p.Favorite, dirty[p] = true, true
		}
		if p.MetaVersion < metaVersion && p.describe() {
			dirty[p] = true
		}
	}
	for _, p := range fullNames(pieces) {
		dirty[p] = true
	}
	// Grade the pieces from before grades (once; it is kept in the .json).
	for _, p := range l.gradeAll(pieces) {
		dirty[p] = true
	}
	for p := range dirty {
		if err := l.writeMeta(p); err != nil {
			return 0, err
		}
	}
	all := make([]*Piece, 0, len(pieces))
	for id, p := range pieces {
		bySHA[p.KBSHA256] = id
		all = append(all, p)
	}
	preparePieces(all)
	l.mu.Lock()
	l.pieces, l.bySHA = pieces, bySHA
	l.mu.Unlock()
	return len(pieces), nil
}

// describe builds metadata for the files dir/id.* named after sourceName.
func (l *Library) describe(id, sourceName, origin string) (*Piece, error) {
	kb, err := os.ReadFile(filepath.Join(l.dir, id+".kb"))
	if err != nil {
		return nil, err
	}
	k, err := se.ParseKB(kb)
	if err != nil {
		return nil, err
	}
	p := newPiece(id, sourceName, origin, kb, k)
	if fi, err := os.Stat(filepath.Join(l.dir, id+".kb")); err == nil {
		p.AddedAt = fi.ModTime()
	}
	_, err = os.Stat(filepath.Join(l.dir, id+".mid"))
	p.HasMIDISource = err == nil
	return p, nil
}

func newPiece(id, sourceName, origin string, kb []byte, k *se.KB) *Piece {
	sum := sha256.Sum256(kb)
	p := &Piece{
		ID: id, DurationMs: se.TickDuration(k.End).Milliseconds(), Origin: origin,
		SourceName: sourceName, HeaderText: strings.TrimSpace(k.Text),
		KBSHA256: hex.EncodeToString(sum[:]), AddedAt: time.Now().UTC().Truncate(time.Second),
	}
	p.describe()
	p.Favorite = zenphSteinway(p)
	return p
}

// fullNames learns full performer names from the pieces whose headers spell
// them out ("Earl Wild, pianist") and gives them to pieces that only have
// the surname, as the Zenph names do. Ambiguous surnames are left alone. It
// returns the pieces it changed.
func fullNames(pieces map[string]*Piece) []*Piece {
	full := map[string]string{}
	for _, p := range pieces {
		f := strings.Fields(p.Performer)
		if len(f) < 2 || strings.ContainsAny(p.Performer, "&,") || strings.Contains(p.Performer, " and ") {
			continue
		}
		last := f[len(f)-1]
		if prev, ok := full[last]; ok && prev != p.Performer {
			full[last] = "" // two people share the surname
			continue
		}
		full[last] = p.Performer
	}
	var changed []*Piece
	for _, p := range pieces {
		if f := full[p.Performer]; f != "" && !p.locked("performer") {
			p.Performer = f
			changed = append(changed, p)
		}
	}
	return changed
}

// writeMeta saves a piece's details. Every change to a piece passes here
// (with l.mu held for writing, or from Rescan) before the piece in the index
// is replaced: the index on disk goes first (unindex), and p's search keys
// are brought up to date.
func (l *Library) writeMeta(p *Piece) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := l.unindex(); err != nil {
		return err
	}
	p.prepare()
	return writeAtomic(filepath.Join(l.dir, p.ID+".json"), append(b, '\n'))
}

// WriteAtomic is writeAtomic, for the service's other files.
func WriteAtomic(path string, data []byte) error { return writeAtomic(path, data) }

// writeAtomic replaces path with data so that a power cut leaves either the
// old file or the new one.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if d, err := os.Open(dir); err == nil { // make the rename itself durable
		d.Sync()
		d.Close()
	}
	return nil
}

const idAlphabet = "abcdefghijkmnpqrstuvwxyz23456789" // no l, o, 0, 1

func isID(s string) bool {
	if len(s) != 8 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune(idAlphabet, c) {
			return false
		}
	}
	return true
}

func newID(taken func(string) bool) string {
	const alphabet = idAlphabet
	for {
		b := make([]byte, 8)
		rand.Read(b)
		for i := range b {
			b[i] = alphabet[int(b[i])%len(alphabet)]
		}
		if id := string(b); !taken(id) {
			return id
		}
	}
}

// List returns the pieces matching f, sorted by composer, title and instrument.
func (l *Library) List(f Filter) []Piece {
	words := strings.Fields(fold(f.Q))
	l.mu.RLock()
	out := make([]Piece, 0, len(l.pieces))
	for _, p := range l.pieces {
		if f.Hidden == "" && p.Hidden || f.Hidden == "only" && !p.Hidden {
			continue
		}
		if f.Composer != "" && !strings.EqualFold(p.Composer, f.Composer) ||
			f.Performer != "" && !strings.EqualFold(p.Performer, f.Performer) ||
			f.Instrument != "" && !strings.EqualFold(p.Instrument, f.Instrument) {
			continue
		}
		text := p.k().text
		match := true
		for _, w := range words {
			if !strings.Contains(text, w) {
				match = false
				break
			}
		}
		if match {
			out = append(out, *p)
		}
	}
	l.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if c := strings.Compare(strings.ToLower(a.Composer), strings.ToLower(b.Composer)); c != 0 {
			return c < 0
		}
		if c := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
			return c < 0
		}
		if a.Instrument != b.Instrument {
			return a.Instrument < b.Instrument
		}
		return a.ID < b.ID
	})
	return out
}

// Get returns one piece.
func (l *Library) Get(id string) (Piece, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	p, ok := l.pieces[id]
	if !ok {
		return Piece{}, ErrNotFound
	}
	return *p, nil
}

// Files returns the folder and base name of a piece's performance files.
func (l *Library) Files(id string) (dir, base string, err error) {
	if _, err := l.Get(id); err != nil {
		return "", "", err
	}
	return l.dir, id, nil
}

// Update changes a piece's metadata.
func (l *Library) Update(id string, patch Patch) (Piece, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, ok := l.pieces[id]
	if !ok {
		return Piece{}, ErrNotFound
	}
	q := *p
	q.Locked = append([]string(nil), p.Locked...)
	lock := func(name string) {
		if !q.locked(name) {
			q.Locked = append(q.Locked, name)
		}
	}
	for _, f := range []struct {
		name string
		src  *string
		dst  *string
	}{{"title", patch.Title, &q.Title}, {"composer", patch.Composer, &q.Composer},
		{"performer", patch.Performer, &q.Performer}, {"recorded_on", patch.RecordedOn, &q.RecordedOn},
		{"instrument", patch.Instrument, &q.Instrument}, {"notes", patch.Notes, &q.Notes},
		{"album", patch.Album, &q.Album}, {"perf_key", patch.PerfKey, &q.PerfKey}} {
		if f.src != nil {
			*f.dst = strings.TrimSpace(*f.src)
			lock(f.name)
		}
	}
	if patch.Track != nil {
		if *patch.Track < 0 {
			return Piece{}, errors.New("the track number cannot be negative")
		}
		q.Track = *patch.Track
		lock("track")
	}
	if patch.Hidden != nil {
		q.Hidden = *patch.Hidden
	}
	if patch.Favorite != nil {
		q.Favorite = *patch.Favorite
	}
	if patch.Keywords != nil {
		kw, err := cleanKeywords(*patch.Keywords)
		if err != nil {
			return Piece{}, err
		}
		q.Keywords = kw
	}
	for _, f := range []struct{ src, dst *string }{
		{patch.Collection, &q.Collection}, {patch.CapturedOn, &q.CapturedOn}, {patch.Licence, &q.Licence}, {patch.GradeWhy, &q.GradeWhy},
		{patch.Award, &q.Award},
	} {
		if f.src != nil {
			*f.dst = strings.TrimSpace(*f.src)
		}
	}
	if patch.Score != nil {
		if *patch.Score < 0 || *patch.Score > 1 {
			return Piece{}, errors.New("the score must be between 0 and 1")
		}
		q.Score = *patch.Score
	}
	if patch.Grade != nil {
		if !validGrade(*patch.Grade) {
			return Piece{}, fmt.Errorf("no such grade %q", *patch.Grade)
		}
		q.Grade = *patch.Grade
	}
	if q.Title == "" {
		return Piece{}, errors.New("the title cannot be empty")
	}
	if err := l.writeMeta(&q); err != nil {
		return Piece{}, err
	}
	*p = q
	return q, nil
}

// Limits of a piece's keywords.
const (
	MaxKeywords      = 30
	MaxKeywordLength = 60
)

// cleanKeywords trims each keyword and drops empty ones and repeats (in
// any case), keeping the order given.
func cleanKeywords(in []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, k := range in {
		k = strings.Join(strings.Fields(k), " ")
		if k == "" || seen[fold(k)] {
			continue
		}
		if len([]rune(k)) > MaxKeywordLength {
			return nil, fmt.Errorf("a keyword can be at most %d characters", MaxKeywordLength)
		}
		seen[fold(k)] = true
		out = append(out, k)
	}
	if len(out) > MaxKeywords {
		return nil, fmt.Errorf("a piece can have at most %d keywords", MaxKeywords)
	}
	return out, nil
}

// Delete removes a piece and its files.
func (l *Library) Delete(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, ok := l.pieces[id]
	if !ok {
		return ErrNotFound
	}
	if err := l.unindex(); err != nil {
		return err
	}
	// The performance first: without its .kb a piece no longer exists, even
	// if the power fails half way.
	for _, ext := range []string{".kb", ".lp", ".sp", ".mid", ".json"} {
		if err := os.Remove(filepath.Join(l.dir, id+ext)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	delete(l.bySHA, p.KBSHA256)
	delete(l.pieces, id)
	return nil
}

// Settings returns the preferences.
func (l *Library) Settings() Settings {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.set
}

// SaveSettings stores the preferences.
func (l *Library) SaveSettings(s Settings) error {
	if s.Level > 0 {
		return errors.New("the level cannot be above 0")
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := writeAtomic(l.settings, append(b, '\n')); err != nil {
		return err
	}
	l.set = s
	return nil
}

// RecordedHere reports whether the piece holds what this piano's sensors
// measured: a recording made on it, or an edited copy of one.
func (p Piece) RecordedHere() bool { return p.Origin == OriginRecorded || p.FromRecording }

// NeedsCorrection reports whether the per-key recording corrections apply
// to the piece: recorded here, and not corrected yet.
func (p Piece) NeedsCorrection() bool { return p.RecordedHere() && !p.Corrected }

// FromTranskun reports whether the piece was transcribed from audio by
// Transkun on the owner's PC (sepianod audio, which says so in the grade's
// reason and the first line of the notes), or is an edited copy of one.
// Its corrections apply as it plays (piano.FixTranscription), except to a
// version saved as drawn (AsDrawn: the editor showed it corrected). A copy
// saved before versions (2026-12-15) holds the stored notes, as the editor
// showed them then, so it takes them like its original.
func (p Piece) FromTranskun() bool {
	if p.Grade != GradeTranscribed {
		return false
	}
	return strings.Contains(p.GradeWhy, "(Transkun)") || strings.HasPrefix(p.Notes, "Transcribed by Transkun")
}
