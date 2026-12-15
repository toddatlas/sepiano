package library

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
)

// Rank orders the renderings of one performance for this piano: lower is
// better. The owner's instrument (the preferred one) comes first, then its
// variants (e.g. "Steinway_SED133291_2011NovTemp"), then any Steinway, then
// files made for no instrument in particular, then the rest: renderings for
// other pianos were adjusted to play well on those, not on a Steinway.
func Rank(instrument, preferred string) int {
	switch {
	case preferred != "" && strings.EqualFold(instrument, preferred):
		return 0
	case preferred != "" && strings.HasPrefix(strings.ToLower(instrument), strings.ToLower(preferred)):
		return 1
	case strings.HasPrefix(strings.ToLower(instrument), "steinway"):
		return 2
	case instrument == "":
		return 3
	}
	return 4
}

// rankKeys is Rank from a piece's keys, with the preferred instrument in
// lower case: no string is lowered for each comparison.
func rankKeys(k *pieceKeys, preferredLower string) int {
	switch {
	case preferredLower != "" && k.inst == preferredLower:
		return 0
	case preferredLower != "" && strings.HasPrefix(k.inst, preferredLower):
		return 1
	case strings.HasPrefix(k.inst, "steinway"):
		return 2
	case k.inst == "":
		return 3
	}
	return 4
}

// better reports whether a is the rendering to play rather than b
// (preferredLower: the preferred instrument in lower case). It reads only
// the pieces' keys, worked out once: it runs for every piece of every list
// and album.
func better(a, b *Piece, preferredLower string) bool {
	// A starred rendering is the owner's choice.
	if a.Favorite != b.Favorite {
		return a.Favorite
	}
	ka, kb := a.k(), b.k()
	if ra, rb := rankKeys(ka, preferredLower), rankKeys(kb, preferredLower); ra != rb {
		return ra < rb
	}
	// Prefer a file that describes itself, then the plain name over marked
	// copies ("_VAR1", "@HUNTING"), then a stable order.
	if ka.titled != kb.titled {
		return ka.titled
	}
	if ka.marked != kb.marked {
		return kb.marked
	}
	return a.ID < b.ID
}

// AlbumTrack is one track of an album, in its best rendering.
type AlbumTrack struct {
	Track      int   `json:"track"`
	Piece      Piece `json:"piece"`
	Renderings int   `json:"renderings"`
}

// Album is the pieces sharing an album name, in track order.
type Album struct {
	Name       string       `json:"name"`
	Favorite   bool         `json:"favorite"`
	Performer  string       `json:"performer"`
	Composer   string       `json:"composer"`
	DurationMs int64        `json:"duration_ms"`
	Tracks     []AlbumTrack `json:"tracks"`
	// Rank is the album's place in "Best first" (smaller is better): the
	// rank most of its pieces have (Piece.rank, tier and band), so an
	// album of this piano's own Zenph files comes before one transcribed.
	Rank int `json:"rank"`
}

// AlbumSummary is an album without its tracks.
type AlbumSummary struct {
	Name       string `json:"name"`
	Favorite   bool   `json:"favorite"`
	Performer  string `json:"performer"`
	Composer   string `json:"composer"`
	Tracks     int    `json:"tracks"`
	DurationMs int64  `json:"duration_ms"`
	Rank       int    `json:"rank"`
}

// Albums lists every album.
func (l *Library) Albums() []AlbumSummary {
	idx := l.albumIndex()
	fav := map[string]bool{}
	for _, n := range l.Favorites().Albums {
		fav[n] = true
	}
	out := make([]AlbumSummary, 0, len(idx.names))
	for _, n := range idx.names {
		a := idx.albums[n]
		out = append(out, AlbumSummary{Name: a.Name, Favorite: fav[a.Name], Performer: a.Performer, Composer: a.Composer,
			Tracks: len(a.Tracks), DurationMs: a.DurationMs, Rank: a.Rank})
	}
	return out
}

// Album returns one album with its tracks.
func (l *Library) Album(name string) (Album, error) {
	a, ok := l.albumIndex().albums[name]
	if !ok || len(a.Tracks) == 0 {
		return Album{}, ErrNotFound
	}
	out := *a
	out.Tracks = slices.Clone(a.Tracks)
	out.Favorite = slices.Contains(l.Favorites().Albums, a.Name)
	return out, nil
}

