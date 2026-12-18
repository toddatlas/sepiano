package library

import (
	"reflect"
	"strings"
	"testing"

	"sepiano/se"
)

// Versions (the owner, 2026-12-15): every save is a new version; Replace
// moves the album place, the star and the play-list entries to it and keeps
// the replaced one out of the lists; any version can be put back.
func TestVersionsReplace(t *testing.T) {
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	perf := func(vel uint16) *se.Performance {
		return &se.Performance{
			KB:     &se.KB{Format: 0x0F, Model: 0x11, End: 1600, Events: []se.Event{{Tick: 100, Key: 60, On: true, Vel: vel}, {Tick: 300, Key: 60}}},
			Damper: &se.Pedal{Samples: make([]byte, 201)},
			Soft:   &se.Pedal{Samples: make([]byte, 101)},
		}
	}
	kb, lp, sp, _ := perf(200).Encode()
	orig, _, err := l.AddSet("ballade", kb, lp, sp, OriginUpload, "Ballade")
	if err != nil {
		t.Fatal(err)
	}
	s := func(v string) *string { return &v }
	two, yes := 2, true
	if orig, err = l.Update(orig.ID, Patch{Album: s("My CD"), Track: &two, Favorite: &yes, Collection: s("My CDs (transcribed)")}); err != nil {
		t.Fatal(err)
	}
	pl, err := l.SavePlaylist(Playlist{Name: "Evening", Pieces: []string{orig.ID}})
	if err != nil {
		t.Fatal(err)
	}
	listed := func() []string {
		var ids []string
		for _, r := range l.Query(Query{Sort: "az"}).Rows {
			ids = append(ids, r.Piece.ID)
		}
		return ids
	}
	albumTrack := func() string {
		a, err := l.Album("My CD")
		if err != nil || len(a.Tracks) != 1 {
			t.Fatalf("album: %+v, %v", a, err)
		}
		return a.Tracks[0].Piece.ID
	}
	inList := func() string {
		_, ps, err := l.GetPlaylist(pl.ID)
		if err != nil || len(ps) != 1 {
			t.Fatalf("play list: %v, %v", ps, err)
		}
		return ps[0].ID
	}
	check := func(when, current string, older int) {
		t.Helper()
		if got := listed(); !reflect.DeepEqual(got, []string{current}) {
			t.Fatalf("%s: listed %v, want %s", when, got, current)
		}
		if got := albumTrack(); got != current {
			t.Fatalf("%s: album plays %s, want %s", when, got, current)
		}
		if got := inList(); got != current {
			t.Fatalf("%s: play list holds %s, want %s", when, got, current)
		}
		p, _ := l.Get(current)
		if !p.Favorite || p.ReplacedBy != "" {
			t.Fatalf("%s: current %+v", when, p)
		}
		if n := l.Query(Query{Sort: "az"}).Older; n != older {
			t.Fatalf("%s: %d older versions, want %d", when, n, older)
		}
	}

	// Version 2, replacing the original.
	v2, dup, err := l.SaveVersion(orig, perf(150), NewVersion{Note: "louder melody", Replace: true})
	if err != nil || dup {
		t.Fatal(err, dup)
	}
	if v2.Title != "Ballade" || v2.VersionOf != orig.ID || v2.Version != 2 || v2.Collection != "My CDs (transcribed)" || !strings.Contains(v2.Notes, "louder melody") {
		t.Fatalf("version 2: %+v", v2)
	}
	check("after version 2", v2.ID, 1)
	if o, _ := l.Get(orig.ID); o.ReplacedBy != v2.ID || o.Favorite {
		t.Fatalf("the original: %+v", o)
	}

	// Version 3, replacing version 2.
	v3, _, err := l.SaveVersion(v2, perf(140), NewVersion{Replace: true})
	if err != nil {
		t.Fatal(err)
	}
	check("after version 3", v3.ID, 2)
	vs, err := l.Versions(v2.ID)
	if err != nil || len(vs) != 3 || vs[0].Piece.ID != orig.ID || vs[1].Piece.ID != v2.ID || vs[2].Piece.ID != v3.ID ||
		vs[0].Number != 1 || vs[2].Number != 3 || vs[0].Current || !vs[2].Current {
		t.Fatalf("versions: %+v, %v", vs, err)
	}

	// Back to the original.
	if _, was, err := l.UseVersion(orig.ID); err != nil || was != v3.ID {
		t.Fatal("going back to the original:", err, was)
	}
	check("back to the original", orig.ID, 2)
	if p, _ := l.Get(v3.ID); p.ReplacedBy != orig.ID {
		t.Fatalf("version 3 after going back: %+v", p)
	}
	// And forward again to version 2, which v3 had replaced.
	if _, was, err := l.UseVersion(v2.ID); err != nil || was != orig.ID {
		t.Fatal("version 2 again:", err, was)
	}
	check("version 2 again", v2.ID, 2)

	// A separate copy: both listed, nothing moved.
	cp, _, err := l.SaveVersion(v2, perf(130), NewVersion{})
	if err != nil {
		t.Fatal(err)
	}
	if cp.Title != "Ballade (edited)" || cp.Album != "" || cp.Favorite || cp.ReplacedBy != "" {
		t.Fatalf("separate copy: %+v", cp)
	}
	if got := listed(); len(got) != 2 {
		t.Fatalf("with a separate copy: %v", got)
	}
	if albumTrack() != v2.ID || inList() != v2.ID {
		t.Fatal("a separate copy moved the album or play list")
	}

	// Nothing changed: the same piece, nothing moved.
	same, dup, err := l.SaveVersion(v2, perf(150), NewVersion{Replace: true})
	if err != nil || !dup || same.ID != v2.ID {
		t.Fatalf("an unchanged save: %+v, dup %v, %v", same, dup, err)
	}
	if vs, _ := l.Versions(orig.ID); len(vs) != 4 {
		t.Fatalf("%d versions, want 4", len(vs))
	}
}

