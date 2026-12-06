package library

import (
	"regexp"
	"strconv"
	"strings"
)

// Catalogue numbers in titles (the owner, 2026-12-06: search must find the
// "Moonlight Sonata" and the "Raindrop Prelude", and cross-reference the
// opus numbers, Köchel numbers and the other catalogues). Titles come from
// many sources, each writing them its own way: "Op.27 No.2", "Op. 27, No.
// 2", "OP27NO2", "K. 331 (300i)", "BWV 988", "D.899", "S.244/2",
// "Hob.XVI:52". catRefs reads them; works.go groups the library's pieces
// into works with them.

// catRef is one catalogue number in a title.
type catRef struct {
	sys      string // op, k, bwv, d, s, hob, l, woo, hwv, th, m, sz
	num      string // "27", "81a", "300i"; for Hob. "16:52"
	sub      string // "2" in "Op. 27 No. 2"; "" for none
	start    int    // where it starts in the title (bytes)
	end      int    // where it ends, for the work's name
	composer string // whose catalogue (folded surname)
}

// key is the ref without its composer: "op27.2".
func (r catRef) key() string {
	if r.sub != "" {
		return r.sys + r.num + "." + r.sub
	}
	return r.sys + r.num
}

// full is the ref with its composer: "beethoven|op27.2".
func (r catRef) full() string { return r.composer + "|" + r.key() }

var sysNames = map[string]string{
	"op": "Op.", "k": "K.", "bwv": "BWV", "d": "D.", "s": "S.", "hob": "Hob.", "l": "L.",
	"woo": "WoO", "hwv": "HWV", "th": "TH", "m": "M.", "sz": "Sz.",
}

// refDisplay writes a ref key ("op27.2", "hob16:52") as people do ("Op. 27
// No. 2", "Hob. XVI:52").
func refDisplay(key string) string {
	sys := ""
	for i := 0; i < len(key); i++ {
		if isDigit(key[i]) {
			sys = key[:i]
			key = key[i:]
			break
		}
	}
	name, ok := sysNames[sys]
	if !ok {
		return key
	}
	num, sub, _ := strings.Cut(key, ".")
	if sys == "hob" {
		g, n, _ := strings.Cut(num, ":")
		gi, _ := strconv.Atoi(g)
		num = roman(gi) + ":" + n
	}
	s := name + " " + num
	if sub != "" {
		s += " No. " + sub
	}
	return s
}

// refForms are the ways a ref key may be searched for as plain words, beside
// its display: "op 27 no 2", "op27no2", "opus 27 no 2".
func refForms(key string) []string {
	d := fold(refDisplay(key))
	plain := strings.NewReplacer(". ", " ", ".", "").Replace(d)
	out := []string{d, plain, strings.ReplaceAll(plain, " ", "")}
	if strings.HasPrefix(plain, "op ") {
		out = append(out, "opus "+plain[3:])
	}
	if strings.HasPrefix(plain, "k ") {
		out = append(out, "kv "+plain[2:], "kv"+strings.ReplaceAll(plain[2:], " ", ""))
	}
	return out
}