// albumIdx is every album, worked out in one pass over the library and kept
// until the library changes (a pass per album made the list slow once there
// are thousands of albums).
type albumIdx struct {
	gen    uint64
	pref   string
	albums map[string]*Album
	names  []string // sorted
}

func (l *Library) albumIndex() *albumIdx {
	pref := l.Settings().PreferredInstrument
	gen := l.generation()
	l.albMu.Lock()
	defer l.albMu.Unlock()
	if l.alb != nil && l.alb.gen == gen && l.alb.pref == pref {
		return l.alb
	}
	idx := &albumIdx{gen: gen, pref: pref, albums: map[string]*Album{}}
	l.mu.RLock()
	by := map[string][]*Piece{}
	for _, p := range l.pieces {
		// A hidden piece is out of its album too: an album holding an
		// older conversion of a track, hidden, plays the newer.
		if p.Album != "" && !p.Hidden && p.ReplacedBy == "" { // a replaced version gives its place to the one that replaced it
			by[p.Album] = append(by[p.Album], p)
		}
	}
	prefLower := strings.ToLower(pref)
	for name, ps := range by {
		a := buildAlbum(name, ps, prefLower)
		a.Rank = albumRank(a.Tracks, prefLower)
		idx.albums[name] = &a
		idx.names = append(idx.names, name)
	}
	l.mu.RUnlock()
	lower := make(map[string]string, len(idx.names))
	for _, n := range idx.names {
		lower[n] = strings.ToLower(n)
	}
	sort.Slice(idx.names, func(i, j int) bool { return lower[idx.names[i]] < lower[idx.names[j]] })
	l.alb = idx
	return idx
}

// albumRank is the rank most of the pieces an album plays have (each
// track's chosen rendering, not its other copies: Gould's Goldberg plays
// Zenph's Steinway files, not the Bösendorfer ones beside them): the
// middle one of their ranks (tier, then band), as tier*100+band.
func albumRank(tracks []AlbumTrack, prefLower string) int {
	if len(tracks) == 0 {
		return 0
	}
	r := make([]int, len(tracks))
	for i := range tracks {
		t, b := tracks[i].Piece.rank(prefLower)
		r[i] = t*100 + b
	}
	sort.Ints(r)
	return r[len(r)/2]
}

// buildAlbum makes album name from its pieces (prefLower: the preferred
// instrument in lower case).
func buildAlbum(name string, pieces []*Piece, prefLower string) Album {
	// One entry per track number, or per performance for unnumbered pieces.
	type slot struct {
		best  *Piece
		count int
	}
	slots := map[string]*slot{}
	for _, p := range pieces {
		key := fmt.Sprintf("%04d", p.Track)
		if p.Track == 0 {
			key = "9999 " + strings.ToLower(p.Title) + " " + p.PerfKey
		}
		s := slots[key]
		if s == nil {
			s = &slot{}
			slots[key] = s
		}
		s.count++
		if s.best == nil || better(p, s.best, prefLower) {
			s.best = p
		}
	}
	keys := make([]string, 0, len(slots))
	for k := range slots {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	a := Album{Name: name}
	performers, composers := map[string]int{}, map[string]int{}
	for _, k := range keys {
		s := slots[k]
		a.Tracks = append(a.Tracks, AlbumTrack{Track: s.best.Track, Piece: *s.best, Renderings: s.count})
		a.DurationMs += s.best.DurationMs
		performers[s.best.Performer]++
		composers[s.best.Composer]++
	}
	a.Performer, a.Composer = mostCommon(performers), mostCommon(composers)
	return a
}

func mostCommon(m map[string]int) string {
	best, n := "", 0
	for k, c := range m {
		if k != "" && (c > n || c == n && k < best) {
			best, n = k, c
		}
	}
	return best
}

// Playlist is an ordered list of pieces, made in the app or imported from
// a play list batch file ("play NAME" lines).
type Playlist struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Source string   `json:"source,omitempty"`
	Pieces []string `json:"pieces"`
}

// PlaylistSummary is a play list without its pieces.
type PlaylistSummary struct {
	ID         string `json:"id"`
	Favorite   bool   `json:"favorite"`
	Name       string `json:"name"`
	Source     string `json:"source,omitempty"`
	Tracks     int    `json:"tracks"`
	DurationMs int64  `json:"duration_ms"`
}

