package library

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func refKeys(rs []catRef) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.full())
	}
	return out
}

func TestCatRefs(t *testing.T) {
	for _, c := range []struct {
		composer, title string
		want            []string
	}{
		{"Beethoven", `Piano Sonata No.14 in C sharp minor, Op.27 No.2 ("Moonlight"): 1. Adagio`, []string{"beethoven|op27.2"}},
		{"Beethoven", "Op. 27 No. 2, Movement 1", []string{"beethoven|op27.2"}},
		{"Beethoven", "Sonata No. 26 in E-Flat Major, Op. 81a, \"Les Adiex\"", []string{"beethoven|op81a"}},
		{"Chopin", "24 Préludes, Op.28: No.15 in D flat major", []string{"chopin|op28.15"}},
		{"Chopin", "Mazurkas, Op.17: 4. Lento, ma non troppo (A minor)", []string{"chopin|op17.4"}},
		{"Chopin", "Piano Sonata No.3 in B minor, Op.58: 3. Largo", []string{"chopin|op58"}},
		{"Chopin", "Etude in C Sharp Minor, Op. 25, No. 7", []string{"chopin|op25.7"}},
		{"Chopin", "Pr Op. 28 No. 03", []string{"chopin|op28.3"}},
		{"Schubert", "4 Impromptus Op.142, D.935: No.1 in F minor", []string{"schubert|op142.1", "schubert|d935.1"}},
		{"Schubert", "Son. in Bb D.960", []string{"schubert|d960"}},
		{"Mozart", "Piano Sonata No. 11 in A major, K. 331 (300i)", []string{"mozart|k331", "mozart|k300i"}},
		{"Mozart", "Sonata No. 7 in C Major, K.309 - Second Movement", []string{"mozart|k309"}},
		{"Scarlatti", "Keyboard Sonata in G major, K.63", []string{"scarlatti|k63"}},
		{"Bach", "The Well-Tempered Clavier, Book II, BWV 870-893: No.2 in C minor, BWV 871: Fugue", []string{"bach|bwv871"}},
		{"Bach-Busoni", "Chaconne in D Minor, BWV 1004", []string{"bach|bwv1004"}},
		{"Haydn", "Sonata in D Major, Hob. XVI/42, First Movement", []string{"haydn|hob16:42"}},
		{"Liszt", "Hungarian Rhapsody No. 2, S.244/2", []string{"liszt|s244.2"}},
		{"Debussy", "Préludes, Book 2, L.123: 4. Les fées sont d'exquises danseuses", []string{"debussy|l123.4"}},
		{"Tchaikovsky", "The Seasons, Op. 37a, TH 135: No. 11 in E Major, November", []string{"tchaikovsky|op37a.11", "tchaikovsky|th135.11"}},
		{"Mozart", "Rondo in D 3/4", nil}, // D is Schubert's
		{"Beethoven", "Sonata in C, Op. 2 No. 3 in C major", []string{"beethoven|op2.3"}},
		{"Brahms", "Hungarian Dance No. 5, WoO 1 No. 5", []string{"brahms|woo1.5"}},
		{"", "Op. 27 No. 2", nil}, // whose?
	} {
		if got := refKeys(catRefs(c.title, composerParts(c.composer), false)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: %v, want %v", c.composer, c.title, got, c.want)
		}
	}
	keys, rest := queryRefs("beethoven op 27 no 2 moonlight")
	if !reflect.DeepEqual(keys, []string{"op27.2"}) || strings.Join(strings.Fields(rest), " ") != "beethoven moonlight" {
		t.Errorf("query: %v %q", keys, rest)
	}
	for q, want := range map[string]string{"K331": "k331", "kv 300i": "k300i", "d 899": "d899", "BWV988": "bwv988", "hob xvi:52": "hob16:52", "s.244/2": "s244.2"} {
		if keys, _ := queryRefs(q); len(keys) != 1 || keys[0] != want {
			t.Errorf("query %q: %v, want %s", q, keys, want)
		}
	}
	if g := genreNumbers(fold("Piano Sonata No.14 in C sharp minor, Op.27 No.2")); !reflect.DeepEqual(g, []string{"sonata 14"}) {
		t.Errorf("genres: %v", g)
	}
	if g := genreNumbers(fold("Etude Op. 10 No. 3")); g != nil {
		t.Errorf("an opus's number is no étude number: %v", g)
	}
	if k := keySignature(fold("Prelude in C-sharp Minor")); k != "c# minor" {
		t.Errorf("key: %q", k)
	}
	if k := keySignature(fold("Son. in Bb major")); k != "bb major" {
		t.Errorf("key: %q", k)
	}
	if d := refDisplay("hob16:52"); d != "Hob. XVI:52" {
		t.Errorf("display: %q", d)
	}
}