var romans = []struct {
	v int
	s string
}{{50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}

func roman(n int) string {
	var b strings.Builder
	for _, r := range romans {
		for n >= r.v {
			b.WriteString(r.s)
			n -= r.v
		}
	}
	return b.String()
}

func fromRoman(s string) int {
	vals := map[byte]int{'i': 1, 'v': 5, 'x': 10, 'l': 50}
	n := 0
	for i := 0; i < len(s); i++ {
		v := vals[s[i]]
		if i+1 < len(s) && vals[s[i+1]] > v {
			n -= v
		} else {
			n += v
		}
	}
	return n
}

var (
	// The catalogues with a name of their own, in any case.
	reOp  = regexp.MustCompile(`(?i)\bop(?:us)?\.?\s*(\d{1,3})([a-c])?\b`)
	reK   = regexp.MustCompile(`(?i)\bk(?:v|k)?\.?\s*(\d{1,3})([a-z])?\b`)
	reBWV = regexp.MustCompile(`(?i)\bbwv\.?\s*(\d{1,4})([a-z])?\b`)
	reHob = regexp.MustCompile(`(?i)\bhob\.?\s*([ivxl]{1,6})[a-z]?\s*[:/.,]?\s*(?:no\.?\s*)?(\d{1,3})\b`)
	reWoO = regexp.MustCompile(`(?i)\bwoo\.?\s*(\d{1,3})\b`)
	reHWV = regexp.MustCompile(`(?i)\bhwv\.?\s*(\d{1,3})\b`)
	reSz  = regexp.MustCompile(`(?i)\bsz\.?\s*(\d{1,3})\b`)
	// One or two capital letters: only for their composer, and only as
	// capitals in a title ("S. 244", "D.899", "L 123", "M. 19", "TH 135").
	reLetter = regexp.MustCompile(`(?:^|[\s(,;\[])(S|LW|D|L|M|TH)\.?\s?(\d{1,3})\b`)
	// In a search, any case ("d 899", "s244").
	reLetterQ = regexp.MustCompile(`(?i)(?:^|[\s(,;\[])(s|lw|d|l|m|th)\.?\s?(\d{1,3})\b`)

	// What may follow a number: its number within the set ("No. 2", "/2"),
	// a set's item after a colon ("Mazurkas, Op.17: 4."), Mozart's newer
	// Köchel number ("(300i)"), or a range ("BWV 870-893": a collection).
	reNo     = regexp.MustCompile(`(?i)^\s*(?:[,:]\s*)?(?:no|nr|n°|#|number)\.?\s*(\d{1,3})\b`)
	reSlash  = regexp.MustCompile(`^\s*/\s*(\d{1,3})\b`)
	reItem   = regexp.MustCompile(`^\s*:\s*(\d{1,2})\.\s`)
	reK6     = regexp.MustCompile(`(?i)^\s*(?:\(\s*|/\s*)(?:kv?\.?\s*)?(\d{2,3}[a-z])\b`)
	reRange  = regexp.MustCompile(`^\s*[-–]\s*\d`)
	reDigits = regexp.MustCompile(`\d`)
)

// A set of pieces, whose item after a colon is its number in the set
// ("Kinderszenen, Op.15: 7. Träumerei" is Op. 15 No. 7); in a sonata or a
// suite it is a movement ("Op.58: 3. Largo").
var setWords = []string{"preludes", "etudes", "studies", "nocturnes", "mazurkas", "waltzes", "valses", "impromptus",
	"polonaises", "ecossaises", "bagatelles", "intermezzi", "klavierstucke", "fantasiestucke", "moments musicaux",
	"lyric pieces", "songs without words", "lieder ohne worte", "kinderszenen", "waldszenen", "consolations",
	"rhapsodies", "novelletten", "morceaux", "pieces", "romances", "album for the young", "the seasons",
	"children's corner", "kreisleriana", "davidsbundlertanze", "papillons", "hungarian dances", "dances",
	"scenes", "etudes-tableaux", "etudes tableaux", "visions fugitives", "humoresques", "inventions", "sinfonias",
	"suite bergamasque", "estampes", "images", "pour le piano", "gaspard de la nuit", "miroirs", "goyescas", "iberia",
	"annees de pelerinage", "harmonies poetiques", "liebestraume", "nachtstucke", "bunte blatter", "valses nobles",
	"le tombeau de couperin", "pictures at an exhibition", "romeo and juliet", "grandes etudes", "transcendental"}

var movementWords = []string{"sonata", "sonatina", "suite", "partita", "concerto", "symphony", "variations", "fantasy", "fantasie", "fantasia"}

// isSet says whether the title before a catalogue number names a set.
func isSet(before string) bool {
	f := fold(before)
	for _, w := range setWords {
		if strings.Contains(f, w) {
			return true
		}
	}
	for _, w := range movementWords {
		if strings.Contains(f, w) {
			return false
		}
	}
	f = strings.TrimSpace(f)
	return len(f) > 2 && isDigit(f[0]) && strings.Contains(f, " ") // "24 Preludes"
}

// composerParts are a piece's composers, folded surnames ("Bach-Busoni" →
// bach, busoni; "Schubert / Liszt" → schubert, liszt), with spellings
// brought together.
func composerParts(c string) []string {
	f := fold(c)
	var out []string
	for _, p := range strings.FieldsFunc(f, func(r rune) bool { return r == '-' || r == '/' || r == '&' || r == ',' || r == ';' }) {
		p = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p), " and"))
		if i := strings.LastIndexByte(p, ' '); i >= 0 {
			p = p[i+1:] // "Frédéric Chopin" → chopin
		}
		if a, ok := composerAlias[p]; ok {
			p = a
		}
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

