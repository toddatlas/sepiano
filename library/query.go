package library

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Lists a page at a time (docs/LIBRARY-SCALE.md). The app used to download
// the whole library for every list and search, which at 50,000 pieces is
// 56 MB; now the Pi searches, filters, groups the renderings of one
// performance into one row, sorts, and sends one page.

// pieceKeys are a piece's search text and sort keys, worked out once.
type pieceKeys struct {
	text                       string // every searched field, folded
	composer, title, performer string // folded, for sorting
	perf                       string // the performance this piece renders
	tier                       int    // qualityTier (native SE: TierNative, split by instrument per list)
	band                       int    // ScoreBand, within its tier
	time                       int64  // updated, else added (Unix ns)
	recorded                   bool   // RecordedHere
	collection                 string // Collection, or NoCollection
}

// prepare works out p's keys from its fields.
func (p *Piece) prepare() {
	k := &pieceKeys{
		text: fold(strings.Join([]string{p.Title, p.Composer, p.Performer, p.Album, p.Notes,
			p.SourceName, p.Instrument, p.RecordedOn, p.HeaderText, p.Award}, " ")),
		composer: fold(p.Composer), title: fold(p.Title), performer: fold(p.Performer),
		perf: "id:" + p.ID, tier: qualityTier(p), band: scoreBand(p), recorded: p.RecordedHere(),
		collection: p.Collection,
	}
	if k.collection == "" {
		k.collection = NoCollection
	}
	if p.PerfKey != "" {
		k.perf = "k:" + p.PerfKey
	}
	if !p.UpdatedAt.IsZero() {
		k.time = p.UpdatedAt.UnixNano()
	} else {
		k.time = p.AddedAt.UnixNano()
	}
	p.keys = k
}

func (p *Piece) k() *pieceKeys {
	if p.keys == nil {
		p.prepare()
	}
	return p.keys
}

// The "Best first" tiers (the owner's order, 2026-11-28), best first. A
// piece's tier is worked out once, with its keys; the instrument preferred
// in the settings splits native SE at each list.
const (
	TierThisPiano   = 0 // native SE for this piano (its own rendering, and recordings made on it)
	TierNative      = 1 // other native SE: other Steinway renderings, Bösendorfer (Vienna)
	TierPrize       = 2 // prize-winning competition performances
	TierSEMIDI      = 3 // SE exported as MIDI (Batik)
	TierRoll        = 4 // reproducing and other piano rolls
	TierPerformance = 5 // other captured performances (MAESTRO, ASAP, e-Competition)
	TierTranscribed = 6 // transcribed from audio, better-graded first (ScoreBand)
	TierSequenced   = 7 // typed in
)

// qualityTier is a piece's tier (for native SE, TierNative: rank splits
// off this piano's own).
func qualityTier(p *Piece) int {
	switch p.Grade {
	case "", GradeNative:
		return TierNative
	case GradePerformance:
		if p.Award != "" {
			return TierPrize
		}
		return TierPerformance
	case GradeSEMIDI:
		return TierSEMIDI
	case GradeRoll:
		return TierRoll
	case GradeTranscribed:
		return TierTranscribed
	case GradeSequenced:
		return TierSequenced
	}
	return TierPerformance
}

// scoreBand orders a tier's pieces by their source's grading (Score), in
// a few bands so the chosen order still holds within each: 0.98 and up,
// 0.95, 0.9, 0.8, then below. A piece without a score counts as 0.9.
func scoreBand(p *Piece) int {
	if p.Grade != GradeTranscribed {
		return 0
	}
	s := p.Score
	if s == 0 {
		s = 0.9
	}
	switch {
	case s >= 0.98:
		return 0
	case s >= 0.95:
		return 1
	case s >= 0.9:
		return 2
	case s >= 0.8:
		return 3
	}
	return 4
}

// rank is a piece's place in "Best first" for a list: its tier, native SE
// for this piano (the preferred instrument and its variants, and
// recordings made here) first; and its score band.
func (p *Piece) rank(preferred string) (tier, band int) {
	k := p.k()
	if k.tier == TierNative && (k.recorded || Rank(p.Instrument, preferred) <= 1) {
		return TierThisPiano, 0
	}
	return k.tier, k.band
}