// A copy saved separately (before versions existed, as the owner's
// Ständchen was, or with "Keep both") is listed beside the original. "Use
// this version" puts it in the original's place, with the piece's own
// title, and back again (2026-12-18: it did nothing for such a copy).
func TestUseSeparateCopy(t *testing.T) {
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	perf := func(vel uint16) *se.Performance {
		return &se.Performance{
			KB:     &se.KB{Format: 0x0F, Model: 0x11, End: 1600, Events: []se.Event{{Tick: 100, Key: 60, On: true, Vel: vel}, {Tick: 300, Key: 60}}},
			Damper: &se.Pedal{Samples: make([]byte, 201)},
			Soft:   &se.Pedal{Samples: make([]byte, 101)},
		}
	}
	kb, lp, sp, _ := perf(200).Encode()
	orig, _, err := l.AddSet("standchen", kb, lp, sp, OriginUpload, "Ständchen")
	if err != nil {
		t.Fatal(err)
	}
	s := func(v string) *string { return &v }
	one, yes := 1, true
	if orig, err = l.Update(orig.ID, Patch{Album: s("Ständchen"), Track: &one, Favorite: &yes}); err != nil {
		t.Fatal(err)
	}
	pl, err := l.SavePlaylist(Playlist{Name: "Liszt", Pieces: []string{orig.ID}})
	if err != nil {
		t.Fatal(err)
	}
	old, _, err := l.AddEdited(orig, perf(210), EditedCopy{}) // as the editor saved before versions
	if err != nil {
		t.Fatal(err)
	}
	keep, _, err := l.SaveVersion(orig, perf(220), NewVersion{}) // "Keep both"
	if err != nil {
		t.Fatal(err)
	}
	// want holds the place; nRows are listed (replaced versions are not).
	state := func(when string, want string, nRows int) {
		t.Helper()
		rows := l.Query(Query{Sort: "az"}).Rows
		if len(rows) != nRows {
			t.Fatalf("%s: %d rows listed, want %d", when, len(rows), nRows)
		}
		a, err := l.Album("Ständchen")
		if err != nil || len(a.Tracks) != 1 || a.Tracks[0].Piece.ID != want {
			t.Fatalf("%s: album %+v, %v", when, a, err)
		}
		if _, ps, _ := l.GetPlaylist(pl.ID); len(ps) != 1 || ps[0].ID != want {
			t.Fatalf("%s: play list %v", when, ps)
		}
		vs, _ := l.Versions(want)
		for _, v := range vs {
			if v.InPlace != (v.Piece.ID == want) {
				t.Fatalf("%s: version %d in place %v", when, v.Number, v.InPlace)
			}
			if v.Piece.Favorite != (v.Piece.ID == want) {
				t.Fatalf("%s: version %d starred %v", when, v.Number, v.Piece.Favorite)
			}
		}
	}
	vs, _ := l.Versions(orig.ID)
	if len(vs) != 3 || !vs[0].InPlace || vs[1].InPlace || !vs[1].Current || vs[2].InPlace {
		t.Fatalf("before: %+v", vs)
	}
	if rows := l.Query(Query{Sort: "az"}).Rows; len(rows) != 3 {
		t.Fatalf("before: %d rows", len(rows))
	}

	p, was, err := l.UseVersion(old.ID)
	if err != nil || was != orig.ID || p.Title != "Ständchen" || p.ReplacedBy != "" {
		t.Fatalf("using the old copy: %+v, was %q, %v", p, was, err)
	}
	if o, _ := l.Get(orig.ID); o.ReplacedBy != old.ID {
		t.Fatalf("the original after: %+v", o)
	}
	state("the old copy in use", old.ID, 2) // the original replaced; the other copy still listed
	// The other copy can take its place in turn, and the original can come back.
	if _, was, err := l.UseVersion(keep.ID); err != nil || was != old.ID {
		t.Fatal("using the other copy:", was, err)
	}
	state("the other copy in use", keep.ID, 1)
	if _, was, err := l.UseVersion(orig.ID); err != nil || was != keep.ID {
		t.Fatal("back to the original:", was, err)
	}
	state("the original again", orig.ID, 1)
	if o, _ := l.Get(orig.ID); o.Title != "Ständchen" || o.ReplacedBy != "" {
		t.Fatalf("the original at the end: %+v", o)
	}
	// Using the version in use changes nothing.
	if _, was, err := l.UseVersion(orig.ID); err != nil || was != "" {
		t.Fatal("using it again:", was, err)
	}
}