// piecesFor makes prepared pieces from composer and title pairs.
func piecesFor(pairs ...string) []*Piece {
	var ps []*Piece
	for i := 0; i+1 < len(pairs); i += 2 {
		p := &Piece{ID: fmt.Sprint("p", i/2), Composer: pairs[i], Title: pairs[i+1]}
		p.prepare()
		ps = append(ps, p)
	}
	return ps
}

// search is makeList's match, for a test.
func search(ps []*Piece, wi worksIndex, q string) []string {
	pq := parseQuery(q)
	var out []string
	for i, p := range ps {
		var w *Work
		if wi.work[i] >= 0 {
			w = &wi.works[wi.work[i]]
		}
		if pq.matches(p.k(), w) {
			out = append(out, p.ID)
		}
	}
	return out
}

func TestWorksLearn(t *testing.T) {
	ps := piecesFor(
		"Beethoven", `Piano Sonata No.14 in C sharp minor, Op.27 No.2 ("Moonlight"): 1. Adagio sostenuto`, // p0
		"Beethoven", "Op. 27 No. 2, Movement 3", // p1: Zenph's
		"Beethoven", "Piano Sonata No. 14: II", // p2: no opus; the sonata's number
		"Beethoven", "Sonata (Moonlight) 1st & 2nd Mvts", // p3: a nickname in the title
		"Schubert", "4 Impromptus Op.142, D.935: No.1 in F minor", // p4
		"Schubert", "Impromptu, Op. 142 No. 1 (D. 935)", // p5
		"Schubert", "Impromptu in F minor, D.935 No.1", // p6
		"Chopin", "Pr Op. 28 No. 15", // p7
		"Chopin", "Nocturne Op. 9 No. 2", // p8
		"Mozart", "Sonata No. 11 in A Major, K. 331", // p9
		"Mozart", `Rondo "alla Turca"`, // p10: no number; a quoted name only
		"Grieg", `Lyric Pieces, Book 3, Op.43: 1. Butterfly`, // p11
		"Chopin", `Étude in G-flat major, Op. 25 No. 9 ("Butterfly")`, // p12
		"Liszt", "Liebestraum No. 3", // p13
		"Rachmaninoff", "Prelude in C-sharp Minor, Op. 3 No. 2", // p14
		"Rachmaninoff", "Prelude Op. 3 No. 2 in C sharp minor", // p15
		"Rachmaninoff", "Prelude in C sharp minor", // p16
		"Rachmaninoff", "Prelude, C sharp minor", // p17
		"Rachmaninoff", "Prelude in C-sharp minor (Op. 3 No. 2)", // p18
	)
	wi := buildWorks(ps)
	for q, want := range map[string]string{
		"moonlight sonata":  "p0 p1 p2 p3",
		"moonlight":         "p0 p1 p2 p3",         // and Debussy's would come too
		"op 27 no 2":        "p0 p1 p2 p3",         // p3 by its nickname
		"sonata no 14":      "p0 p1 p2 p3",         // Mozart's K. 331 is his No. 11
		"d 935":             "p4 p5 p6",            // linked from p4 and p5
		"op 142 no 1":       "p4 p5 p6",            // Schubert's
		"raindrop":          "p7",                  // works.txt
		"raindrop prelude":  "p7",                  // "Pr" is the title's
		"turkish march":     "p10 p9",              // works.txt; p10 by its name
		"k 300i":            "p10 p9",              // the newer Köchel number
		"butterfly":         "p11 p12",             // each composer's own
		"liebestraum s 541": "p13",                 // "Liebestraum No. 3" is S. 541 No. 3
		"bells of moscow":   "p14 p15 p16 p17 p18", // by key, from three titles with Op. 3 No. 2
	} {
		got := search(ps, wi, q)
		sort.Strings(got)
		if g := strings.Join(got, " "); g != want {
			t.Errorf("%q: %s, want %s", q, g, want)
		}
	}
	w := wi.works[wi.work[1]]
	if w.Name != "Piano Sonata No. 14 in C-sharp minor, Op. 27 No. 2" || w.Nickname != "Moonlight" {
		t.Errorf("work: %+v", w)
	}
	if w := wi.works[wi.work[6]]; !reflect.DeepEqual(w.Catalogue, []string{"Op. 142 No. 1", "D. 935 No. 1"}) {
		t.Errorf("Schubert: %+v", w)
	}
}