var composerAlias = map[string]string{
	"rachmaninov": "rachmaninoff", "rakhmaninov": "rachmaninoff", "rachmaninow": "rachmaninoff",
	"tchaikowsky": "tchaikovsky", "tschaikowsky": "tchaikovsky", "chaikovsky": "tchaikovsky",
	"skryabin": "scriabin", "scrjabin": "scriabin", "prokofieff": "prokofiev", "prokofjew": "prokofiev",
	"moussorgsky": "mussorgsky", "musorgsky": "mussorgsky", "haendel": "handel", "schostakowitsch": "shostakovich",
}

func hasComposer(parts []string, c string) bool {
	for _, p := range parts {
		if p == c {
			return true
		}
	}
	return false
}

// refOwner is whose catalogue sys is for a piece by these composers, or ""
// when the ref cannot be theirs (a "D. 960" in a title not by Schubert).
func refOwner(sys string, parts []string) string {
	only := func(c string) string {
		if hasComposer(parts, c) {
			return c
		}
		return ""
	}
	switch sys {
	case "bwv":
		return "bach"
	case "hob":
		return "haydn"
	case "hwv":
		return "handel"
	case "sz":
		return "bartok"
	case "d":
		return only("schubert")
	case "s", "lw":
		return only("liszt")
	case "th":
		return only("tchaikovsky")
	case "m":
		return only("ravel")
	case "l":
		if hasComposer(parts, "scarlatti") {
			return "scarlatti"
		}
		return only("debussy")
	case "k":
		if hasComposer(parts, "scarlatti") {
			return "scarlatti"
		}
		return "mozart"
	case "woo":
		if hasComposer(parts, "brahms") {
			return "brahms"
		}
		return "beethoven"
	}
	if len(parts) == 0 {
		return ""
	}
	return parts[0] // opus numbers: the first composer's
}

// catRefs reads the catalogue numbers in a title by these composers. A
// query (query true) is read in any case and for any composer.
func catRefs(title string, parts []string, query bool) []catRef {
	if !reDigits.MatchString(title) {
		return nil
	}
	var out []catRef
	add := func(sys, num string, start, end int) {
		rest := title[end:]
		if reRange.MatchString(rest) {
			return // "BWV 846-869": a whole collection
		}
		r := catRef{sys: sys, num: strings.TrimLeft(num, "0"), start: start, end: end}
		if r.num == "" {
			return
		}
		if m := reNo.FindStringSubmatchIndex(rest); m != nil {
			r.sub, r.end = strings.TrimLeft(rest[m[2]:m[3]], "0"), end+m[1]
		} else if m := reSlash.FindStringSubmatchIndex(rest); m != nil && sys != "k" {
			r.sub, r.end = strings.TrimLeft(rest[m[2]:m[3]], "0"), end+m[1]
		} else if m := reItem.FindStringSubmatchIndex(rest); m != nil && isSet(title[:start]) {
			r.sub, r.end = strings.TrimLeft(rest[m[2]:m[3]], "0"), end+m[1]-1
		}
		if !query {
			if r.composer = refOwner(sys, parts); r.composer == "" {
				return
			}
		}
		out = append(out, r)
		if sys == "k" { // "K. 331 (300i)": the newer Köchel number too
			if m := reK6.FindStringSubmatchIndex(rest); m != nil {
				k6 := r
				k6.num, k6.sub = strings.ToLower(rest[m[2]:m[3]]), ""
				out = append(out, k6)
			}
		}
	}
	for _, m := range reOp.FindAllStringSubmatchIndex(title, -1) {
		num := title[m[2]:m[3]]
		if m[4] >= 0 {
			num += strings.ToLower(title[m[4]:m[5]])
		}
		add("op", num, m[0], m[1])
	}
	for _, m := range reK.FindAllStringSubmatchIndex(title, -1) {
		num := title[m[2]:m[3]]
		if m[4] >= 0 {
			num += strings.ToLower(title[m[4]:m[5]])
		}
		add("k", num, m[0], m[1])
	}
	for _, m := range reBWV.FindAllStringSubmatchIndex(title, -1) {
		num := title[m[2]:m[3]]
		if m[4] >= 0 {
			num += strings.ToLower(title[m[4]:m[5]])
		}
		add("bwv", num, m[0], m[1])
	}
	for _, m := range reHob.FindAllStringSubmatchIndex(title, -1) {
		g := fromRoman(strings.ToLower(title[m[2]:m[3]]))
		if g == 0 {
			continue
		}
		add("hob", strconv.Itoa(g)+":"+strings.TrimLeft(title[m[4]:m[5]], "0"), m[0], m[1])
	}
	for _, x := range []struct {
		re  *regexp.Regexp
		sys string
	}{{reWoO, "woo"}, {reHWV, "hwv"}, {reSz, "sz"}} {
		for _, m := range x.re.FindAllStringSubmatchIndex(title, -1) {
			add(x.sys, title[m[2]:m[3]], m[0], m[1])
		}
	}
	re := reLetter
	if query {
		re = reLetterQ
	}
	for _, m := range re.FindAllStringSubmatchIndex(title, -1) {
		sys := strings.ToLower(title[m[2]:m[3]])
		if sys == "lw" {
			sys = "s"
		}
		add(sys, title[m[4]:m[5]], m[2], m[1])
	}
	// Two catalogues side by side share the number in the set: "Op.142,
	// D.935: No.1" is Op. 142 No. 1 too; "Op. 142 No. 1 (D. 935)", D. 935
	// No. 1.
	for i := range out {
		for j := range out {
			a, b := &out[i], &out[j]
			if i == j || a.sys == b.sys || a.sub != "" || b.sub == "" || a.sys == "k" && isK6(a.num) {
				continue
			}
			lo, hi := a.end, b.start
			if b.end <= a.start {
				lo, hi = b.end, a.start
			}
			if lo <= hi && strings.Trim(title[lo:hi], " ,;:/()[]") == "" {
				a.sub = b.sub
			}
		}
	}
	return out
}