// A copy saved before versions sat in no collection, so it played with the
// wrong loudness map (the owner's edited Ständchen, 2026-12-15). Opening the
// library gives it its original's collection; a copy of a piece in no
// collection stays in none.
func TestOldCopiesTakeTheirCollection(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	perf := func(vel uint16) *se.Performance {
		return &se.Performance{
			KB:     &se.KB{Format: 0x0F, Model: 0x11, End: 1600, Events: []se.Event{{Tick: 100, Key: 60, On: true, Vel: vel}, {Tick: 300, Key: 60}}},
			Damper: &se.Pedal{Samples: make([]byte, 201)},
			Soft:   &se.Pedal{Samples: make([]byte, 101)},
		}
	}
	kb, lp, sp, _ := perf(200).Encode()
	orig, _, err := l.AddSet("standchen", kb, lp, sp, OriginUpload, "Ständchen")
	if err != nil {
		t.Fatal(err)
	}
	s := func(v string) *string { return &v }
	if orig, err = l.Update(orig.ID, Patch{Collection: s("From YouTube (transcribed)")}); err != nil {
		t.Fatal(err)
	}
	kb, lp, sp, _ = perf(300).Encode()
	loose, _, err := l.AddSet("loose", kb, lp, sp, OriginUpload, "Loose")
	if err != nil {
		t.Fatal(err)
	}
	// As the editor saved them before versions: AddEdited alone.
	old, _, err := l.AddEdited(orig, perf(210), EditedCopy{})
	if err != nil {
		t.Fatal(err)
	}
	oldLoose, _, err := l.AddEdited(loose, perf(310), EditedCopy{})
	if err != nil {
		t.Fatal(err)
	}
	if old.Collection != "" {
		t.Fatalf("the old way kept the collection: %q", old.Collection)
	}
	l.Close()
	if l, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	if p, _ := l.Get(old.ID); p.Collection != "From YouTube (transcribed)" || p.EditedFrom != orig.ID {
		t.Fatalf("old copy after opening: %q from %q", p.Collection, p.EditedFrom)
	}
	if p, _ := l.Get(oldLoose.ID); p.Collection != "" {
		t.Fatalf("a copy of a piece in no collection: %q", p.Collection)
	}
	if p, _ := l.Get(orig.ID); p.Collection != "From YouTube (transcribed)" {
		t.Fatalf("the original: %q", p.Collection)
	}
}