// NoCollection stands for pieces in no collection, where collections are
// listed or chosen (the owner's own files: Zenph renderings, uploads).
const NoCollection = "(none)"

// accents maps a lower-case letter with an accent to its letter, as the app's
// fold does (NFD, then the combining marks dropped), for the letters names in
// the library use. Letters with no decomposition (ø, ł, æ, ß, đ) stay.
var accents = func() map[rune]rune {
	m := map[rune]rune{}
	for base, list := range map[rune]string{
		'a': "àáâãäåāăąǎ", 'c': "çćĉċč", 'd': "ď", 'e': "èéêëēĕėęě", 'g': "ĝğġģ", 'h': "ĥ",
		'i': "ìíîïĩīĭįǐ", 'j': "ĵ", 'k': "ķ", 'l': "ĺļľ", 'n': "ñńņň", 'o': "òóôõöōŏőǒ",
		'r': "ŕŗř", 's': "śŝşšș", 't': "ţťț", 'u': "ùúûüũūŭůűųǔ", 'w': "ŵ", 'y': "ýÿŷ", 'z': "źżž",
	} {
		for _, r := range list {
			m[r] = base
		}
	}
	return m
}()

// fold is s in lower case without accents, so "dvorak" finds "Dvořák" (the
// app's fold).
func fold(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= utf8.RuneSelf || 'A' <= c && c <= 'Z' {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		r = unicode.ToLower(r)
		if a, ok := accents[r]; ok {
			r = a
		} else if unicode.Is(unicode.Mn, r) {
			continue // a combining mark already apart from its letter
		}
		b.WriteRune(r)
	}
	return b.String()
}