// Kinds of piece, for "Sonata No. 14" and "Prelude in D-flat major": a
// work's number or key within its composer's works of that kind. Longer
// names first; each maps to the kind it counts in.
var genreNames = func() [][2]string {
	var out [][2]string
	for _, g := range strings.Split(`rhapsodie hongroise|hungarian rhapsody
ungarische rhapsodie|hungarian rhapsody
prelude and fugue|prelude and fugue
english suite|english suite
french suite|french suite
hungarian rhapsody|hungarian rhapsody
hungarian dance|hungarian dance
transcendental etude|transcendental etude
transcendental study|transcendental etude
concert etude|concert etude
paganini etude|paganini etude
mephisto waltz|mephisto waltz
moment musical|moment musical
song without words|song without words
lyric piece|lyric piece
etude-tableau|etude-tableau
etude tableau|etude-tableau
two-part invention|invention
three-part invention|sinfonia
sonata|sonata
klaviersonate|sonata
sonate|sonata
sonatina|sonatina
sonatine|sonatina
walzer|waltz
rhapsodie|rhapsody
fantaisie|fantasy
romanze|romance
ballade|ballade
ballad|ballade
scherzo|scherzo
nocturne|nocturne
polonaise|polonaise
impromptu|impromptu
waltz|waltz
valse|waltz
mazurka|mazurka
etude|etude
study|etude
prelude|prelude
rhapsody|rhapsody
partita|partita
invention|invention
sinfonia|sinfonia
intermezzo|intermezzo
consolation|consolation
liebestraum|liebestraum
novelette|novelette
arabesque|arabesque
gymnopedie|gymnopedie
gnossienne|gnossienne
humoresque|humoresque
bagatelle|bagatelle
rondo|rondo
fantasy|fantasy
fantasia|fantasy
fantasie|fantasy
concerto|concerto
toccata|toccata
caprice|caprice
capriccio|caprice
romance|romance
fugue|fugue
suite|suite`, "\n") {
		a, b, _ := strings.Cut(g, "|")
		out = append(out, [2]string{a, b})
	}
	return out
}()

var reGenreNo = regexp.MustCompile(`\b([a-z][a-z'-]*(?:\s+[a-z][a-z'-]*){0,2})\s+no\.?\s*(\d{1,3})\b`)

// genreSpan is a "kind number" in a folded text, and where it lies.
type genreSpan struct {
	kind       string // "sonata 14"
	start, end int
}

