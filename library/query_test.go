package library

import (
	"reflect"
	"testing"
	"time"
)

func TestFoldAndNatCompare(t *testing.T) {
	for in, want := range map[string]string{
		"Dvořák": "dvorak", "Chopin": "chopin", "Liszt, Franz": "liszt, franz", "Satie Érik": "satie erik",
		"Grieg Ørsted": "grieg ørsted", "Łukasz": "łukasz", "Bartók Béla": "bartok bela", "Enescu Ș": "enescu s",
	} {
		if got := fold(in); got != want {
			t.Errorf("fold(%q) = %q, want %q", in, got, want)
		}
	}
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"no. 2", "no. 10", -1}, {"no. 10", "no. 2", 1}, {"op. 007", "op. 7", 0}, {"a", "b", -1},
		{"etude 3", "etude", 1}, {"", "a", -1},
	} {
		if got := natCompare(c.a, c.b); got != c.want {
			t.Errorf("natCompare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// queryLibrary holds: one performance rendered for two pianos, a native SE
// piece, two converted MIDI pieces in a collection (one hidden), a
// recording and an edited copy of it.
func queryLibrary(t *testing.T) (*Library, map[string]string) {
	t.Helper()
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	add := func(key, name string, seconds int, origin string, patch Patch) {
		kb, lp, sp := set(t, seconds)
		p, dup, err := l.AddSet(name, kb, lp, sp, origin, "")
		if err != nil || dup {
			t.Fatal(key, err, dup)
		}
		if _, err := l.Update(p.ID, patch); err != nil {
			t.Fatal(key, err)
		}
		ids[key] = p.ID
	}
	s := func(v string) *string { return &v }
	b := func(v bool) *bool { return &v }
	add("steinway", "Rachmaninoff19280404-Rachmaninoff_PreludeOp3_2-Steinway_SED133291", 3, OriginUpload, Patch{})
	add("yamaha", "Rachmaninoff19280404-Rachmaninoff_PreludeOp3_2-Yamaha_CFIIIS", 4, OriginUpload, Patch{})
	add("dvorak", "Dvorak", 5, OriginUpload, Patch{Title: s("Humoresque No. 7"), Composer: s("Dvořák")})
	add("etude2", "e2", 6, OriginMIDI, Patch{Title: s("Etude No. 2"), Composer: s("Chopin"), Collection: s("MAESTRO v3"), Grade: s(GradePerformance)})
	add("etude10", "e10", 7, OriginMIDI, Patch{Title: s("Etude No. 10"), Composer: s("Chopin"), Collection: s("MAESTRO v3"), Grade: s(GradePerformance), Favorite: b(true)})
	add("hidden", "h", 8, OriginMIDI, Patch{Title: s("Etude No. 3"), Composer: s("Chopin"), Collection: s("MAESTRO v3"), Grade: s(GradePerformance), Hidden: b(true)})
	add("take", "t", 9, OriginRecorded, Patch{Title: s("My take")})
	return l, ids
}

func rowIDs(p Page) []string {
	var out []string
	for _, r := range p.Rows {
		out = append(out, r.Piece.ID)
	}
	return out
}

// Two CDs' tracks both named "02 - Track 2" share a performance key from the
// file name and fold into one row, until an importer names the performance.
func TestPerfKeyPatch(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i, album := range []string{"Bach: The Well-Tempered Clavier", "Ligeti: Musica ricercata"} {
		kb, lp, sp := set(t, 3+i)
		p, dup, err := l.AddSet("02 - Track 2", kb, lp, sp, OriginMIDI, "")
		if err != nil || dup {
			t.Fatal(err, dup)
		}
		a := album
		if _, err := l.Update(p.ID, Patch{Album: &a}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	if got := l.Query(Query{Sort: "az"}); got.Total != 1 || got.Rows[0].Count != 2 {
		t.Fatalf("before: %d rows %+v", got.Total, got.Rows)
	}
	for i, id := range ids {
		k := []string{"audio||bach|2", "audio||ligeti|2"}[i]
		p, err := l.Update(id, Patch{PerfKey: &k})
		if err != nil || p.PerfKey != k || !p.locked("perf_key") {
			t.Fatalf("patch: %+v %v", p, err)
		}
	}
	if got := l.Query(Query{Sort: "az"}); got.Total != 2 || got.Rows[0].Count != 1 || got.Rows[1].Count != 1 {
		t.Fatalf("after: %d rows %+v", got.Total, got.Rows)
	}
	// Kept when the library is read again.
	l.Close()
	l2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()
	if p, err := l2.Get(ids[1]); err != nil || p.PerfKey != "audio||ligeti|2" {
		t.Fatalf("reopened: %+v %v", p, err)
	}
}

func TestQuery(t *testing.T) {
	l, ids := queryLibrary(t)

	// One row per performance: the Steinway rendering, counting two.
	all := l.Query(Query{Sort: "az", Facets: true})
	if all.Total != 5 || all.Hidden != 1 {
		t.Fatalf("total %d, hidden %d", all.Total, all.Hidden)
	}
	var rach *Row
	for i, r := range all.Rows {
		if r.Piece.Composer == "Rachmaninoff" {
			rach = &all.Rows[i]
		}
	}
	if rach == nil || rach.Piece.ID != ids["steinway"] || rach.Count != 2 {
		t.Fatalf("the Rachmaninoff row: %+v", rach)
	}
	// A–Z: by composer with numbers in order, pieces without a composer last.
	want := []string{ids["etude2"], ids["etude10"], ids["dvorak"], ids["steinway"], ids["take"]}
	if got := rowIDs(all); !reflect.DeepEqual(got, want) {
		t.Fatalf("A–Z: %v, want %v", got, want)
	}
	if f := all.Facets["collection"]; len(f) != 2 || f[0] != (Facet{NoCollection, 4, TierThisPiano, OwnSE}) || f[1] != (Facet{"MAESTRO v3", 2, TierPerformance, ""}) {
		t.Fatalf("collection facet: %+v", f)
	}
	if f := all.Facets["instrument"]; len(f) != 2 {
		t.Fatalf("instrument facet: %+v", f)
	}

	// Best first: native SE for a Steinway, then other native, then MIDI.
	best := rowIDs(l.Query(Query{}))
	if best[0] != ids["steinway"] || best[len(best)-1] != ids["etude10"] {
		t.Fatalf("best first: %v", best)
	}
	// Favorites first (the Steinway rendering started starred, as Zenph's
	// do): with Best first, the starred MIDI piece rises only within its
	// tier; in plain A–Z, above every piece not starred.
	if got := rowIDs(l.Query(Query{FavoritesFirst: true})); got[0] != ids["steinway"] || got[3] != ids["etude10"] || got[4] != ids["etude2"] {
		t.Fatalf("best and favorites first: %v", got)
	}
	if got := rowIDs(l.Query(Query{Sort: "az", FavoritesFirst: true})); got[0] != ids["etude10"] || got[1] != ids["steinway"] {
		t.Fatalf("favorites first: %v", got)
	}

	// The instrument filter picks the rendering.
	y := l.Query(Query{Instrument: "Yamaha_CFIIIS"})
	if got := rowIDs(y); len(got) != 1 || got[0] != ids["yamaha"] || y.Rows[0].Count != 2 {
		t.Fatalf("Yamaha: %+v", y.Rows)
	}

	// A search without accents; filters; facets counting the other filters.
	if got := rowIDs(l.Query(Query{Q: "dvorak humoresque"})); len(got) != 1 || got[0] != ids["dvorak"] {
		t.Fatalf("search: %v", got)
	}
	c := l.Query(Query{Composer: "Chopin", Facets: true})
	if c.Total != 2 || len(c.Facets["composer"]) != 3 || c.Facets["composer"][2] != (Facet{Value: "Rachmaninoff", Count: 2}) {
		t.Fatalf("Chopin: %d rows, composer facet %+v", c.Total, c.Facets["composer"])
	}
	if got := l.Query(Query{Hidden: "only"}); got.Total != 1 || got.Rows[0].Piece.ID != ids["hidden"] {
		t.Fatalf("hidden only: %+v", got.Rows)
	}
	if got := l.Query(Query{Favorite: true}); got.Total != 2 {
		t.Fatalf("favorites: %d", got.Total)
	}
	if got := l.Query(Query{Recorded: true, Hidden: "all", Each: true}); got.Total != 1 || got.Rows[0].Piece.ID != ids["take"] {
		t.Fatalf("recorded: %+v", got.Rows)
	}

	// Pages.
	p1 := l.Query(Query{Sort: "az", Limit: 2})
	p2 := l.Query(Query{Sort: "az", Limit: 2, Offset: 2})
	p3 := l.Query(Query{Sort: "az", Limit: 2, Offset: 4})
	got := append(append(rowIDs(p1), rowIDs(p2)...), rowIDs(p3)...)
	if !reflect.DeepEqual(got, want) || p2.Offset != 2 || p3.Total != 5 {
		t.Fatalf("pages: %v", got)
	}
	if ids := l.IDs(Query{Sort: "az"}); !reflect.DeepEqual(ids, want) {
		t.Fatalf("IDs: %v", ids)
	}

	// A change shows at once (the cache follows changes).
	title := "Etude No. 2, retitled"
	if _, err := l.Update(ids["etude2"], Patch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if got := l.Query(Query{Q: "retitled"}); got.Total != 1 {
		t.Fatal("a change was not seen")
	}

	// Newest first: the time a piece was saved over, else added.
	l.mu.Lock()
	l.pieces[ids["take"]].AddedAt = time.Now().Add(time.Hour)
	l.pieces[ids["dvorak"]].UpdatedAt = time.Now().Add(2 * time.Hour)
	for _, id := range []string{ids["take"], ids["dvorak"]} {
		l.writeMeta(l.pieces[id])
	}
	l.mu.Unlock()
	if got := rowIDs(l.Query(Query{Sort: "new"})); got[0] != ids["dvorak"] || got[1] != ids["take"] {
		t.Fatalf("newest first: %v", got)
	}
}

func TestRelatedAndValues(t *testing.T) {
	l, ids := queryLibrary(t)
	r, err := l.Related(ids["yamaha"])
	if err != nil || len(r.Renderings) != 1 || r.Renderings[0].ID != ids["steinway"] || r.MadeFrom != nil {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := l.Related("nosuchid"); err != ErrNotFound {
		t.Fatal(err)
	}
	v, ok := l.Values("composer")
	if !ok || !reflect.DeepEqual(v, []string{"Chopin", "Dvořák", "Rachmaninoff"}) {
		t.Fatalf("%v %v", v, ok)
	}
	if _, ok := l.Values("notes"); ok {
		t.Fatal("notes are not a value list")
	}
}

// The owner's own libraries (2026-12-12: their SE files and CD and YouTube
// transcriptions were hard to reach among the imported ones): their SE
// files, recordings made here and their own transcriptions are marked; an
// imported collection stays imported even with a stray piece of theirs.
func TestOwnLibraries(t *testing.T) {
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := func(v string) *string { return &v }
	mine := "notes found by software (Transkun) in your own recording's audio"
	for i, sp := range []struct {
		origin string
		p      Patch
	}{
		{OriginUpload, Patch{Title: s("zenph")}},
		{OriginRecorded, Patch{Title: s("take"), Collection: s("Recorded on this piano")}},
		{OriginMIDI, Patch{Title: s("cd"), Grade: s(GradeTranscribed), GradeWhy: s(mine), Collection: s("My CDs (transcribed)")}},
		{OriginMIDI, Patch{Title: s("yt"), Grade: s(GradeTranscribed), GradeWhy: s(mine), Collection: s("From YouTube (transcribed)")}},
		{OriginMIDI, Patch{Title: s("m1"), Grade: s(GradePerformance), Collection: s("MAESTRO v3")}},
		{OriginMIDI, Patch{Title: s("m2"), Grade: s(GradePerformance), Collection: s("MAESTRO v3")}},
		{OriginMIDI, Patch{Title: s("stray"), Grade: s(GradeTranscribed), GradeWhy: s(mine), Collection: s("MAESTRO v3")}},
		{OriginMIDI, Patch{Title: s("giant"), Grade: s(GradeTranscribed), Collection: s("GiantMIDI-Piano")}},
	} {
		kb, lp, sp2 := set(t, 3+i)
		p, _, err := l.AddSet(*sp.p.Title, kb, lp, sp2, sp.origin, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l.Update(p.ID, sp.p); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]string{}
	for _, fc := range l.Query(Query{Facets: true}).Facets["collection"] {
		got[fc.Value] = fc.Own
	}
	want := map[string]string{
		NoCollection: OwnSE, "Recorded on this piano": OwnRecorded,
		"My CDs (transcribed)": OwnAudio, "From YouTube (transcribed)": OwnAudio,
		"MAESTRO v3": "", "GiantMIDI-Piano": "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("own libraries: %v, want %v", got, want)
	}
}

// Searching everything prefers the owner's own files (2026-12-12): their
// CD and YouTube transcriptions come right after their SE files (Zenph's,
// Wayne's, then their own Bösendorfer renderings), before Vienna's
// Bösendorfer files and every imported performance, roll and
// transcription.
func TestOwnTranscriptionsFirst(t *testing.T) {
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := func(v string) *string { return &v }
	mine := "notes found by software (Transkun) in your own recording's audio"
	var ids []string
	for i, sp := range []struct {
		origin string
		p      Patch
	}{
		{OriginMIDI, Patch{Title: s("F dataset"), Grade: s(GradeTranscribed), Collection: s("GiantMIDI-Piano")}},
		{OriginMIDI, Patch{Title: s("E prize"), Grade: s(GradePerformance), Collection: s("MAESTRO v3"), Award: s("1st prize")}},
		{OriginImport, Patch{Title: s("D vienna"), Instrument: s("Boesendorfer_SE290"), Collection: s("Vienna 4x22")}},
		{OriginMIDI, Patch{Title: s("C my cd"), Grade: s(GradeTranscribed), GradeWhy: s(mine), Collection: s("My CDs (transcribed)")}},
		{OriginUpload, Patch{Title: s("B2 my boesendorfer"), Instrument: s("Boesendorfer_SE42251-590-22")}},
		{OriginUpload, Patch{Title: s("B wayne")}},
		{OriginUpload, Patch{Title: s("A zenph"), Instrument: s("Steinway_SED133291")}},
	} {
		kb, lp, sp2 := set(t, 3+i)
		p, _, err := l.AddSet(*sp.p.Title, kb, lp, sp2, sp.origin, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l.Update(p.ID, sp.p); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	want := []string{ids[6], ids[5], ids[4], ids[3], ids[2], ids[1], ids[0]}
	if got := rowIDs(l.Query(Query{BestFirst: true, Sort: "az"})); !reflect.DeepEqual(got, want) {
		t.Fatalf("best first:\n%v\nwant\n%v", got, want)
	}
}

// The owner's "Best first" (2026-11-28): this piano's native SE, other native
// SE, prizes, SE via MIDI, rolls, performances, transcriptions by score,
// sequenced; held with A–Z or Newest within, and in any choice of
// libraries.
func TestBestFirstTiersAndLibraries(t *testing.T) {
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	type spec struct {
		name, origin string
		p            Patch
	}
	var ids []string
	for i, sp := range []spec{
		{"seq", OriginMIDI, Patch{Title: s("A sequenced"), Grade: s(GradeSequenced), Collection: s("Typed")}},
		{"tr-low", OriginMIDI, Patch{Title: s("B transcribed low"), Grade: s(GradeTranscribed), Collection: s("PERiScoPe"), Score: f(0.6)}},
		{"tr-high", OriginMIDI, Patch{Title: s("C transcribed high"), Grade: s(GradeTranscribed), Collection: s("PERiScoPe"), Score: f(0.99)}},
		{"perf", OriginMIDI, Patch{Title: s("D performance"), Grade: s(GradePerformance), Collection: s("MAESTRO v3")}},
		{"roll", OriginMIDI, Patch{Title: s("E roll"), Grade: s(GradeRoll), Collection: s("Ampico rolls (Terry Smythe)")}},
		{"batik", OriginMIDI, Patch{Title: s("F batik"), Grade: s(GradeSEMIDI), Collection: s("Batik plays Mozart")}},
		{"prize", OriginMIDI, Patch{Title: s("G prize"), Grade: s(GradePerformance), Collection: s("MAESTRO v3"), Award: s("1st prize, Piano-e-Competition 2008")}},
		{"vienna", OriginImport, Patch{Title: s("H vienna"), Instrument: s("Boesendorfer_SE290"), Collection: s("Vienna 4x22")}},
		{"zenph", OriginUpload, Patch{Title: s("I zenph"), Instrument: s("Steinway_SED133291")}},
	} {
		kb, lp, sp2 := set(t, 3+i)
		p, _, err := l.AddSet(sp.name, kb, lp, sp2, sp.origin, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l.Update(p.ID, sp.p); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	want := []string{ids[8], ids[7], ids[6], ids[5], ids[4], ids[3], ids[2], ids[1], ids[0]}
	if got := rowIDs(l.Query(Query{})); !reflect.DeepEqual(got, want) {
		t.Fatalf("best first:\n%v\nwant\n%v", got, want)
	}
	// Best first with A–Z off: plain A–Z.
	if got := rowIDs(l.Query(Query{Sort: "az"})); !reflect.DeepEqual(got, ids) {
		t.Fatalf("A–Z: %v", got)
	}
	// Two libraries, best first; their counts and best tiers.
	p := l.Query(Query{Collections: []string{"PERiScoPe", "MAESTRO v3"}, BestFirst: true, Sort: "new", Facets: true})
	if got := rowIDs(p); !reflect.DeepEqual(got, []string{ids[6], ids[3], ids[2], ids[1]}) {
		t.Fatalf("two libraries: %v", got)
	}
	var maestro, none Facet
	for _, fc := range p.Facets["collection"] {
		switch fc.Value {
		case "MAESTRO v3":
			maestro = fc
		case NoCollection:
			none = fc
		}
	}
	if maestro != (Facet{"MAESTRO v3", 2, TierPrize, ""}) || none != (Facet{NoCollection, 1, TierThisPiano, OwnSE}) || len(p.Facets["collection"]) != 7 {
		t.Fatalf("library counts: %+v", p.Facets["collection"])
	}
	if got := rowIDs(l.Query(Query{Collections: []string{NoCollection}})); !reflect.DeepEqual(got, []string{ids[8]}) {
		t.Fatalf("no collection: %v", got)
	}

	// Stars rise within their tier, never above a better one (the owner,
	// 2026-12-06: starred prize performances had come before the Zenph
	// files); without Best first, favorites lead.
	yes := true
	for _, i := range []int{3, 1} { // a performance, the weaker transcription
		if _, err := l.Update(ids[i], Patch{Favorite: &yes}); err != nil {
			t.Fatal(err)
		}
	}
	want = []string{ids[8], ids[7], ids[6], ids[5], ids[4], ids[3], ids[1], ids[2], ids[0]}
	if got := rowIDs(l.Query(Query{FavoritesFirst: true})); !reflect.DeepEqual(got, want) {
		t.Fatalf("best and favorites first:\n%v\nwant\n%v", got, want)
	}
	if got := rowIDs(l.Query(Query{Sort: "az", FavoritesFirst: true})); got[0] != ids[1] || got[1] != ids[3] {
		t.Fatalf("favorites first, A–Z: %v", got)
	}

	// Other native SE: Steinway renderings before Bösendorfer ones.
	kb, lp, sp := set(t, 20)
	gould, _, err := l.AddSet("gould", kb, lp, sp, OriginUpload, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Update(gould.ID, Patch{Title: s("Z gould"), Instrument: s("Steinway_SED519960")}); err != nil {
		t.Fatal(err)
	}
	if got := rowIDs(l.Query(Query{})); got[0] != ids[8] || got[1] != gould.ID || got[2] != ids[7] {
		t.Fatalf("Steinway before Bösendorfer: %v", got)
	}
}
