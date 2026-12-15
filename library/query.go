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
	text                       string   // every searched field, folded
	composer, title, performer string   // folded, for sorting
	perf                       string   // the performance this piece renders
	tier                       int      // qualityTier (native SE: TierNative, split by instrument per list)
	band                       int      // ScoreBand, within its tier
	time                       int64    // updated, else added (Unix ns)
	recorded                   bool     // RecordedHere
	ownAudio                   bool     // FromTranskun: the owner's own transcription
	collection                 string   // Collection, or NoCollection
	inst                       string   // Instrument in lower case (rankKeys)
	titled                     bool     // its .kb header names it (better)
	marked                     bool     // a marked copy, "_…" or "@…" (better)
	cat                        *catKeys // catalogue numbers and the like in its title (works.go)
}

// prepare works out p's keys from its fields.
func (p *Piece) prepare() {
	k := &pieceKeys{
		text: fold(strings.Join([]string{p.Title, p.Composer, p.Performer, p.Album, p.Notes,
			p.SourceName, p.Instrument, p.RecordedOn, p.HeaderText, p.Award, strings.Join(p.Keywords, " ")}, " ")),
		composer: fold(p.Composer), title: fold(p.Title), performer: fold(p.Performer),
		perf: "id:" + p.ID, tier: qualityTier(p), band: scoreBand(p), recorded: p.RecordedHere(),
		ownAudio: p.FromTranskun(), collection: p.Collection, inst: strings.ToLower(p.Instrument),
		titled: ParseHeader(p.HeaderText).Title != "",
		marked: strings.HasPrefix(p.SourceName, "_") || strings.HasPrefix(p.SourceName, "@"),
		cat:    readCatalogue(p),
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
// recordings made here) first; and its band within the tier: for other
// native SE, Steinway renderings, then files naming no instrument, then
// the rest (Bösendorfer); for transcriptions, the score band.
//
// Within TierNative: other Steinway renderings (band 0), no instrument
// named (1: Wayne's), the owner's own SE files for other instruments
// (BandOwnOther: their Bösendorfer renderings), the owner's own
// transcriptions of their CDs and YouTube (BandOwnAudio), then other
// instruments from imported collections (BandOtherInstrument: Vienna's
// Bösendorfer). The owner (2026-12-12): searching everything should
// prefer their own files; their transcriptions had come with the 40,000
// imported ones, after every performance and roll.
func (p *Piece) rank(preferredLower string) (tier, band int) {
	k := p.k()
	if k.tier == TierNative {
		r := rankKeys(k, preferredLower)
		if k.recorded || r <= 1 {
			return TierThisPiano, 0
		}
		if r == 4 {
			if k.collection == NoCollection {
				return TierNative, BandOwnOther
			}
			return TierNative, BandOtherInstrument
		}
		return TierNative, r - 2
	}
	if k.ownAudio {
		return TierNative, BandOwnAudio
	}
	return k.tier, k.band
}

// The bands of TierNative after Steinway (0) and no instrument named (1).
const (
	BandOwnOther        = 2
	BandOwnAudio        = 3
	BandOtherInstrument = 4
)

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
	// Older: "" leaves out versions another has replaced (versions.go),
	// "only" lists only them.
	Older string
	// Sort is "az" (composer, title, performer) or "new" (newest first);
	// "best" (the default) is "az" with BestFirst.
	Sort string
	// BestFirst keeps the best on top (rank: the tiers, then the bands),
	// the chosen order within; FavoritesFirst puts starred rows first
	// within each tier (with BestFirst), or above all (without).
	BestFirst      bool
	FavoritesFirst bool
	Each           bool // every piece its own row; otherwise one row per performance
	Offset, Limit  int  // Limit 0: all
	Facets         bool // the filter menus' values and counts
	// Work: pieces of this work only (Work.ID), and recordings of a whole
	// set that holds it (Row.Inside). ComposerKey: pieces by this composer,
	// whatever the spelling (Composer.Key). NoWork: pieces of no known work.
	Work, ComposerKey   string
	NoWork              bool
	preferredInstrument string
	collections         map[string]bool
}

// Row is one row of a list: a piece, and for a performance with several
// renderings, how many (the piece is the one to play: the instrument
// filtered for, or the best for this piano).
type Row struct {
	Piece Piece `json:"piece"`
	Count int   `json:"count"`
	Work  *Work `json:"work,omitempty"` // the work it plays, when known (works.go)
	// Inside: for a recording of a whole set found by one of its pieces
	// ("24 Preludes, Op. 28" for "raindrop"), the piece searched for.
	Inside *Work `json:"inside,omitempty"`
}

// Facet is one value of a filter menu and how many pieces have it, given
// the other filters. For collections, Rank is the best tier among its
// pieces, so the app can list the best libraries first, and Own says
// whether the library is the owner's own (OwnSE, OwnRecorded, OwnAudio),
// so the app can keep those within reach and the imported ones in a
// pop-up (the owner, 2026-12-12).
type Facet struct {
	Value string `json:"value"`
	Count int    `json:"count"`
	Rank  int    `json:"rank"`
	Own   string `json:"own,omitempty"`
}

// The owner's own libraries (Facet.Own): their SE files (in no collection:
// the Zenph renderings, Wayne's files, uploads), recordings made on this
// piano, and recordings transcribed on their PC by `sepianod audio` (CDs,
// YouTube).
const (
	OwnSE       = "se"
	OwnRecorded = "recorded"
	OwnAudio    = "audio"
)

// ownKind is what makes a piece the owner's own, or "".
func ownKind(p *Piece) string {
	switch {
	case p.Collection == "":
		return OwnSE
	case p.RecordedHere():
		return OwnRecorded
	case p.FromTranskun():
		return OwnAudio
	}
	return ""
}

// Page is one page of a list.
type Page struct {
	Rows   []Row `json:"rows"`
	Total  int   `json:"total"`  // rows in the whole list
	Offset int   `json:"offset"` // of the first row here
	// Hidden is how many hidden pieces the search (and Favorite, Recorded)
	// matches, whatever Hidden asks for: the app's "Hidden (N)" button.
	Hidden int `json:"hidden"`
	// Older is how many versions replaced by another the search matches:
	// the app's "Older versions (N)".
	Older int `json:"older"`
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

// filterValue is the value q's filter on key asks for ("": none). The
// collections are a set (q.collections).
func (q *Query) filterValue(key string) string {
	switch key {
	case "composer":
		return q.Composer
	case "performer":
		return q.Performer
	case "instrument":
		return q.Instrument
	case "origin":
		return q.Origin
	case "grade":
		return q.Grade
	}
	return ""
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
	works  []*Work // each row's work, or nil
	inside []*Work // each row's piece found inside it (Row.Inside), or nil
	hidden int
	older  int // replaced versions the search matches
	facets map[string][]Facet
	used   time.Time
}

const cachedLists = 4

func (q Query) cacheKey() string {
	return strings.Join([]string{q.Q, q.Composer, q.Performer, q.Instrument, q.Origin, q.Grade, strings.Join(q.Collections, "\x01"),
		strconv.FormatBool(q.Favorite), strconv.FormatBool(q.Recorded), q.Hidden, q.Older, q.Sort, strconv.FormatBool(q.BestFirst),
		strconv.FormatBool(q.FavoritesFirst), strconv.FormatBool(q.Each),
		q.Work, q.ComposerKey, strconv.FormatBool(q.NoWork),
		q.preferredInstrument}, "\x00")
}

// Query returns one page of the list q asks for.
func (l *Library) Query(q Query) Page {
	q.normal()
	q.preferredInstrument = strings.ToLower(l.Settings().PreferredInstrument) // in lower case: rankKeys, better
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
	page := Page{Rows: []Row{}, Total: len(hit.rows), Hidden: hit.hidden, Older: hit.older}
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
		page.Rows = append(page.Rows, Row{Piece: *hit.rows[i], Count: hit.counts[i], Work: hit.works[i], Inside: hit.inside[i]})
	}
	l.mu.RUnlock()
	return page
}

// makeList works out the whole list q asks for: one pass over the pieces in
// A to Z order, comparing whole numbers (listIndex), then a sort of the rows
// by whole numbers.
func (l *Library) makeList(q Query) cachedList {
	// Catalogue numbers searched for ("op 27 no 2", "K331") and numbers
	// among a kind ("sonata no 14") must be the work's; the other words may
	// be in the piece's own text or among its work's names ("moonlight
	// sonata"). works.go.
	pq := parseQuery(q.Q)
	var out cachedList
	l.mu.RLock()
	defer l.mu.RUnlock()
	idx := l.listIndex()
	wi := &idx.works
	var insideOf map[int32]*Work // a set's recording: the piece searched for in it
	n := len(idx.ps)
	const coll, inst = facetCollection, facetInstrument
	// The filters as value numbers: -1 not set; -2 a value no piece has.
	var want [numFacets]int32
	for f, key := range facetKeys {
		want[f] = -1
		if v := q.filterValue(key); v != "" {
			if id, ok := idx.ids[f][v]; ok {
				want[f] = id
			} else {
				want[f] = -2
			}
		}
	}
	var chosen []bool // the collections chosen, by number
	if len(q.collections) > 0 {
		chosen = make([]bool, len(idx.values[coll]))
		for c := range q.collections {
			if id, ok := idx.ids[coll][c]; ok {
				chosen[id] = true
			}
		}
	}
	passes := func(f, i int) bool {
		v := idx.facet[f][i]
		if f == coll {
			return chosen == nil || v >= 0 && chosen[v]
		}
		return want[f] == -1 || v == want[f]
	}
	var counts [numFacets][]int32
	for f := range counts {
		counts[f] = make([]int32, len(idx.values[f]))
	}
	collRank := make([]int8, len(idx.values[coll])) // each collection's best tier
	for i := range collRank {
		collRank[i] = 127
	}
	groups := idx.nperf
	if q.Each {
		groups = n
	}
	pick := make([]int32, groups) // the rendering to play, by group
	count := make([]int32, groups)
	for g := range pick {
		pick[g] = -1
	}
	var order []int32 // groups in the order met
	for i, p := range idx.ps {
		k := p.k()
		if q.Favorite && !p.Favorite || q.Recorded && !k.recorded {
			continue
		}
		var work *Work
		wn := wi.work[i]
		if wn >= 0 {
			work = &wi.works[wn]
		}
		if q.NoWork && work != nil || q.ComposerKey != "" && (len(k.cat.parts) == 0 || k.cat.parts[0] != q.ComposerKey) {
			continue
		}
		if q.Work != "" && (work == nil || work.ID != q.Work) {
			it := wi.inSet(q.Work, wn)
			if it == nil || !k.cat.holdsItem(it) {
				continue
			}
			if insideOf == nil {
				insideOf = map[int32]*Work{}
			}
			insideOf[int32(i)] = it
		}
		matched := pq.matches(k, work)
		if wn >= 0 && !pq.empty() && insideOf[int32(i)] == nil && (!matched || k.cat.set) {
			// A whole set's recording, found by a piece in it; or one whose
			// title names it ("Nos. 14 eb; 15 Db "Raindrop"").
			var in *Work
			most := 0
			for _, it := range wi.items[wn] {
				w := &wi.works[it]
				if !k.cat.holdsItem(w) {
					continue
				}
				if !matched && pq.matches(k, w) {
					in = w
					break
				}
				if n := pq.picks(work, w); matched && n > most {
					in, most = w, n
				}
			}
			if in != nil {
				if insideOf == nil {
					insideOf = map[int32]*Work{}
				}
				insideOf[int32(i)] = in
				matched = true
			}
		}
		if !matched {
			continue
		}
		if p.Hidden {
			out.hidden++
		}
		if q.Hidden == "" && p.Hidden || q.Hidden == "only" && !p.Hidden {
			continue
		}
		// A version another has replaced is listed only when asked for.
		if p.ReplacedBy != "" {
			out.older++
		}
		if (p.ReplacedBy != "") != (q.Older == "only") {
			continue
		}
		// Which filters does p fail? A facet counts the pieces every other
		// filter lets through.
		failed, failedF := 0, -1
		for f := range numFacets {
			if !passes(f, i) {
				failed++
				failedF = f
			}
		}
		for f := range numFacets {
			if failed == 0 || failed == 1 && failedF == f {
				if v := idx.facet[f][i]; v >= 0 {
					counts[f][v]++
					if f == coll {
						if t, _ := p.rank(q.preferredInstrument); int8(t) < collRank[v] {
							collRank[v] = int8(t)
						}
					}
				}
			}
		}
		// The rows: every filter but the instrument, which picks the
		// rendering within a performance.
		if failed > 1 || failed == 1 && failedF != inst {
			continue
		}
		g := idx.perf[i]
		if q.Each {
			g = int32(i)
		}
		if count[g] == 0 {
			order = append(order, g)
		}
		count[g]++
		if (want[inst] == -1 || idx.facet[inst][i] == want[inst]) && (pick[g] < 0 || better(p, idx.ps[pick[g]], q.preferredInstrument)) {
			pick[g] = int32(i)
		}
	}
	type row struct {
		az         int32 // the piece's place in A to Z
		n          int32
		tier, band int
		time       int64
		fav        bool
	}
	rows := make([]row, 0, len(order))
	for _, g := range order {
		if j := pick[g]; j >= 0 {
			p := idx.ps[j]
			t, b := p.rank(q.preferredInstrument)
			rows = append(rows, row{j, count[g], t, b, p.k().time, p.Favorite})
		}
	}
	// The best first (tiers), then favorites, then the bands within a tier,
	// then the chosen order. Quality leads (the owner, 2026-12-06: Best first
	// must keep the Zenph Steinway files on top): a starred piece rises within
	// its tier, not above better ones; the competition's starred prize
	// performances had come before every native SE file. Without Best first,
	// favorites lead.
	favCmp := func(a, b *row) int {
		if q.FavoritesFirst && a.fav != b.fav {
			if a.fav {
				return -1
			}
			return 1
		}
		return 0
	}
	cmp := func(a, b *row) int {
		if q.BestFirst {
			if c := cmpInt(a.tier, b.tier); c != 0 {
				return c
			}
		}
		if c := favCmp(a, b); c != 0 {
			return c
		}
		if q.BestFirst {
			if c := cmpInt(a.band, b.band); c != 0 {
				return c
			}
		}
		if q.Sort == "new" && a.time != b.time {
			if a.time > b.time {
				return -1
			}
			return 1
		}
		return cmpInt(int(a.az), int(b.az))
	}
	sort.Slice(rows, func(i, j int) bool { return cmp(&rows[i], &rows[j]) < 0 })
	out.rows = make([]*Piece, len(rows))
	out.counts = make([]int, len(rows))
	out.works = make([]*Work, len(rows))
	out.inside = make([]*Work, len(rows))
	for i, r := range rows {
		out.rows[i], out.counts[i] = idx.ps[r.az], int(r.n)
		if w := wi.work[r.az]; w >= 0 {
			out.works[i] = &wi.works[w]
		}
		out.inside[i] = insideOf[r.az]
	}
	// The facets, their values already in order.
	out.facets = map[string][]Facet{}
	for f, key := range facetKeys {
		fs := []Facet{}
		for v, c := range counts[f] {
			if c > 0 {
				fc := Facet{Value: idx.values[f][v], Count: int(c)}
				if f == coll {
					fc.Rank = int(collRank[v])
					fc.Own = idx.own[v]
				}
				fs = append(fs, fc)
			}
		}
		out.facets[key] = fs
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
	// The albums are already gathered (albumIndex), and the filter menus'
	// values numbered in order (listIndex).
	if field == "album" {
		return slices.Clone(l.albumIndex().names), true
	}
	for f, key := range facetKeys {
		if key == field && key != "collection" {
			l.mu.RLock()
			vs := slices.Clone(l.listIndex().values[f])
			l.mu.RUnlock()
			return vs, true
		}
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
	pref := strings.ToLower(l.Settings().PreferredInstrument)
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

// listIndex numbers the library, once per change, so that a list is one pass
// over whole numbers (makeList): every piece in A to Z order (sorting 50,000
// titles takes the Pi a second or two), the performance each renders, and
// its value for each filter menu, the values themselves numbered in order.
type listIndex struct {
	gen    uint64
	ps     []*Piece // A to Z (cmpPieces)
	perf   []int32  // the performance of ps[i]: its renderings share it
	nperf  int
	facet  [numFacets][]int32  // the value number of ps[i] for facetKeys[f]; -1: none
	values [numFacets][]string // the values, in order (natCompare, folded)
	ids    [numFacets]map[string]int32
	own    []string         // each collection's Facet.Own: the kind most of its pieces are
	works  worksIndex       // the work of ps[i] (works.go)
	pos    map[string]int32 // a piece id's place in ps
}

// numFacets is len(facetKeys); facetInstrument and facetCollection are
// their places in it.
const (
	numFacets       = 6
	facetInstrument = 2
	facetCollection = 5
)

type listCache struct {
	mu  sync.Mutex
	idx *listIndex
}

// listIndex returns the library numbered, until it changes. The caller
// holds l.mu for reading.
func (l *Library) listIndex() *listIndex {
	gen := l.generation()
	l.lists.mu.Lock()
	defer l.lists.mu.Unlock()
	if idx := l.lists.idx; idx != nil && idx.gen == gen && len(idx.ps) == len(l.pieces) {
		return idx
	}
	idx := &listIndex{gen: gen}
	idx.ps = make([]*Piece, 0, len(l.pieces))
	for _, p := range l.pieces {
		idx.ps = append(idx.ps, p)
	}
	sort.Slice(idx.ps, func(i, j int) bool { return cmpPieces(idx.ps[i], idx.ps[j]) < 0 })
	perfs := map[string]int32{}
	idx.perf = make([]int32, len(idx.ps))
	for i, p := range idx.ps {
		k := p.k().perf
		id, ok := perfs[k]
		if !ok {
			id = int32(len(perfs))
			perfs[k] = id
		}
		idx.perf[i] = id
	}
	idx.nperf = len(perfs)
	for f, key := range facetKeys {
		seen := map[string]bool{}
		for _, p := range idx.ps {
			if v := facetValue(p, key); v != "" {
				seen[v] = true
			}
		}
		type val struct{ v, folded string }
		vals := make([]val, 0, len(seen))
		for v := range seen {
			vals = append(vals, val{v, fold(v)})
		}
		sort.Slice(vals, func(i, j int) bool {
			if c := natCompare(vals[i].folded, vals[j].folded); c != 0 {
				return c < 0
			}
			return vals[i].v < vals[j].v
		})
		idx.values[f] = make([]string, len(vals))
		idx.ids[f] = make(map[string]int32, len(vals))
		for i, v := range vals {
			idx.values[f][i] = v.v
			idx.ids[f][v.v] = int32(i)
		}
		idx.facet[f] = make([]int32, len(idx.ps))
		for i, p := range idx.ps {
			idx.facet[f][i] = -1
			if v := facetValue(p, key); v != "" {
				idx.facet[f][i] = idx.ids[f][v]
			}
		}
	}
	// A library is the owner's own when most of its pieces are (an
	// imported collection with one stray piece stays imported).
	kinds := make([]map[string]int, len(idx.values[facetCollection]))
	sizes := make([]int, len(kinds))
	for i, p := range idx.ps {
		v := idx.facet[facetCollection][i]
		if v < 0 {
			continue
		}
		sizes[v]++
		if k := ownKind(p); k != "" {
			if kinds[v] == nil {
				kinds[v] = map[string]int{}
			}
			kinds[v][k]++
		}
	}
	idx.own = make([]string, len(kinds))
	for v, ks := range kinds {
		best := 0
		for _, k := range []string{OwnSE, OwnRecorded, OwnAudio} {
			if n := ks[k]; n > best {
				idx.own[v], best = k, n
			}
		}
		if 2*best <= sizes[v] {
			idx.own[v] = ""
		}
	}
	idx.works = buildWorks(idx.ps)
	idx.pos = make(map[string]int32, len(idx.ps))
	for i, p := range idx.ps {
		idx.pos[p.ID] = int32(i)
	}
	l.lists.idx = idx
	return idx
}

// WorkOf is the work piece id plays, or nil when the library knows none.
func (l *Library) WorkOf(id string) *Work {
	l.mu.RLock()
	defer l.mu.RUnlock()
	idx := l.listIndex()
	i, ok := idx.pos[id]
	if !ok {
		return nil
	}
	if w := idx.works.work[i]; w >= 0 {
		return &idx.works.works[w]
	}
	return nil
}
