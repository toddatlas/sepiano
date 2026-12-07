package library

import (
	"sort"
	"strings"
)

// A recording of a whole set ("24 Preludes, Op. 28" as one file) holds
// works of their own (Op. 28 No. 15): Row.Inside marks it in lists. Where
// each starts in it is found by aligning its notes with a performance of
// the work alone (package align; the owner, 2026-12-06: "Holds No. 15"
// should play from there). These say which works a recording holds, and
// which performances of a work alone to compare with.

// Holds returns the work workID when piece id is a recording of a set
// that holds it (as Row.Inside says), else nil: a piece of the work itself
// does not hold it.
func (l *Library) Holds(id, workID string) *Work {
	l.mu.RLock()
	defer l.mu.RUnlock()
	idx := l.listIndex()
	i, ok := idx.pos[id]
	if !ok {
		return nil
	}
	it := idx.works.inSet(workID, idx.works.work[i])
	if it == nil || !idx.ps[i].k().cat.holdsItem(it) {
		return nil
	}
	w := *it
	return &w
}

// HeldWorks lists the works piece id holds, when it is a recording of a
// set, in the set's order (Op. 28 No. 1 … No. 24); nil otherwise.
func (l *Library) HeldWorks(id string) []Work {
	l.mu.RLock()
	defer l.mu.RUnlock()
	idx := l.listIndex()
	i, ok := idx.pos[id]
	if !ok || idx.works.work[i] < 0 {
		return nil
	}
	c := idx.ps[i].k().cat
	var out []Work
	for _, it := range idx.works.items[idx.works.work[i]] {
		if w := &idx.works.works[it]; c.holdsItem(w) {
			out = append(out, *w)
		}
	}
	return out
}

// Alone lists performances of work workID alone (no set's recording), best
// first as "Best first" orders a work's page (the tiers, a star within its
// tier, then the bands; preferred renderings first), one rendering each,
// at most n; hidden pieces, and except, left out.
func (l *Library) Alone(workID string, n int, except string) []Piece {
	pref := strings.ToLower(l.Settings().PreferredInstrument)
	l.mu.RLock()
	defer l.mu.RUnlock()
	idx := l.listIndex()
	wn, ok := idx.works.byID[workID]
	if !ok {
		return nil
	}
	type cand struct {
		i          int
		tier, band int
		fav        bool
	}
	var cs []cand
	for i, p := range idx.ps {
		if idx.works.work[i] != wn || p.Hidden || p.ID == except || p.k().cat.set {
			continue
		}
		t, b := p.rank(pref)
		cs = append(cs, cand{i, t, b, p.Favorite})
	}
	sort.SliceStable(cs, func(a, b int) bool {
		x, y := cs[a], cs[b]
		if x.tier != y.tier {
			return x.tier < y.tier
		}
		if x.fav != y.fav {
			return x.fav
		}
		if x.band != y.band {
			return x.band < y.band
		}
		return better(idx.ps[x.i], idx.ps[y.i], pref)
	})
	var out []Piece
	seen := map[int32]bool{}
	for _, c := range cs {
		if len(out) == n {
			break
		}
		if g := idx.perf[c.i]; !seen[g] {
			seen[g] = true
			out = append(out, *idx.ps[c.i])
		}
	}
	return out
}