// natCompare compares folded text as the app's collator does with numeric
// on: runs of digits by their value, so "No. 2" comes before "No. 10".
func natCompare(a, b string) int {
	for a != "" && b != "" {
		if isDigit(a[0]) && isDigit(b[0]) {
			da, db := digits(a), digits(b)
			na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if len(na) != len(nb) {
				return cmpInt(len(na), len(nb))
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
			continue
		}
		ra, sa := utf8.DecodeRuneInString(a)
		rb, sb := utf8.DecodeRuneInString(b)
		if ra != rb {
			return cmpInt(int(ra), int(rb))
		}
		a, b = a[sa:], b[sb:]
	}
	return cmpInt(len(a), len(b))
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func digits(s string) int {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// cmpPieces orders by composer (pieces without one last), title and
// performer, as the app's A–Z.
func cmpPieces(a, b *Piece) int {
	ka, kb := a.k(), b.k()
	if (ka.composer == "") != (kb.composer == "") {
		if ka.composer == "" {
			return 1
		}
		return -1
	}
	if c := natCompare(ka.composer, kb.composer); c != 0 {
		return c
	}
	if c := natCompare(ka.title, kb.title); c != 0 {
		return c
	}
	if c := natCompare(ka.performer, kb.performer); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

// Query asks for one page of the library's list.
type Query struct {
	Q                   string // words, all of which must appear
	Composer, Performer string // exact values (the filter menus)
	Instrument          string
	Origin, Grade       string
	// Collections: pieces of any of these (NoCollection: in none); none
	// given, all. Collection, if set, is one more.
	Collections []string
	Collection  string
	Favorite    bool   // starred pieces only
	Recorded    bool   // recordings made on this piano, and copies of them
	Hidden      string // "" leaves hidden pieces out, "only", "all"
	// Sort is "az" (composer, title, performer) or "new" (newest first);
	// "best" (the default) is "az" with BestFirst.
	Sort string
	// BestFirst keeps the best on top (rank: the tiers, then the score
	// bands), the chosen order within; FavoritesFirst puts starred rows
	// above even those.
	BestFirst           bool
	FavoritesFirst      bool
	Each                bool // every piece its own row; otherwise one row per performance
	Offset, Limit       int  // Limit 0: all
	Facets              bool // the filter menus' values and counts
	preferredInstrument string
	collections         map[string]bool
}

// Row is one row of a list: a piece, and for a performance with several
// renderings, how many (the piece is the one to play: the instrument
// filtered for, or the best for this piano).
type Row struct {
	Piece Piece `json:"piece"`
	Count int   `json:"count"`
}

// Facet is one value of a filter menu and how many pieces have it, given
// the other filters. For collections, Rank is the best tier among its
// pieces, so the app can list the best libraries first.
type Facet struct {
	Value string `json:"value"`
	Count int    `json:"count"`
	Rank  int    `json:"rank"`
}

// Page is one page of a list.
type Page struct {
	Rows   []Row `json:"rows"`
	Total  int   `json:"total"`  // rows in the whole list
	Offset int   `json:"offset"` // of the first row here
	// Hidden is how many hidden pieces the search (and Favorite, Recorded)
	// matches, whatever Hidden asks for: the app's "Hidden (N)" button.
	Hidden int `json:"hidden"`
	// Facets, if asked for: the values of composer, performer, instrument,
	// origin, grade and collection among the pieces the other filters leave.
	Facets map[string][]Facet `json:"facets,omitempty"`
}

// facetKeys are the filter menus, in Query's fields.
var facetKeys = []string{"composer", "performer", "instrument", "origin", "grade", "collection"}

func facetValue(p *Piece, key string) string {
	switch key {
	case "composer":
		return p.Composer
	case "performer":
		return p.Performer
	case "instrument":
		return p.Instrument
	case "origin":
		return p.Origin
	case "grade":
		return p.Grade
	case "collection":
		return p.k().collection
	}
	return ""
}

// passes says whether p passes the filter on key (an unset filter passes
// everything).
func (q *Query) passes(p *Piece, key string) bool {
	var want string
	switch key {
	case "composer":
		want = q.Composer
	case "performer":
		want = q.Performer
	case "instrument":
		want = q.Instrument
	case "origin":
		want = q.Origin
	case "grade":
		want = q.Grade
	case "collection":
		return len(q.collections) == 0 || q.collections[p.k().collection]
	}
	return want == "" || facetValue(p, key) == want
}

// normal settles a query's defaults: the old "best" order, the
// collections as a set.
func (q *Query) normal() {
	if q.Sort == "" || q.Sort == "best" {
		q.Sort, q.BestFirst = "az", true
	}
	q.collections = nil
	for _, c := range append(slices.Clone(q.Collections), q.Collection) {
		if c != "" {
			if q.collections == nil {
				q.collections = map[string]bool{}
			}
			q.collections[c] = true
		}
	}
	q.Collections = q.Collections[:0:0]
	for c := range q.collections {
		q.Collections = append(q.Collections, c)
	}
	sort.Strings(q.Collections)
	q.Collection = ""
}

// queryCache keeps the last few lists made (rows in order), so scrolling
// through one fetches its pages without making it again.
type queryCache struct {
	mu      sync.Mutex
	entries []cachedList
}

type cachedList struct {
	key    string
	gen    uint64
	rows   []*Piece
	counts []int
	hidden int
	facets map[string][]Facet
	used   time.Time
}

const cachedLists = 4

func (q Query) cacheKey() string {
	return strings.Join([]string{q.Q, q.Composer, q.Performer, q.Instrument, q.Origin, q.Grade, strings.Join(q.Collections, "\x01"),
		strconv.FormatBool(q.Favorite), strconv.FormatBool(q.Recorded), q.Hidden, q.Sort, strconv.FormatBool(q.BestFirst),
		strconv.FormatBool(q.FavoritesFirst), strconv.FormatBool(q.Each),
		q.preferredInstrument}, "\x00")
}

// Query returns one page of the list q asks for.
func (l *Library) Query(q Query) Page {
	q.normal()
	q.preferredInstrument = l.Settings().PreferredInstrument
	key, gen := q.cacheKey(), l.generation()
	l.cache.mu.Lock()
	var hit *cachedList
	for i := range l.cache.entries {
		if e := &l.cache.entries[i]; e.key == key && e.gen == gen {
			e.used = time.Now()
			hit = e
			break
		}
	}
	l.cache.mu.Unlock()
	if hit == nil {
		e := l.makeList(q)
		e.key, e.gen, e.used = key, gen, time.Now()
		l.cache.mu.Lock()
		if len(l.cache.entries) < cachedLists {
			l.cache.entries = append(l.cache.entries, e)
		} else {
			old := 0
			for i, x := range l.cache.entries {
				if x.used.Before(l.cache.entries[old].used) {
					old = i
				}
			}
			l.cache.entries[old] = e
		}
		l.cache.mu.Unlock()
		hit = &e
	}
	page := Page{Rows: []Row{}, Total: len(hit.rows), Hidden: hit.hidden}
	if q.Facets {
		page.Facets = hit.facets
	}
	from := min(max(q.Offset, 0), len(hit.rows))
	to := len(hit.rows)
	if q.Limit > 0 {
		to = min(from+q.Limit, to)
	}
	page.Offset = from
	l.mu.RLock()
	for i := from; i < to; i++ {
		page.Rows = append(page.Rows, Row{Piece: *hit.rows[i], Count: hit.counts[i]})
	}
	l.mu.RUnlock()
	return page
}

// makeList works out the whole list q asks for.
func (l *Library) makeList(q Query) cachedList {
	words := strings.Fields(fold(q.Q))
	var out cachedList
	// The facets are always counted (cheap), so the pages after the first
	// come from the same cached list.
	counts := map[string]map[string]int{}
	for _, k := range facetKeys {
		counts[k] = map[string]int{}
	}
	collRank := map[string]int{} // each collection's best tier
	type group struct {
		pick  *Piece
		count int
	}
	groups := map[string]*group{}
	var order []string // groups in the order met (Each: piece ids)
	l.mu.RLock()
	for _, p := range l.pieces {
		k := p.k()
		if q.Favorite && !p.Favorite || q.Recorded && !k.recorded {
			continue
		}
		match := true
		for _, w := range words {
			if !strings.Contains(k.text, w) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if p.Hidden {
			out.hidden++
		}
		if q.Hidden == "" && p.Hidden || q.Hidden == "only" && !p.Hidden {
			continue
		}
		// Which filters does p fail? A facet counts the pieces every other
		// filter lets through.
		failed, failedKey := 0, ""
		for _, fk := range facetKeys {
			if !q.passes(p, fk) {
				failed++
				failedKey = fk
			}
		}
		for _, fk := range facetKeys {
			if failed == 0 || failed == 1 && failedKey == fk {
				if v := facetValue(p, fk); v != "" {
					counts[fk][v]++
					if fk == "collection" {
						if t, _ := p.rank(q.preferredInstrument); !hasRank(collRank, v) || t < collRank[v] {
							collRank[v] = t
						}
					}
				}
			}
		}
		// The rows: every filter but the instrument, which picks the
		// rendering within a performance.
		if failed > 1 || failed == 1 && failedKey != "instrument" {
			continue
		}
		gk := k.perf
		if q.Each {
			gk = p.ID
		}
		g := groups[gk]
		if g == nil {
			g = &group{}
			groups[gk] = g
			order = append(order, gk)
		}
		g.count++
		switch {
		case q.Instrument != "":
			if p.Instrument == q.Instrument && (g.pick == nil || better(p, g.pick, q.preferredInstrument)) {
				g.pick = p
			}
		case g.pick == nil || better(p, g.pick, q.preferredInstrument):
			g.pick = p
		}
	}
	type row struct {
		p          *Piece
		n          int
		tier, band int
	}
	rows := make([]row, 0, len(order))
	for _, gk := range order {
		if g := groups[gk]; g.pick != nil {
			t, b := g.pick.rank(q.preferredInstrument)
			rows = append(rows, row{g.pick, g.count, t, b})
		}
	}
	// Favorites first, then the best (tiers, then score bands), then the
	// chosen order.
	cmp := func(a, b *row) int {
		if q.FavoritesFirst && a.p.Favorite != b.p.Favorite {
			if a.p.Favorite {
				return -1
			}
			return 1
		}
		if q.BestFirst {
			if c := cmpInt(a.tier, b.tier); c != 0 {
				return c
			}
			if c := cmpInt(a.band, b.band); c != 0 {
				return c
			}
		}
		if q.Sort == "new" {
			if ta, tb := a.p.k().time, b.p.k().time; ta != tb {
				if ta > tb {
					return -1
				}
				return 1
			}
		}
		return cmpPieces(a.p, b.p)
	}
	sort.Slice(rows, func(i, j int) bool { return cmp(&rows[i], &rows[j]) < 0 })
	l.mu.RUnlock()
	out.rows = make([]*Piece, len(rows))
	out.counts = make([]int, len(rows))
	for i, r := range rows {
		out.rows[i], out.counts[i] = r.p, r.n
	}
	out.facets = map[string][]Facet{}
	for _, fk := range facetKeys {
		fs := make([]Facet, 0, len(counts[fk]))
		for v, n := range counts[fk] {
			f := Facet{Value: v, Count: n}
			if fk == "collection" {
				f.Rank = collRank[v]
			}
			fs = append(fs, f)
		}
		sort.Slice(fs, func(i, j int) bool {
			if c := natCompare(fold(fs[i].Value), fold(fs[j].Value)); c != 0 {
				return c < 0
			}
			return fs[i].Value < fs[j].Value
		})
		out.facets[fk] = fs
	}
	return out
}

// IDs returns the ids of every row of the list q asks for (the app's "All
// shown").
func (l *Library) IDs(q Query) []string {
	q.Offset, q.Limit = 0, 0
	p := l.Query(q)
	ids := make([]string, len(p.Rows))
	for i, r := range p.Rows {
		ids[i] = r.Piece.ID
	}
	return ids
}

// Values lists the distinct values of a field (composer, performer, album,
// instrument, collection), sorted, for suggestions as one types.
func (l *Library) Values(field string) ([]string, bool) {
	get := map[string]func(*Piece) string{
		"composer": func(p *Piece) string { return p.Composer }, "performer": func(p *Piece) string { return p.Performer },
		"album": func(p *Piece) string { return p.Album }, "instrument": func(p *Piece) string { return p.Instrument },
		"collection": func(p *Piece) string { return p.Collection },
	}[field]
	if get == nil {
		return nil, false
	}
	seen := map[string]bool{}
	l.mu.RLock()
	for _, p := range l.pieces {
		if v := get(p); v != "" {
			seen[v] = true
		}
	}
	l.mu.RUnlock()
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if c := natCompare(fold(out[i]), fold(out[j])); c != 0 {
			return c < 0
		}
		return out[i] < out[j]
	})
	return out, true
}

// Related is what a piece's page shows besides the piece: its other
// renderings (best first), the piece it was made from, and the copies made
// from it (newest first).
type Related struct {
	Renderings []Piece `json:"renderings"`
	MadeFrom   *Piece  `json:"made_from"`
	Copies     []Piece `json:"copies"`
}

// Related returns what is related to piece id.
func (l *Library) Related(id string) (Related, error) {
	pref := l.Settings().PreferredInstrument
	l.mu.RLock()
	defer l.mu.RUnlock()
	p, ok := l.pieces[id]
	if !ok {
		return Related{}, ErrNotFound
	}
	r := Related{Renderings: []Piece{}, Copies: []Piece{}}
	var others, copies []*Piece
	for _, o := range l.pieces {
		if o.ID == id {
			continue
		}
		if p.PerfKey != "" && o.PerfKey == p.PerfKey {
			others = append(others, o)
		}
		if o.EditedFrom == id {
			copies = append(copies, o)
		}
	}
	sort.Slice(others, func(i, j int) bool { return better(others[i], others[j], pref) })
	sort.Slice(copies, func(i, j int) bool {
		if !copies[i].AddedAt.Equal(copies[j].AddedAt) {
			return copies[i].AddedAt.After(copies[j].AddedAt)
		}
		return copies[i].ID < copies[j].ID
	})
	for _, o := range others {
		r.Renderings = append(r.Renderings, *o)
	}
	for _, o := range copies {
		r.Copies = append(r.Copies, *o)
	}
	if f := l.pieces[p.EditedFrom]; p.EditedFrom != "" && f != nil {
		c := *f
		r.MadeFrom = &c
	}
	return r, nil
}

// Fold is text in lower case without accents, as the library searches it.
func Fold(s string) string { return fold(s) }

// Count is how many pieces the library holds, hidden ones included.
func (l *Library) Count() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.pieces)
}

// Each calls f with every piece (a copy), in no order. f must not call the
// library: it runs under the library's lock.
func (l *Library) Each(f func(Piece)) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, p := range l.pieces {
		f(*p)
	}
}

// Generation counts the library's changes: it moves whenever a piece is
// added, changed or removed.
func (l *Library) Generation() uint64 { return l.generation() }

func hasRank(m map[string]int, k string) bool {
	_, ok := m[k]
	return ok
}
