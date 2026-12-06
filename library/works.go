package library

import (
	_ "embed"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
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
	Name      string   `json:"name"`                // "Piano Sonata No. 14 in C-sharp minor, Op. 27 No. 2"
	Nickname  string   `json:"nickname,omitempty"`  // "Moonlight"
	Nicknames []string `json:"nicknames,omitempty"` // every other name it goes by
	Catalogue []string `json:"catalogue,omitempty"` // "Op. 27 No. 2", "K. 300i"
	text      string   // its names and numbers, folded, for search
	refs      []string // its catalogue keys ("op27.2"), for a number searched
	kinds     []string // its numbers among its kind ("sonata 14"), for "Sonata No. 14" searched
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
	return c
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
	work  []int32
	works []Work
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
		if m, ok := c.main(); ok && !refined[i] {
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

	wi := worksIndex{work: make([]int32, len(ps))}
	workOf := map[int]int32{}
	for r := range used {
		g := gs[r]
		var c *curatedWork
		mainKey := ""
		for _, n := range g.nodes {
			if cw := curOf[n]; cw != nil && (c == nil || n == r) {
				c = cw
			}
		}
		w := Work{}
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
		workOf[r] = int32(len(wi.works))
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
