package library

// Versions of a piece (docs/RECORDING-EDITOR.md, "Versions and replacing";
// the owner, 2026-12-15: "when we make an edit to a piece, we should ask if
// we should 'replace' the one in the playlist, and then simply save the
// older version ... allowing us to go backwards at any point").
//
// Every save in the editor makes a new version, a piece of its own whose
// files never change; the original is version 1 and never changes either.
// Saved with Replace, a version takes the place of the piece it was made
// from: its album and track, its star and every play list it is in; the
// piece it replaced is kept, marked ReplacedBy, out of the lists (as a
// hidden piece is) and listed under Versions. UseVersion puts any version
// back the same way.

import (
	"fmt"
	"sort"
	"strings"

	"sepiano/se"
)

// NewVersion says how a version is saved.
type NewVersion struct {
	Note      string // what was changed, in the owner's words (optional)
	Corrected bool   // the recording corrections are in its notes
	Replace   bool   // it takes the place of the piece it was made from
}

// VersionEntry is one version of a piece.
type VersionEntry struct {
	Piece  Piece `json:"piece"`
	Number int   `json:"number"` // 1: the original; then in the order they were saved
	// Current: not replaced, so it is in the lists (and in the albums and
	// play lists it was put in).
	Current bool `json:"current"`
	// InPlace: the version that holds the piece's place (album track, play
	// lists, star). Every other current version is a separate copy.
	InPlace bool `json:"in_place"`
}

// rootOf is the original a piece's versions belong to: VersionOf, or for
// a copy saved before versions, the top of its edited_from chain. The
// caller holds l.mu.
func (l *Library) rootOf(p *Piece) string {
	id := p.ID
	seen := map[string]bool{}
	for {
		q := l.pieces[id]
		if q == nil || seen[id] {
			return id
		}
		seen[id] = true
		if q.VersionOf != "" {
			return q.VersionOf
		}
		if q.EditedFrom == "" || l.pieces[q.EditedFrom] == nil {
			return id
		}
		id = q.EditedFrom
	}
}

