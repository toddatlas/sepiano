package library

import (
	"slices"
	"testing"
)

// Which works a set's recording holds, and the performances of a work
// alone to find it by.
func TestInside(t *testing.T) {
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for i, x := range [][3]string{
		{"set", "Chopin", "24 Preludes, Op. 28"},
		{"p15", "Chopin", "Prelude in D-flat major, Op. 28 No. 15"},
		{"p15q", "Chopin", `24 Préludes, Op.28: No.15 in D flat major "Raindrop"`},
		{"p15h", "Chopin", "Prelude Op. 28 No. 15 (hidden)"},
		{"p4", "Chopin", "Prelude Op. 28 No. 4"},
		{"two", "Chopin", "Preludes, Op. 28, Nos. 6 & 11"},
		{"roll", "Chopin", `Preludes Op. 28 Nos. 14 eb; 15 Db "Raindrop"`},
	} {
		kb, lp, sp := set(t, 3+i)
		p, _, err := l.AddSet(x[0], kb, lp, sp, OriginUpload, "")
		if err != nil {
			t.Fatal(err)
		}
		c, ti := x[1], x[2]
		patch := Patch{Composer: &c, Title: &ti}
		if x[0] == "p15h" {
			yes := true
			patch.Hidden = &yes
		}
		if _, err := l.Update(p.ID, patch); err != nil {
			t.Fatal(err)
		}
		ids[x[0]] = p.ID
	}
	const no15, no4 = "chopin|op28.15", "chopin|op28.4"
	held := func(id string) []string {
		var out []string
		for _, w := range l.HeldWorks(ids[id]) {
			out = append(out, w.ID)
		}
		return out
	}
	for _, c := range []struct {
		piece string
		want  []string
	}{
		{"set", []string{no4, no15}},
		{"roll", []string{no15}}, // Nos. 14 and 15: only No. 15 is a work here
		{"two", nil},             // Nos. 6 and 11: neither is
		{"p15", nil},             // the work itself
	} {
		if got := held(c.piece); !slices.Equal(got, c.want) {
			t.Errorf("%s holds %v, want %v", c.piece, got, c.want)
		}
	}
	if w := l.Holds(ids["set"], no15); w == nil || w.ID != no15 {
		t.Errorf("the set holds No. 15: %v", w)
	}
	if w := l.Holds(ids["roll"], no4); w != nil {
		t.Errorf("the roll holds No. 4: %v", w)
	}
	if w := l.Holds(ids["p15"], no15); w != nil {
		t.Errorf("No. 15 holds itself: %v", w)
	}
	if w := l.Holds("nosuch", no15); w != nil {
		t.Errorf("no such piece: %v", w)
	}
	var alone []string
	for _, p := range l.Alone(no15, 5, ids["p15q"]) {
		alone = append(alone, p.ID)
	}
	if !slices.Equal(alone, []string{ids["p15"]}) {
		t.Errorf("No. 15 alone: %v, want only %s (not the sets, the hidden one or the one left out)", alone, ids["p15"])
	}
	if got := l.Alone(no15, 5, ""); len(got) != 2 {
		t.Errorf("No. 15 alone: %d pieces, want 2", len(got))
	}
	if got := l.Alone("chopin|nosuch", 5, ""); got != nil {
		t.Errorf("no such work: %v", got)
	}
}