func (l *Library) playlistFile() string {
	return strings.TrimSuffix(l.settings, "settings.json") + "playlists.json"
}

func (l *Library) loadPlaylists() ([]Playlist, error) {
	b, err := os.ReadFile(l.playlistFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var out []Playlist
	return out, json.Unmarshal(b, &out)
}

func (l *Library) savePlaylists(ps []Playlist) error {
	b, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(l.playlistFile(), append(b, '\n'))
}

// Playlists lists the play lists, counting only pieces still in the library.
func (l *Library) Playlists() ([]PlaylistSummary, error) {
	l.plMu.Lock()
	ps, err := l.loadPlaylists()
	l.plMu.Unlock()
	if err != nil {
		return nil, err
	}
	fav := map[string]bool{}
	for _, id := range l.Favorites().Playlists {
		fav[id] = true
	}
	out := make([]PlaylistSummary, 0, len(ps))
	for _, p := range ps {
		pieces := l.present(p.Pieces)
		s := PlaylistSummary{ID: p.ID, Favorite: fav[p.ID], Name: p.Name, Source: p.Source, Tracks: len(pieces)}
		for _, x := range pieces {
			s.DurationMs += x.DurationMs
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// present returns the pieces of ids that are still in the library.
func (l *Library) present(ids []string) []Piece {
	l.mu.RLock()
	defer l.mu.RUnlock()
	var out []Piece
	for _, id := range ids {
		if p, ok := l.pieces[id]; ok {
			out = append(out, *p)
		}
	}
	return out
}

// GetPlaylist returns a play list and its pieces in order.
func (l *Library) GetPlaylist(id string) (Playlist, []Piece, error) {
	l.plMu.Lock()
	ps, err := l.loadPlaylists()
	l.plMu.Unlock()
	if err != nil {
		return Playlist{}, nil, err
	}
	for _, p := range ps {
		if p.ID == id {
			return p, l.present(p.Pieces), nil
		}
	}
	return Playlist{}, nil, ErrNotFound
}

// SavePlaylist creates (empty ID) or replaces a play list.
func (l *Library) SavePlaylist(p Playlist) (Playlist, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return Playlist{}, errors.New("a play list needs a name")
	}
	if p.Pieces == nil {
		p.Pieces = []string{}
	}
	l.plMu.Lock()
	defer l.plMu.Unlock()
	ps, err := l.loadPlaylists()
	if err != nil {
		return Playlist{}, err
	}
	if p.ID == "" {
		b := make([]byte, 6)
		rand.Read(b)
		p.ID = "pl" + fmt.Sprintf("%x", b)
		ps = append(ps, p)
	} else {
		found := false
		for i := range ps {
			if ps[i].ID == p.ID {
				ps[i], found = p, true
			}
		}
		if !found {
			return Playlist{}, ErrNotFound
		}
	}
	return p, l.savePlaylists(ps)
}

// DeletePlaylist removes a play list; its pieces stay.
func (l *Library) DeletePlaylist(id string) error {
	l.plMu.Lock()
	defer l.plMu.Unlock()
	ps, err := l.loadPlaylists()
	if err != nil {
		return err
	}
	for i := range ps {
		if ps[i].ID == id {
			return l.savePlaylists(append(ps[:i], ps[i+1:]...))
		}
	}
	return ErrNotFound
}

// AddToPlaylist appends pieces to play list id, skipping any already in it,
// and returns the list and how many it added.
func (l *Library) AddToPlaylist(id string, pieces []string) (Playlist, int, error) {
	l.plMu.Lock()
	defer l.plMu.Unlock()
	ps, err := l.loadPlaylists()
	if err != nil {
		return Playlist{}, 0, err
	}
	for i := range ps {
		if ps[i].ID != id {
			continue
		}
		have := map[string]bool{}
		for _, p := range ps[i].Pieces {
			have[p] = true
		}
		added := 0
		for _, p := range pieces {
			if p == "" || have[p] {
				continue
			}
			if _, err := l.Get(p); err != nil {
				return Playlist{}, 0, fmt.Errorf("no such piece: %s", p)
			}
			ps[i].Pieces = append(ps[i].Pieces, p)
			have[p] = true
			added++
		}
		if added > 0 {
			if err := l.savePlaylists(ps); err != nil {
				return Playlist{}, 0, err
			}
		}
		return ps[i], added, nil
	}
	return Playlist{}, 0, ErrNotFound
}
