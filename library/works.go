package library

import (
	_ "embed"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// Works: the pieces of the library grouped by the work they play, so that
// search finds a work by any of its names and numbers ("Moonlight Sonata",
// "Op. 27 No. 2", "Sonata No. 14", "K. 331" or "K. 300i"), and each piece
// shows its work's common name (the owner, 2026-12-06). Nothing is written
// to the pieces: the works are worked out with the list index, once per
// change.
//
// Most of it the library teaches itself, from its 50,000 titles:
//   - a title naming two catalogues links them ("Op.142, D.935");
//   - a title with a work's number and its catalogue number links them
//     ("Piano Sonata No.14 … Op.27 No.2": Sonata No. 14 is Op. 27 No. 2,
//     for the titles that give only "Piano Sonata No. 14: IV");
//   - so does a kind and a key, when one work alone has them ("Prelude in
//     C sharp minor" by Rachmaninoff);
//   - a name in quotes in one title ("Moonlight") is the work's in all.
//
// works.txt adds the famous names that titles seldom give ("Raindrop",
// "Minute Waltz"), English names for French and German titles, and Mozart's
// newer Köchel numbers.

//go:embed works.txt
var worksTable string

// Work is what the library knows of a piece's work.
type Work struct {
	ID          string   `json:"id"`                  // "beethoven|op27.2": its composer and main number
	Composer    string   `json:"composer"`            // as most of its pieces spell it
	ComposerKey string   `json:"composer_key"`        // "beethoven" (Composer.Key)
	Kind        string   `json:"kind,omitempty"`      // "sonata", for grouping a composer's works
	Pieces      int      `json:"pieces"`              // pieces of it in the library (not hidden)
	Name        string   `json:"name"`                // "Piano Sonata No. 14 in C-sharp minor, Op. 27 No. 2"
	Nickname    string   `json:"nickname,omitempty"`  // "Moonlight"
	Nicknames   []string `json:"nicknames,omitempty"` // every other name it goes by
	Catalogue   []string `json:"catalogue,omitempty"` // "Op. 27 No. 2", "K. 300i"
	text        string   // its names and numbers, folded, for search
	refs        []string // its catalogue keys ("op27.2"), for a number searched
	kinds       []string // its numbers among its kind ("sonata 14"), for "Sonata No. 14" searched
	fulls       []string // its keys with their composers
	set         bool     // a set whose pieces are works of their own (worksIndex.items)
}

// curatedWork is one line of works.txt.
type curatedWork struct {
	keys      []string // full keys ("beethoven|op27.2"), the main one first
	name      string
	nicknames []string // shown
	searched  []string // other names, for search only (marked ~)
	aliases   []string // "composer|sonata 14"
	composer  string
}

var curatedOnce sync.Once
var curated []curatedWork

var reRangeNum = regexp.MustCompile(`^(.*?)(\d+)-(\d+)$`)

// curatedWorks reads works.txt: composer | catalogue | name | nicknames |
// also. A range ("BWV 846-869", "S. 244 No. 1-19") is one line for many
// works, {n} counting from 1.
func curatedWorks() []curatedWork {
	curatedOnce.Do(func() {
		for _, line := range strings.Split(worksTable, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || line[0] == '#' {
				continue
			}
			f := strings.Split(line, "|")
			for len(f) < 5 {
				f = append(f, "")
			}
			for i := range f {
				f[i] = strings.TrimSpace(f[i])
			}
			parts := composerParts(f[0])
			if len(parts) == 0 {
				continue
			}
			comp := parts[0]
			cat := f[1]
			from, to, prefix := 1, 1, ""
			ranged := false
			if m := reRangeNum.FindStringSubmatch(cat); m != nil {
				prefix = m[1]
				from, _ = strconv.Atoi(m[2])
				to, _ = strconv.Atoi(m[3])
				ranged = true
			}
			for n := from; n <= to; n++ {
				idx := strconv.Itoa(n - from + 1)
				sub := func(s string) string { return strings.ReplaceAll(s, "{n}", idx) }
				c := curatedWork{composer: comp, name: sub(f[2])}
				catN := cat
				if ranged {
					catN = prefix + strconv.Itoa(n)
				}
				if catN != "" {
					for _, r := range catRefs(catN, parts, false) {
						c.keys = append(c.keys, r.full())
					}
				}
				if len(c.keys) == 0 {
					c.keys = []string{comp + "|w:" + fold(c.name)}
				}
				for _, nk := range strings.Split(sub(f[3]), ";") {
					if nk = strings.TrimSpace(nk); strings.HasPrefix(nk, "~") {
						c.searched = append(c.searched, strings.TrimSpace(nk[1:]))
					} else if nk != "" {
						c.nicknames = append(c.nicknames, nk)
					}
				}
				for _, a := range strings.Split(sub(f[4]), ";") {
					if a = strings.TrimSpace(a); a == "" {
						continue
					}
					if rs := catRefs(a, parts, false); len(rs) > 0 {
						for _, r := range rs {
							c.keys = append(c.keys, r.full())
						}
						continue
					}
					for _, g := range genreNumbers(fold(a)) {
						c.aliases = append(c.aliases, comp+"|"+g)
					}
				}
				curated = append(curated, c)
			}
		}
	})
	return curated
}

// catKeys are a piece's catalogue facts, read once with its keys.
type catKeys struct {
	parts  []string // its composers
	refs   []catRef
	genres []string // "sonata 14"
	genre  string   // the first kind of piece its title names
	keysig string   // "db major"
	quotes []string
	holds  []string // part of a set: the numbers it holds ("Op. 28, Nos. 15 and 24")
	some   bool     // its title names some of the set: it holds only holds
	set    bool     // its title names a set ("24 Preludes", "Études"), not one work
}

// The numbers of a set a recording holds, after the set's number:
// ", Nos. 15 and 24", " nos. 6 & 11", " (Nos. 13-24)", and the Duo-Art
// rolls' " Nos. 14 eb; 15 Db" (each number with its key).
var (
	reHoldsStart = regexp.MustCompile(`(?i)^\s*[,:(]?\s*(?:nos|nrs|numbers)\b\.?\s*`)
	reHoldsNum   = regexp.MustCompile(`(?i)^(\d{1,3})(?:\s*(?:-|–|to)\s*(\d{1,3}))?`)
	reHoldsKey   = regexp.MustCompile(`^\s+[A-Ga-g](?:#|b|♯|♭|-flat|-sharp)?(?:\s+(?:major|minor))?`)
	reHoldsSep   = regexp.MustCompile(`(?i)^\s*(?:,|;|&amp;|&|\+)?\s*(?:and\b\s*)?(?:(?:nos?|nrs?)\b\.?\s*)?`)
)

// holdsOf reads the numbers a title names after a set's number ("Nos. 15
// and 24", "Nos. 13-24"). named says the title names some of the set,
// even when none of its numbers can be read ("Nos. l C; 2 a").
func holdsOf(s string) (nums []string, named bool) {
	m := reHoldsStart.FindStringIndex(s)
	if m == nil {
		return nil, false
	}
	s = s[m[1]:]
	for {
		n := reHoldsNum.FindStringSubmatchIndex(s)
		if n == nil {
			break
		}
		a, _ := strconv.Atoi(s[n[2]:n[3]])
		b := a
		if n[4] >= 0 {
			if v, _ := strconv.Atoi(s[n[4]:n[5]]); v >= a && v-a < 60 {
				b = v
			}
		}
		for i := a; i <= b; i++ {
			nums = append(nums, strconv.Itoa(i))
		}
		s = s[n[1]:]
		// A key after the number ("14 eb"), but not the "a" of "and".
		if k := reHoldsKey.FindStringIndex(s); k != nil && (k[1] == len(s) || !unicode.IsLetter(rune(s[k[1]]))) {
			s = s[k[1]:]
		}
		sep := reHoldsSep.FindStringIndex(s)
		if sep == nil || sep[1] == 0 {
			break
		}
		s = s[sep[1]:]
	}
	return nums, true
}

func readCatalogue(p *Piece) *catKeys {
	c := &catKeys{parts: composerParts(p.Composer)}
	if len(c.parts) == 0 {
		return c
	}
	f := fold(p.Title)
	c.refs = catRefs(p.Title, c.parts, false)
	c.genres = genreNumbers(f)
	c.genre = firstGenre(f)
	c.keysig = keySignature(f)
	c.quotes = quotedNames(p.Title)
	if r, ok := c.main(); ok && r.sub == "" {
		c.set = isSet(p.Title[:r.start])
		if nums, named := holdsOf(p.Title[r.end:]); named {
			c.holds, c.some, c.set = nums, true, true
		}
	}
	return c
}

// holdsItem says whether a recording of a set holds one of its works:
// all of them, unless its title names some ("Nos. 15 and 24").
func (c *catKeys) holdsItem(item *Work) bool {
	if !c.set {
		return false // "Sonata in E-flat major, Op. 27": one of them
	}
	if !c.some {
		return true
	}
	for _, full := range item.fulls {
		if d := strings.LastIndexByte(full, '.'); d > strings.IndexByte(full, '|') && slices.Contains(c.holds, full[d+1:]) {
			return true
		}
	}
	return false
}

// main is the ref a piece is filed under: one with a number in its set
// (Op. 27 No. 2) before a whole set's, an opus number before others.
func (c *catKeys) main() (catRef, bool) {
	if len(c.refs) == 0 {
		return catRef{}, false
	}
	best := c.refs[0]
	score := func(r catRef) int {
		s := 0
		if r.sub != "" {
			s += 2
		}
		if r.sys == "op" || r.sys == "bwv" || r.sys == "d" || r.sys == "s" || r.sys == "hob" {
			s++
		}
		if r.sys == "k" && isK6(r.num) {
			s -= 2
		}
		return s
	}
	for _, r := range c.refs[1:] {
		if score(r) > score(best) {
			best = r
		}
	}
	return best, true
}

func isK6(num string) bool { return num != "" && num[len(num)-1] >= 'a' && num[len(num)-1] <= 'z' }

// sysLabel tells catalogues apart for linking: Mozart's newer Köchel
// numbers are a catalogue of their own.
func sysLabel(full string) string {
	_, key, _ := strings.Cut(full, "|")
	i := 0
	for i < len(key) && !isDigit(key[i]) {
		i++
	}
	if key[:i] == "k" {
		num, _, _ := strings.Cut(key[i:], ".")
		if isK6(num) {
			return "k6"
		}
	}
	return key[:i]
}

// worksIndex is the library grouped into works: work[i] is the work of the
// list index's piece i (-1: none known).
type worksIndex struct {
	work      []int32
	works     []Work
	byID      map[string]int32
	composers []Composer
	// items: a set's works ("24 Preludes, Op. 28" → Op. 28 No. 1 … No. 24),
	// so that a search for one finds the recordings of the whole set too
	// (the owner, 2026-12-06: the piece "inside" should be found and shown).
	items map[int32][]int32
}

// Composer is one composer of the library, spellings brought together
// ("Albeniz", "Albéniz" and "Albéniz / Godowsky" are albeniz).
type Composer struct {
	Key    string `json:"key"`    // folded surname (composerParts)
	Name   string `json:"name"`   // the spelling most of the pieces use
	Pieces int    `json:"pieces"` // pieces (not hidden)
	Works  int    `json:"works"`  // works known
}

// buildWorks groups ps (the list index's pieces) into works.
func buildWorks(ps []*Piece) worksIndex {
	nodes := map[string]int{}
	var parent []int
	var keyOf []string
	node := func(k string) int {
		if i, ok := nodes[k]; ok {
			return i
		}
		i := len(parent)
		nodes[k] = i
		parent = append(parent, i)
		keyOf = append(keyOf, k)
		return i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		if ra, rb := find(a), find(b); ra != rb {
			parent[rb] = ra
		}
	}

	// The famous works, with their other numbers.
	cur := curatedWorks()
	curOf := map[int]*curatedWork{} // a curated work's main node
	for i := range cur {
		c := &cur[i]
		first := node(c.keys[0])
		curOf[first] = c
		for _, k := range c.keys[1:] {
			union(first, node(k))
		}
	}

	// Two catalogues in one title: link each number to the one most often
	// beside it in the other catalogue, when that one agrees.
	type pair struct{ a, b int }
	votes := map[pair]int{}
	cks := make([]*catKeys, len(ps))
	for i, p := range ps {
		c := p.k().cat
		cks[i] = c
		for j, a := range c.refs {
			na := node(a.full())
			for _, b := range c.refs[j+1:] {
				nb := node(b.full())
				if na != nb && sysLabel(a.full()) != sysLabel(b.full()) {
					votes[pair{na, nb}]++
					votes[pair{nb, na}]++
				}
			}
		}
	}
	bestOf := map[[2]string]int{} // node, other catalogue → its partner
	bestN := map[[2]string]int{}
	for pr, n := range votes {
		k := [2]string{strconv.Itoa(pr.a), sysLabel(keyOf[pr.b])}
		if n > bestN[k] || n == bestN[k] && pr.b < bestOf[k] {
			bestN[k], bestOf[k] = n, pr.b
		}
	}
	for pr := range votes {
		if bestOf[[2]string{strconv.Itoa(pr.a), sysLabel(keyOf[pr.b])}] == pr.b &&
			bestOf[[2]string{strconv.Itoa(pr.b), sysLabel(keyOf[pr.a])}] == pr.a {
			union(pr.a, pr.b)
		}
	}

	// A work's number or key within its composer's works of that kind.
	numVotes := map[string]map[string]int{}
	keyVotes := map[string]map[string]int{}
	vote := func(m map[string]map[string]int, k, full string) {
		if m[k] == nil {
			m[k] = map[string]int{}
		}
		m[k][full]++
	}
	for _, c := range cks {
		r, ok := c.main()
		if !ok {
			continue
		}
		for _, g := range c.genres {
			vote(numVotes, r.composer+"|"+g, r.full())
		}
		if c.keysig != "" && c.genre != "" {
			vote(keyVotes, r.composer+"|"+c.genre+"|"+c.keysig, r.full())
		}
	}
	aliases := map[string]string{}
	for k, m := range numVotes {
		if w := winner(m, 2, 0.75); w != "" {
			aliases[k] = w
		}
	}
	// Several numbers of one kind on one work: it is a set ("Nocturnes,
	// Op.9: Nocturne No.1", "… No.2"), and none of them names it.
	numbers := map[string]int{} // composer|kind → target: how many numbers
	for k, full := range aliases {
		i := strings.LastIndexByte(k, ' ')
		numbers[k[:i]+"→"+full]++
	}
	for k, full := range aliases {
		i := strings.LastIndexByte(k, ' ')
		if numbers[k[:i]+"→"+full] > 1 {
			delete(aliases, k)
		}
	}
	keyAliases := map[string]string{}
	for k, m := range keyVotes {
		if w := winner(m, 3, 0.85); w != "" {
			keyAliases[k] = w
		}
	}
	for i := range cur {
		for _, a := range cur[i].aliases {
			aliases[a] = cur[i].keys[0]
		}
	}
	// Names that identify a famous work in its composer's titles
	// ("Pictures at an Exhibition", "Raindrop"); a name two works share is
	// no help.
	phrases := map[string]map[string]string{} // composer → phrase → key
	for i := range cur {
		c := &cur[i]
		names := append(append([]string{}, c.nicknames...), c.searched...)
		// The name too, or its part after a colon ("The Seasons: January"),
		// unless it is a number or a key ("Prelude in E minor": the
		// library's own titles tell those apart better).
		n := c.name
		if i := strings.LastIndex(n, ": "); i >= 0 {
			n = n[i+2:]
		}
		if !reDigits.MatchString(n) && keySignature(fold(n)) == "" {
			names = append(names, n)
		}
		for _, n := range names {
			f := fold(n)
			if len(f) < 5 {
				continue
			}
			if phrases[c.composer] == nil {
				phrases[c.composer] = map[string]string{}
			}
			if k, ok := phrases[c.composer][f]; ok && k != c.keys[0] {
				phrases[c.composer][f] = "" // shared
				continue
			}
			phrases[c.composer][f] = c.keys[0]
		}
	}

	// Each piece's work.
	// A set's works by their key, from the famous works' names ("Piano
	// Sonata No. 13 in E-flat major", Op. 27 No. 1), when one alone has it.
	itemByKey := map[string]string{} // "beethoven|op27|eb major" → its key
	for i := range cur {
		full := cur[i].keys[0]
		d := strings.LastIndexByte(full, '.')
		if d <= strings.IndexByte(full, '|') {
			continue
		}
		if ks := keySignature(fold(cur[i].name)); ks != "" {
			k := full[:d] + "|" + ks
			if prev, ok := itemByKey[k]; ok && prev != full {
				itemByKey[k] = "" // two in that key
			} else if !ok {
				itemByKey[k] = full
			}
		}
	}
	pieceNode := make([]int, len(ps))
	refined := make([]bool, len(ps)) // a set's number made precise by its kind and number
	for i, c := range cks {
		pieceNode[i] = -1
		if r, ok := c.main(); ok {
			full := r.full()
			if r.sub == "" {
				for _, g := range c.genres {
					if a := aliases[r.composer+"|"+g]; strings.HasPrefix(a, full+".") {
						full, refined[i] = a, true
						break
					}
				}
				// "Sonata in E-flat major, Op. 27": the one in that key.
				if !refined[i] && !c.set && c.keysig != "" {
					if a := keyAliases[r.composer+"|"+c.genre+"|"+c.keysig]; strings.HasPrefix(a, full+".") {
						full, refined[i] = a, true
					} else if a := itemByKey[full+"|"+c.keysig]; a != "" {
						full, refined[i] = a, true
					}
				}
			}
			pieceNode[i] = node(full)
			continue
		}
		found := ""
		for _, comp := range c.parts {
			for _, g := range c.genres {
				if found = aliases[comp+"|"+g]; found != "" {
					break
				}
			}
			if found == "" && c.keysig != "" && c.genre != "" {
				found = keyAliases[comp+"|"+c.genre+"|"+c.keysig]
			}
			if found == "" {
				f, longest := ps[i].k().title, ""
				for ph, k := range phrases[comp] {
					if k != "" && (len(ph) > len(longest) || len(ph) == len(longest) && ph < longest) && wordIndex(f, ph) >= 0 {
						found, longest = k, ph
					}
				}
			}
			if found != "" {
				break
			}
		}
		if found != "" {
			pieceNode[i] = node(found)
		}
	}

	// What each work is called.
	type gather struct {
		names  map[string]int // name from a title's beginning → titles
		quotes map[string]int // folded nickname → titles
		quoteS map[string]string
		nodes  []int
	}
	gs := map[int]*gather{}
	for n := range parent {
		r := find(n)
		g := gs[r]
		if g == nil {
			g = &gather{names: map[string]int{}, quotes: map[string]int{}, quoteS: map[string]string{}}
			gs[r] = g
		}
		g.nodes = append(g.nodes, n)
	}
	used := map[int]bool{}
	for i, c := range cks {
		if pieceNode[i] < 0 {
			continue
		}
		r := find(pieceNode[i])
		used[r] = true
		g := gs[r]
		if m, ok := c.main(); ok && !refined[i] && !c.some {
			if name := tidyName(ps[i].Title[:m.end]); name != "" {
				g.names[name]++
			}
		}
		for _, q := range c.quotes {
			f := fold(q)
			g.quotes[f]++
			if _, ok := g.quoteS[f]; !ok {
				g.quoteS[f] = q
			}
		}
	}
	aliasOf := map[int][]string{} // work → its kind-and-number names
	for k, full := range aliases {
		if n, ok := nodes[full]; ok {
			_, g, _ := strings.Cut(k, "|")
			aliasOf[find(n)] = append(aliasOf[find(n)], g)
		}
	}
	// Sets whose pieces are works of their own ("24 Preludes, Op. 28" and
	// Op. 28 No. 15): a name in quotes in the set's titles is one piece's
	// ("Raindrop"), not the set's.
	hasItems := map[string]bool{}
	for full := range nodes {
		if i := strings.LastIndexByte(full, '.'); i > strings.IndexByte(full, '|') {
			hasItems[full[:i]] = true
		}
	}

	// Each work's id: its famous entry's main number, else its first
	// number (opus numbers first), so that it stays the same from one
	// change of the library to the next.
	idOf := map[int]string{}
	var roots []int
	for r := range used {
		g := gs[r]
		id := ""
		for _, n := range g.nodes {
			if cw := curOf[n]; cw != nil {
				if id == "" || !strings.HasPrefix(id, "*") || cw.keys[0] < id[1:] {
					id = "*" + cw.keys[0]
				}
			}
		}
		if id != "" {
			id = id[1:]
		} else {
			for _, n := range g.nodes {
				k := keyOf[n]
				comp, key, _ := strings.Cut(k, "|")
				if id == "" {
					id = k
					continue
				}
				ic, ik, _ := strings.Cut(id, "|")
				if keyOrder(key) < keyOrder(ik) || keyOrder(key) == keyOrder(ik) && comp < ic {
					id = k
				}
			}
		}
		idOf[r] = id
		roots = append(roots, r)
	}
	sort.Slice(roots, func(i, j int) bool { return idOf[roots[i]] < idOf[roots[j]] })

	wi := worksIndex{work: make([]int32, len(ps)), byID: map[string]int32{}}
	workOf := map[int]int32{}
	for _, r := range roots {
		g := gs[r]
		var c *curatedWork
		mainKey := ""
		for _, n := range g.nodes {
			if cw := curOf[n]; cw != nil && (c == nil || n == r) {
				c = cw
			}
		}
		w := Work{ID: idOf[r]}
		w.ComposerKey, _, _ = strings.Cut(w.ID, "|")
		setOnly := true
		for _, n := range g.nodes {
			if !hasItems[keyOf[n]] {
				setOnly = false
			}
			w.fulls = append(w.fulls, keyOf[n])
		}
		if setOnly {
			g.quotes = nil
			w.set = true
		}
		var keys []string
		for _, n := range g.nodes {
			_, key, _ := strings.Cut(keyOf[n], "|")
			if !strings.HasPrefix(key, "w:") {
				keys = append(keys, key)
			}
		}
		sort.Slice(keys, func(i, j int) bool { return keyOrder(keys[i]) < keyOrder(keys[j]) })
		if c != nil {
			_, mainKey, _ = strings.Cut(c.keys[0], "|")
			w.Name = c.name
			if !strings.HasPrefix(mainKey, "w:") {
				if d := refDisplay(mainKey); !strings.Contains(squash(w.Name), squash(d)) {
					w.Name += ", " + d
				}
			}
			w.Nicknames = append(w.Nicknames, c.nicknames...)
		} else {
			w.Name = bestName(g.names)
		}
		w.kinds = dedupe(append([]string{}, aliasOf[r]...))
		sort.Strings(w.kinds)
		if w.Name == "" && len(w.kinds) > 0 && len(keys) > 0 {
			// Known only from "Waltzes, Op.64: Waltz No.6": "Waltz No. 6, Op. 64 No. 1".
			i := strings.LastIndexByte(w.kinds[0], ' ')
			w.Name = titleCase(w.kinds[0][:i]) + " No. " + w.kinds[0][i+1:] + ", " + refDisplay(keys[0])
		}
		seen := map[string]bool{}
		for _, n := range w.Nicknames {
			seen[fold(n)] = true
		}
		type q struct {
			f string
			n int
		}
		var qs []q
		for f, n := range g.quotes {
			if !seen[f] {
				qs = append(qs, q{f, n})
			}
		}
		sort.Slice(qs, func(i, j int) bool {
			if qs[i].n != qs[j].n {
				return qs[i].n > qs[j].n
			}
			return qs[i].f < qs[j].f
		})
		var learnt []string // all, for search; shown when at least two titles agree
		for _, x := range qs {
			learnt = append(learnt, g.quoteS[x.f])
			if x.n >= 2 && len(w.Nicknames) < 4 {
				w.Nicknames = append(w.Nicknames, g.quoteS[x.f])
			}
		}
		// The nickname shown: the first the name does not already say
		// ("Goldberg" is in "Goldberg Variations").
		for i, n := range w.Nicknames {
			if !strings.Contains(squash(w.Name), squash(n)) {
				w.Nickname = n
				w.Nicknames = append(w.Nicknames[:i:i], w.Nicknames[i+1:]...)
				break
			}
		}
		text := []string{w.Name, w.Nickname}
		text = append(text, w.Nicknames...)
		text = append(text, learnt...)
		if c != nil {
			text = append(text, c.searched...)
		}
		for name := range g.names {
			text = append(text, name)
		}
		for _, k := range keys {
			w.Catalogue = append(w.Catalogue, refDisplay(k))
			text = append(text, refForms(k)...)
			w.refs = append(w.refs, k)
		}
		for _, a := range aliasOf[r] {
			// "sonata 14" → "sonata no. 14", "sonata no 14"
			if i := strings.LastIndexByte(a, ' '); i > 0 {
				text = append(text, a[:i]+" no. "+a[i+1:], a[:i]+" no "+a[i+1:])
			}
		}
		w.Catalogue = dedupe(w.Catalogue)
		w.text = fold(strings.Join(text, " · "))
		if w.Name == "" && w.Nickname == "" {
			continue
		}
		w.Kind = firstGenre(fold(w.Name))
		workOf[r] = int32(len(wi.works))
		wi.byID[w.ID] = int32(len(wi.works))
		wi.works = append(wi.works, w)
	}
	for i := range ps {
		wi.work[i] = -1
		if pieceNode[i] >= 0 {
			if w, ok := workOf[find(pieceNode[i])]; ok {
				wi.work[i] = w
			}
		}
	}
	// A set's pieces, in their order.
	itemsOf := map[string][]int32{} // "chopin|op28" → the works Op. 28 No. 1 …
	for i := range wi.works {
		for _, full := range wi.works[i].fulls {
			if d := strings.LastIndexByte(full, '.'); d > strings.IndexByte(full, '|') {
				itemsOf[full[:d]] = append(itemsOf[full[:d]], int32(i))
			}
		}
	}
	wi.items = map[int32][]int32{}
	for i := range wi.works {
		w := &wi.works[i]
		if !w.set {
			continue
		}
		var items []int32
		for _, full := range w.fulls {
			items = append(items, itemsOf[full]...)
		}
		slices.Sort(items)
		items = slices.Compact(items)
		sort.SliceStable(items, func(a, b int) bool {
			return natCompare(fold(firstOr(wi.works[items[a]].Catalogue, wi.works[items[a]].Name)),
				fold(firstOr(wi.works[items[b]].Catalogue, wi.works[items[b]].Name))) < 0
		})
		wi.items[int32(i)] = items
	}

	// Composers, with their spellings brought together, and each work's
	// composer as most of its pieces spell it.
	type spell struct {
		names         map[string]int
		pieces, works int
	}
	comps := map[string]*spell{}
	workSpell := make([]map[string]int, len(wi.works))
	for i, p := range ps {
		c := cks[i]
		if len(c.parts) == 0 || p.Hidden {
			continue
		}
		s := comps[c.parts[0]]
		if s == nil {
			s = &spell{names: map[string]int{}}
			comps[c.parts[0]] = s
		}
		s.pieces++
		if !strings.ContainsAny(p.Composer, "/&,") {
			s.names[p.Composer]++
		}
		if w := wi.work[i]; w >= 0 {
			wi.works[w].Pieces++
			if c.parts[0] == wi.works[w].ComposerKey {
				if workSpell[w] == nil {
					workSpell[w] = map[string]int{}
				}
				workSpell[w][p.Composer]++
			}
		}
	}
	best := func(m map[string]int) string {
		b, n := "", 0
		for k, c := range m {
			if c > n || c == n && k < b {
				b, n = k, c
			}
		}
		return b
	}
	for i := range wi.works {
		w := &wi.works[i]
		if w.Composer = best(workSpell[i]); w.Composer == "" {
			w.Composer = titleCase(w.ComposerKey)
		}
		if s := comps[w.ComposerKey]; s != nil {
			s.works++
		}
	}
	for k, s := range comps {
		name := best(s.names)
		if name == "" {
			name = titleCase(k)
		}
		wi.composers = append(wi.composers, Composer{Key: k, Name: name, Pieces: s.pieces, Works: s.works})
	}
	sort.Slice(wi.composers, func(i, j int) bool {
		a, b := wi.composers[i], wi.composers[j]
		if a.Pieces != b.Pieces {
			return a.Pieces > b.Pieces
		}
		return a.Key < b.Key
	})
	return wi
}

// winner is the full key most of m's votes go to, given at least min votes
// and a share of share. A set and its pieces ("op64" and "op64.1") count
// together, and the piece is named when the titles that say which agree:
// "Waltzes, Op.64: Waltz No.6" and "Waltz No. 6 in D-flat major, Op. 64
// No. 1" make Waltz No. 6 Op. 64 No. 1.
func winner(m map[string]int, min int, share float64) string {
	total := 0
	for _, n := range m {
		total += n
	}
	if total < min {
		return ""
	}
	related := func(a, b string) bool {
		return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
	}
	best, bestFam := "", -1
	for k := range m {
		fam := 0
		for k2, n := range m {
			if related(k, k2) {
				fam += n
			}
		}
		if fam > bestFam || fam == bestFam && (len(k) > len(best) || len(k) == len(best) && k < best) {
			best, bestFam = k, fam
		}
	}
	if float64(bestFam) < share*float64(total) {
		return ""
	}
	if !strings.Contains(best[strings.IndexByte(best, '|')+1:], ".") {
		// A set: one of its pieces, if the titles naming one agree.
		child, first, second := "", 0, 0
		for k, n := range m {
			if strings.HasPrefix(k, best+".") {
				if n > first || n == first && k < child {
					second = first
					child, first = k, n
				} else if n > second {
					second = n
				}
			}
		}
		if child != "" && first >= 2 && first >= 2*second {
			return child
		}
	}
	return best
}

// keyOrder sorts catalogue keys: opus numbers first, Mozart's newer Köchel
// numbers after the older.
func keyOrder(k string) string {
	switch {
	case strings.HasPrefix(k, "op"):
		return "0" + k
	case strings.HasPrefix(k, "k") && !strings.HasPrefix(k, "kk"):
		num, _, _ := strings.Cut(k[1:], ".")
		if isK6(num) {
			return "2" + k
		}
		return "1" + k
	}
	return "3" + k
}

// bestName is the name most titles begin with, preferring one that says
// what the work is ("Piano Sonata No. 14 in C sharp minor, Op. 27 No. 2")
// to a bare number ("Op. 27 No. 2").
func bestName(names map[string]int) string {
	best, bestScore := "", -1
	for n, c := range names {
		s := c * 4
		if words := len(strings.Fields(n)); words >= 4 {
			s += 2 + min(words, 10)
		}
		if s > bestScore || s == bestScore && n < best {
			best, bestScore = n, s
		}
	}
	return best
}

func squash(s string) string {
	var b strings.Builder
	for _, r := range fold(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func dedupe(ss []string) []string {
	seen := map[string]bool{}
	out := ss[:0]
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// inSet is the work id when work wn is a set holding it, else nil.
func (wi *worksIndex) inSet(id string, wn int32) *Work {
	if wn < 0 {
		return nil
	}
	for _, it := range wi.items[wn] {
		if wi.works[it].ID == id {
			return &wi.works[it]
		}
	}
	return nil
}

func (pq *parsedQuery) empty() bool {
	return len(pq.refs) == 0 && len(pq.kinds) == 0 && len(pq.words) == 0
}

// WorkPage is a work with the sets it belongs to and, for a set, its works.
type WorkPage struct {
	Work
	PartOf []Work `json:"part_of"` // sets recorded whole that hold it ("24 Preludes, Op. 28")
	Items  []Work `json:"items"`   // for a set, its works, in order
}

// GetWork returns the work with this id.
func (l *Library) GetWork(id string) (WorkPage, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	wi := &l.listIndex().works
	n, ok := wi.byID[id]
	if !ok {
		return WorkPage{}, ErrNotFound
	}
	page := WorkPage{Work: wi.works[n], PartOf: []Work{}, Items: []Work{}}
	for _, it := range wi.items[n] {
		page.Items = append(page.Items, wi.works[it])
	}
	for s, items := range wi.items {
		if slices.Contains(items, n) {
			page.PartOf = append(page.PartOf, wi.works[s])
		}
	}
	sort.Slice(page.PartOf, func(i, j int) bool { return page.PartOf[i].ID < page.PartOf[j].ID })
	return page, nil
}

// Composers lists the library's composers, the most pieces first.
func (l *Library) Composers() []Composer {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return slices.Clone(l.listIndex().works.composers)
}

// Works lists works: a composer's (by Composer.Key), in the order of
// their kinds and numbers; or those a search names (q), the most
// recorded first; at most limit (0: all).
func (l *Library) Works(composerKey, q string, limit int) []Work {
	l.mu.RLock()
	defer l.mu.RUnlock()
	wi := &l.listIndex().works
	pq := parseQuery(q)
	var out []Work
	for i := range wi.works {
		w := &wi.works[i]
		if w.Pieces == 0 || composerKey != "" && w.ComposerKey != composerKey {
			continue
		}
		if !pq.empty() && !pq.matchesWork(w) {
			continue
		}
		out = append(out, *w)
	}
	if composerKey != "" && pq.empty() {
		sort.SliceStable(out, func(i, j int) bool {
			if c := natCompare(fold(firstOr(out[i].Catalogue, "~"+out[i].Name)), fold(firstOr(out[j].Catalogue, "~"+out[j].Name))); c != 0 {
				return c < 0
			}
			return out[i].Name < out[j].Name
		})
	} else {
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Pieces != out[j].Pieces {
				return out[i].Pieces > out[j].Pieces
			}
			return out[i].ID < out[j].ID
		})
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []Work{}
	}
	return out
}

// matchesWork says whether a work answers a search by itself: its
// numbers, and every word among its names or its composer's.
// picks counts the parts of a search that a work in a set answers and the
// set's own names do not ("raindrop": Op. 28's No. 15).
func (pq *parsedQuery) picks(set, item *Work) int {
	n := 0
	for _, kind := range pq.kinds {
		if slices.Contains(item.kinds, kind) && !slices.Contains(set.kinds, kind) {
			n++
		}
	}
	for _, x := range pq.words {
		if strings.Contains(item.text, x) && !strings.Contains(set.text, x) {
			n++
		}
	}
	return n
}

func (pq *parsedQuery) matchesWork(w *Work) bool {
	if len(pq.refs) > 0 && !w.hasRefs(pq.refs) {
		return false
	}
	for _, kind := range pq.kinds {
		if !slices.Contains(w.kinds, kind) {
			return false
		}
	}
	comp := fold(w.Composer)
	for _, x := range pq.words {
		if !strings.Contains(w.text, x) && !strings.Contains(comp, x) {
			return false
		}
	}
	return true
}

func firstOr(ss []string, or string) string {
	if len(ss) > 0 {
		return ss[0]
	}
	return or
}

func titleCase(s string) string {
	f := strings.Fields(s)
	for i, w := range f {
		if w != "and" && w != "of" && w != "" {
			f[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(f, " ")
}

// parsedQuery is a search: the catalogue numbers in it ("op27.2"), the
// numbers among a kind ("sonata 14"), and the other words, folded.
type parsedQuery struct {
	refs, kinds, words []string
}

func parseQuery(q string) parsedQuery {
	refs, rest := queryRefs(q)
	f := fold(rest)
	var pq parsedQuery
	pq.refs = refs
	at := 0
	var b strings.Builder
	for _, s := range genreSpans(f) {
		pq.kinds = append(pq.kinds, s.kind)
		b.WriteString(f[at:s.start])
		b.WriteByte(' ')
		at = s.end
	}
	b.WriteString(f[at:])
	pq.words = strings.Fields(b.String())
	return pq
}

// matches says whether a piece (its keys k, its work w or nil) answers the
// search: the catalogue numbers and kind numbers its work's (or, for a
// kind number, its own title's), every other word in its text or among
// its work's names.
func (pq *parsedQuery) matches(k *pieceKeys, w *Work) bool {
	if len(pq.refs) > 0 && (w == nil || !w.hasRefs(pq.refs)) {
		return false
	}
	for _, kind := range pq.kinds {
		if !slices.Contains(k.cat.genres, kind) && (w == nil || !slices.Contains(w.kinds, kind)) {
			return false
		}
	}
	for _, x := range pq.words {
		if !strings.Contains(k.text, x) && (w == nil || !strings.Contains(w.text, x)) {
			return false
		}
	}
	return true
}

// queryRefs takes the catalogue numbers out of a search ("mozart k 331"):
// the keys, and the rest of the words.
func queryRefs(q string) ([]string, string) {
	refs := catRefs(q, nil, true)
	if len(refs) == 0 {
		return nil, q
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].start < refs[j].start })
	var rest strings.Builder
	at := 0
	var keys []string
	for _, r := range refs {
		if r.start < at {
			continue // a Köchel pair, or a number read twice
		}
		rest.WriteString(q[at:r.start])
		rest.WriteByte(' ')
		at = r.end
		keys = append(keys, r.key())
	}
	rest.WriteString(q[at:])
	return keys, rest.String()
}

// hasRefs says whether a work answers every catalogue number searched for:
// "op27" answers op27, op27.1 and op27.2.
func (w *Work) hasRefs(want []string) bool {
	for _, q := range want {
		ok := false
		for _, r := range w.refs {
			if r == q || strings.HasPrefix(r, q+".") {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