// lineage is every piece belonging to root, the original first, then in
// the order they were added. The caller holds l.mu.
func (l *Library) lineage(root string) []*Piece {
	var out []*Piece
	for _, q := range l.pieces {
		if q.ID == root || ((q.VersionOf != "" || q.EditedFrom != "") && l.rootOf(q) == root) {
			out = append(out, q)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].ID == root) != (out[j].ID == root) {
			return out[i].ID == root
		}
		if !out[i].AddedAt.Equal(out[j].AddedAt) {
			return out[i].AddedAt.Before(out[j].AddedAt)
		}
		if out[i].Version != out[j].Version { // saved within the same second
			return out[i].Version < out[j].Version
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Versions lists the versions of the piece id belongs to.
func (l *Library) Versions(id string) ([]VersionEntry, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	p, ok := l.pieces[id]
	if !ok {
		return nil, ErrNotFound
	}
	root := l.rootOf(p)
	ps := l.lineage(root)
	here := l.inPlace(root)
	out := make([]VersionEntry, len(ps))
	for i, q := range ps {
		out[i] = VersionEntry{Piece: *q, Number: i + 1, Current: q.ReplacedBy == "", InPlace: q.ID == here}
	}
	return out, nil
}

// SaveVersion saves perf as a new version of from. It keeps from's title
// when it replaces it (a separate copy says "(edited)"), its details and
// its collection, and says in its notes which version it is and what was
// changed. If the library already holds the same performance (nothing was
// changed), that piece is returned with dup set and nothing moves.
func (l *Library) SaveVersion(from Piece, perf *se.Performance, v NewVersion) (Piece, bool, error) {
	l.mu.RLock()
	fp, ok := l.pieces[from.ID]
	if !ok {
		l.mu.RUnlock()
		return Piece{}, false, ErrNotFound
	}
	root := l.rootOf(fp)
	number := len(l.lineage(root)) + 1
	l.mu.RUnlock()

	title := from.Title
	if !v.Replace && !strings.HasSuffix(title, "(edited)") {
		title += " (edited)"
	}
	note := fmt.Sprintf("Version %d, edited from “%s”.", number, from.Title)
	if s := strings.TrimSpace(v.Note); s != "" {
		note = fmt.Sprintf("Version %d: %s", number, s)
	}
	p, dup, err := l.AddEdited(from, perf, EditedCopy{Title: title, Note: note, Corrected: v.Corrected})
	if err != nil || dup {
		return p, dup, err
	}
	l.mu.Lock()
	ptr, ok := l.pieces[p.ID]
	if !ok {
		l.mu.Unlock()
		return Piece{}, false, ErrNotFound
	}
	q := *ptr
	q.VersionOf, q.Version, q.AsDrawn = root, number, true
	// It stays in the piece's library (My CDs, YouTube …), with its words.
	q.Collection, q.CapturedOn, q.Licence, q.Curve = from.Collection, from.CapturedOn, from.Licence, from.Curve
	q.Keywords = append([]string(nil), from.Keywords...)
	if err := l.writeMeta(&q); err != nil {
		l.mu.Unlock()
		return Piece{}, false, err
	}
	*ptr = q
	l.mu.Unlock()
	if v.Replace {
		if err := l.Replace(from.ID, p.ID); err != nil {
			return Piece{}, false, err
		}
	}
	p, err = l.Get(p.ID)
	return p, false, err
}

// fillOldCopies gives an edited copy saved before versions (2026-12-15)
// the collection of the piece it was made from, with its details and
// words, as SaveVersion does now. Without it such a copy sat in no
// library and played with the loudness map of the converted pieces in no
// collection, measured from other pieces (the owner's edited Ständchen:
// its soft notes far too soft). It runs as the library opens and changes
// only copies with no collection whose original has one. The caller holds
// no lock (the library is not in use yet).
func (l *Library) fillOldCopies() (int, error) {
	n := 0
	for _, p := range l.pieces {
		if p.Origin != OriginEdited || p.AsDrawn || p.Collection != "" {
			continue
		}
		from := l.pieces[l.rootOf(p)]
		if from == nil || from == p || from.Collection == "" {
			continue
		}
		q := *p
		q.Collection, q.CapturedOn, q.Licence, q.Curve = from.Collection, from.CapturedOn, from.Licence, from.Curve
		if len(q.Keywords) == 0 {
			q.Keywords = append([]string(nil), from.Keywords...)
		}
		if err := l.writeMeta(&q); err != nil {
			return n, err
		}
		*p = q
		n++
	}
	return n, nil
}

// Replace puts newID in oldID's place: oldID's album and track, its star
// and every play list entry move to newID, and oldID is marked replaced
// (kept, out of the lists). Up next lives in the service, which moves it.
func (l *Library) Replace(oldID, newID string) error {
	if oldID == newID {
		return nil
	}
	l.mu.Lock()
	old, okOld := l.pieces[oldID]
	nw, okNew := l.pieces[newID]
	if !okOld || !okNew {
		l.mu.Unlock()
		return ErrNotFound
	}
	o, n := *old, *nw
	// A separate copy is titled "… (edited)"; in the piece's place it takes
	// the piece's own title, as a version saved with Replace does.
	if n.Title == o.Title+" (edited)" {
		n.Title = o.Title
		n.Locked = lockFields(n.Locked, "title")
	}
	if o.Album != "" {
		n.Album, n.Track = o.Album, o.Track
		n.Locked = lockFields(n.Locked, "album", "track")
	}
	if o.Favorite {
		n.Favorite, o.Favorite = true, false
	}
	n.ReplacedBy, o.ReplacedBy = "", newID
	if err := l.writeMeta(&n); err != nil {
		l.mu.Unlock()
		return err
	}
	*nw = n
	if err := l.writeMeta(&o); err != nil {
		l.mu.Unlock()
		return err
	}
	*old = o
	l.mu.Unlock()
	return l.repointPlaylists(oldID, newID)
}

// inPlace is the version that holds the piece's place (its album track,
// play lists and star): the original, or what replaced it, followed to the
// end. A separate copy, saved with "Keep both" or before versions existed,
// is listed but holds no place until it is put there. The caller holds
// l.mu.
func (l *Library) inPlace(root string) string {
	cur := root
	seen := map[string]bool{}
	for {
		q := l.pieces[cur]
		if q == nil || q.ReplacedBy == "" || seen[cur] || l.pieces[q.ReplacedBy] == nil {
			return cur
		}
		seen[cur] = true
		cur = q.ReplacedBy
	}
}

// UseVersion puts version id in the place of the version now holding it
// (inPlace): an older version going back, or a separate copy taking over
// (the owner's Ständchen copy, saved before versions: 2026-12-18, "Use this
// version" did nothing for it). It returns the piece, and the version it
// took the place of ("" if it held the place already).
func (l *Library) UseVersion(id string) (Piece, string, error) {
	l.mu.Lock()
	p, ok := l.pieces[id]
	if !ok {
		l.mu.Unlock()
		return Piece{}, "", ErrNotFound
	}
	if p.ReplacedBy != "" && l.pieces[p.ReplacedBy] == nil {
		// What replaced it is gone: this one is in use again.
		q := *p
		q.ReplacedBy = ""
		if err := l.writeMeta(&q); err != nil {
			l.mu.Unlock()
			return Piece{}, "", err
		}
		*p = q
	}
	cur := l.inPlace(l.rootOf(p))
	l.mu.Unlock()
	if cur == id {
		p, err := l.Get(id)
		return p, "", err
	}
	if err := l.Replace(cur, id); err != nil {
		return Piece{}, "", err
	}
	got, err := l.Get(id)
	return got, cur, err
}

// repointPlaylists changes oldID to newID in every play list.
func (l *Library) repointPlaylists(oldID, newID string) error {
	l.plMu.Lock()
	defer l.plMu.Unlock()
	ps, err := l.loadPlaylists()
	if err != nil {
		return err
	}
	changed := false
	for i := range ps {
		for j, id := range ps[i].Pieces {
			if id == oldID {
				ps[i].Pieces[j] = newID
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	return l.savePlaylists(ps)
}

func lockFields(locked []string, fields ...string) []string {
	for _, f := range fields {
		found := false
		for _, g := range locked {
			if g == f {
				found = true
				break
			}
		}
		if !found {
			locked = append(locked, f)
		}
	}
	return locked
}