// The library's own titles (SE_LIBRARY_TSV: id, title, composer, … as
// dumped from the Pi; never committed): how many pieces find a work, and
// some searches.
func TestWorksOnLibraryTSV(t *testing.T) {
	path := os.Getenv("SE_LIBRARY_TSV")
	if path == "" {
		t.Skip("SE_LIBRARY_TSV not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = '\t', true, -1
	head, _ := r.Read()
	col := map[string]int{}
	for i, h := range head {
		col[h] = i
	}
	var ps []*Piece
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		p := &Piece{ID: rec[col["id"]], Title: rec[col["title"]], Composer: rec[col["composer"]], Performer: rec[col["performer"]],
			Collection: rec[col["collection"]], Album: rec[col["album"]]}
		p.prepare()
		ps = append(ps, p)
	}
	start := time.Now()
	wi := buildWorks(ps)
	t.Logf("built in %v", time.Since(start))
	withWork, withComposer := 0, 0
	for i, p := range ps {
		if p.Composer != "" {
			withComposer++
		}
		if wi.work[i] >= 0 {
			withWork++
		}
	}
	t.Logf("%d pieces, %d with a composer, %d with a work; %d works", len(ps), withComposer, withWork, len(wi.works))
	for _, q := range strings.Split(os.Getenv("SE_LIBRARY_QUERIES")+"|moonlight sonata|raindrop prelude|minute waltz|fur elise|op 27 no 2|k 331|alla turca|bwv 988|revolutionary|winter wind|pathetique|appassionata|clair de lune|bells of moscow|liebestraum|la campanella|traumerei|black key|heroic polonaise|fantaisie-impromptu|hammerklavier|sonata no 14 beethoven", "|") {
		if q == "" {
			continue
		}
		got := search(ps, wi, q)
		var ex []string
		for _, id := range got {
			for i, p := range ps {
				if p.ID == id && len(ex) < 4 {
					name := ""
					if wi.work[i] >= 0 {
						w := wi.works[wi.work[i]]
						name = w.Name + " «" + w.Nickname + "»"
					}
					ex = append(ex, fmt.Sprintf("%s: %s [%s]", p.Composer, p.Title, name))
				}
			}
		}
		t.Logf("%-28q %5d  %s", q, len(got), strings.Join(ex, " | "))
	}
}

// A sample of pieces with their works (SE_LIBRARY_TSV and SE_LIBRARY_SAMPLE:
// a collection, "" for pieces in none).
func TestWorksSampleTSV(t *testing.T) {
	path, coll := os.Getenv("SE_LIBRARY_TSV"), os.Getenv("SE_LIBRARY_SAMPLE")
	if path == "" || coll == "" {
		t.Skip("SE_LIBRARY_TSV and SE_LIBRARY_SAMPLE not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = '\t', true, -1
	head, _ := r.Read()
	col := map[string]int{}
	for i, h := range head {
		col[h] = i
	}
	var ps []*Piece
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		p := &Piece{ID: rec[col["id"]], Title: rec[col["title"]], Composer: rec[col["composer"]], Collection: rec[col["collection"]]}
		p.prepare()
		ps = append(ps, p)
	}
	wi := buildWorks(ps)
	if coll == "(none)" {
		coll = ""
	}
	n, with := 0, 0
	for i, p := range ps {
		if p.Collection != coll || p.Composer == "" {
			continue
		}
		n++
		name := "-"
		if wi.work[i] >= 0 {
			with++
			w := wi.works[wi.work[i]]
			name = w.Name
			if w.Nickname != "" {
				name += " «" + w.Nickname + "»"
			}
		}
		if n%7 == 0 && n/7 <= 70 {
			t.Logf("%-12.12s %-48.48s → %s", p.Composer, p.Title, name)
		}
	}
	t.Logf("%d with a composer, %d with a work", n, with)
}

// Browsing: a whole set's recording is found by a piece in it, and says
// which (Row.Inside); a work's list holds the set's recordings too;
// composers bring spellings together; a composer's works come in order.
func TestWorksInLibrary(t *testing.T) {
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for i, x := range [][3]string{
		{"set", "Chopin", "24 Preludes, Op. 28"},
		{"p15", "Chopin", "Prelude in D-flat major, Op. 28 No. 15"},
		{"p15q", "Chopin", `24 Préludes, Op.28: No.15 in D flat major "Raindrop"`},
		{"p4", "Chopin", "Prelude Op. 28 No. 4"},
		{"alb1", "Albeniz", "Asturias, Op. 47 No. 5"},
		{"alb2", "Albéniz", "Tango, Op. 165 No. 2"},
		{"alb3", "Albéniz", "Tango, Op. 165 No. 2 (again)"},
		{"jazz", "Albéniz", "Improvisation"},
		{"two", "Chopin", "Preludes, Op. 28, Nos. 6 & 11"},
		{"roll", "Chopin", `Preludes Op. 28 Nos. 14 eb; 15 Db "Raindrop"`},
		{"roll2", "Chopin", "Preludes Op. 28 Nos. l C; 2 a"},
	} {
		kb, lp, sp := set(t, 3+i)
		p, _, err := l.AddSet(x[0], kb, lp, sp, OriginUpload, "")
		if err != nil {
			t.Fatal(err)
		}
		c, ti := x[1], x[2]
		if _, err := l.Update(p.ID, Patch{Composer: &c, Title: &ti}); err != nil {
			t.Fatal(err)
		}
		ids[x[0]] = p.ID
	}
	inside := func(pg Page) map[string]string {
		m := map[string]string{}
		for _, r := range pg.Rows {
			m[r.Piece.ID] = ""
			if r.Inside != nil {
				m[r.Piece.ID] = r.Inside.ID
			}
		}
		return m
	}
	got := inside(l.Query(Query{Q: "raindrop", Sort: "az"}))
	want := map[string]string{ids["set"]: "chopin|op28.15", ids["p15"]: "", ids["p15q"]: "", ids["roll"]: "chopin|op28.15"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("raindrop: %v, want %v", got, want)
	}
	if got := inside(l.Query(Query{Work: "chopin|op28.15", Sort: "az"})); !reflect.DeepEqual(got, want) {
		t.Errorf("the work's list: %v, want %v", got, want)
	}
	cs := l.Composers()
	var alb Composer
	for _, c := range cs {
		if c.Key == "albeniz" {
			alb = c
		}
	}
	for _, c := range []struct{ in, want string }{
		{", Nos. 13-24", "13 14 15 16 17 18 19 20 21 22 23 24"},
		{", Nos. 15 and 24", "15 24"},
		{", Nos. 2, 6 and 9", "2 6 9"},
		{" Nos. 1, 2, 3, and 4", "1 2 3 4"},
		{" nos. 6 &amp; 11", "6 11"},
		{` Nos. 14 eb; 15 Db "Raindrop"`, "14 15"}, // Duo-Art rolls
		{" Nos. 12 g#; 13 F#", "12 13"},
		{" Nos. 2 & 4 (No.2 Aso's Death; No.4 Hall Of The Mountain King)", "2 4"},
		{" Nos. l C; 2 a", ""}, // named, unreadable: holds none
	} {
		h, named := holdsOf(c.in)
		if got := strings.Join(h, " "); got != c.want || !named {
			t.Errorf("holds %q: %q %v, want %q", c.in, got, named, c.want)
		}
	}
	if _, named := holdsOf(" (Op. 28)"); named {
		t.Error("holds: named with no Nos.")
	}
	if alb.Pieces != 4 || alb.Name != "Albéniz" || alb.Works != 2 {
		t.Errorf("Albéniz: %+v (all %+v)", alb, cs)
	}
	if got := l.Query(Query{ComposerKey: "albeniz", NoWork: true}); got.Total != 1 || got.Rows[0].Piece.ID != ids["jazz"] {
		t.Errorf("Albéniz, no work: %+v", got.Rows)
	}
	var names []string
	for _, w := range l.Works("chopin", "", 0) {
		names = append(names, w.Catalogue[0])
	}
	if strings.Join(names, ", ") != "Op. 28, Op. 28 No. 4, Op. 28 No. 15" {
		t.Errorf("Chopin's works: %v", names)
	}
	if ws := l.Works("", "tango", 0); len(ws) != 1 || ws[0].Pieces != 2 || ws[0].Composer != "Albéniz" {
		t.Errorf("tango: %+v", ws)
	}
	page, err := l.GetWork("chopin|op28")
	if err != nil || len(page.Items) != 2 || page.Items[1].ID != "chopin|op28.15" {
		t.Errorf("the set: %+v %v", page, err)
	}
	if page, _ := l.GetWork("chopin|op28.15"); len(page.PartOf) != 1 || page.PartOf[0].ID != "chopin|op28" || page.Nickname != "Raindrop" {
		t.Errorf("No. 15: %+v", page)
	}
}