// genreSpans finds "Piano Sonata No.14" ("sonata 14") in a folded text, but
// not the "No. 2" of "Op. 27 No. 2".
func genreSpans(f string) []genreSpan {
	var out []genreSpan
	for _, m := range reGenreNo.FindAllStringSubmatchIndex(f, -1) {
		words := f[m[2]:m[3]]
		for _, g := range genreNames {
			w := strings.TrimSuffix(words, "s") // "Preludes No. 2"
			if strings.HasSuffix(w, g[0]) && (len(w) == len(g[0]) || w[len(w)-len(g[0])-1] == ' ') {
				out = append(out, genreSpan{g[1] + " " + strings.TrimLeft(f[m[4]:m[5]], "0"), m[2] + len(w) - len(g[0]), m[1]})
				break
			}
		}
	}
	return out
}

// genreNumbers are a folded title's "kind number" pairs ("sonata 14").
func genreNumbers(f string) []string {
	var out []string
	for _, s := range genreSpans(f) {
		out = append(out, s.kind)
	}
	return out
}

// firstGenre is the first kind of piece a folded title names, or "".
func firstGenre(f string) string {
	best, at := "", len(f)+1
	for _, g := range genreNames {
		if i := wordIndex(f, g[0]); i >= 0 && (i < at || i == at && len(g[1]) > len(best)) {
			best, at = g[1], i
		}
	}
	return best
}

// wordIndex is where w starts in s as a whole word (or with a plural s), or -1.
func wordIndex(s, w string) int {
	from := 0
	for {
		i := strings.Index(s[from:], w)
		if i < 0 {
			return -1
		}
		i += from
		end := i + len(w)
		if end < len(s) && s[end] == 's' {
			end++
		}
		if (i == 0 || !isWordByte(s[i-1])) && (end == len(s) || !isWordByte(s[end])) {
			return i
		}
		from = i + 1
	}
}

func isWordByte(c byte) bool { return 'a' <= c && c <= 'z' || isDigit(c) || c >= 0x80 }

var reKeySig = regexp.MustCompile(`(?:\bin\s+|,\s*|\(\s*)([a-g])(?:\s*[- ]?\s*(sharp|flat|#|♯|♭)|(b))?\s*[- ]?\s*(major|minor|maj|min|dur|moll)\b`)

// keySignature is a folded title's key ("db major", "c# minor"), or "".
func keySignature(f string) string {
	m := reKeySig.FindStringSubmatch(f)
	if m == nil {
		return ""
	}
	k := m[1]
	switch {
	case m[2] == "sharp" || m[2] == "#" || m[2] == "♯":
		k += "#"
	case m[2] == "flat" || m[2] == "♭" || m[3] == "b":
		k += "b"
	}
	if strings.HasPrefix(m[4], "maj") || m[4] == "dur" {
		return k + " major"
	}
	return k + " minor"
}

var reQuoted = regexp.MustCompile(`["“”«»„]([^"“”«»„]{3,40})["“”«»]|(?:^|[\s(])['‘]([^'‘’]{3,40})['’](?:$|[\s),:;.!])`)

// quotedNames are the names a title gives in quotes, as nicknames are
// written: Op.27 No.2 ("Moonlight").
func quotedNames(title string) []string {
	var out []string
	for _, m := range reQuoted.FindAllStringSubmatch(title, -1) {
		s := m[1]
		if s == "" {
			s = m[2]
		}
		s = strings.TrimSpace(s)
		if s == "" || reDigits.MatchString(s) || !strings.ContainsFunc(s, func(r rune) bool { return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r > 0x7f }) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// reCatDots puts a space after a catalogue's dot: "Op.27 No.2" → "Op. 27 No. 2".
var reCatDots = regexp.MustCompile(`\b(Op|No|K|BWV|D|S|L|M|Hob|Nr)\.(\S)`)

// reSetItem is a set's item at a name's end: "Op. 119: 2." or "Op. 33: No.
// 5" (not "Hob. XVI:24").
var reSetItem = regexp.MustCompile(`(\d[a-z]?):\s*(?:No\.\s*)?(\d+)\.?$`)

// tidyName is a title's beginning as a work's name: catalogue dots spaced,
// a set's item as "No. 2", no trailing commas, colons or open brackets, and
// a bracket left open closed.
func tidyName(s string) string {
	s = reCatDots.ReplaceAllString(s, "$1. $2")
	s = strings.Join(strings.Fields(s), " ")
	s = reSetItem.ReplaceAllString(s, "$1 No. $2")
	s = strings.TrimRight(s, " ,:;-–—(\"“'")
	if strings.Count(s, "(") > strings.Count(s, ")") {
		s += ")"
	}
	return s
}
