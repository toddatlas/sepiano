package listen

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// What is what was playing when a recording was made: a piece, an album or
// a play list (from track Start, 0-based).
type What struct {
	Kind  string `json:"kind"` // piece, album or playlist
	ID    string `json:"id"`   // the piece or play list id, or the album name
	Title string `json:"title"`
	Start int    `json:"start,omitempty"`
}

// Recording is one recording of the piano, kept on the Pi.
type Recording struct {
	ID      string    `json:"id"`
	Label   string    `json:"label,omitempty"` // the owner's words: "iPhone, 2 m, lid open"
	File    string    `json:"file"`            // the name it was uploaded as
	Size    int64     `json:"size"`
	Added   time.Time `json:"added"`
	What    What      `json:"what"`
	Status  string    `json:"status"` // queued, analysing, done, failed
	Error   string    `json:"error,omitempty"`
	Seconds float64   `json:"seconds,omitempty"`
	// From the result, for lists: the share of notes heard, how the
	// loudness follows the files, the tracks found and pairs.
	Heard    float64 `json:"heard,omitempty"`
	Loudness float64 `json:"loudness,omitempty"`
	Tracks   int     `json:"tracks,omitempty"`
	Found    int     `json:"found,omitempty"`
	Pairs    int     `json:"pairs,omitempty"`
	// A recording of the calibration test, and its keys flagged.
	Calibration bool `json:"calibration,omitempty"`
	Flagged     int  `json:"flagged,omitempty"`
	// Version is the analysis's (ResultVersion) that made its result: an
	// older one is analysed again (Stale).
	Version int `json:"result_version,omitempty"`
}

// Stale says whether a recording's result was made by an older analysis.
func (r Recording) Stale() bool { return r.Status == Done && r.Version < ResultVersion }

// Requeue queues again the recordings left analysing (the service stopped
// during one) and those analysed by an older analysis. It returns how many.
func (s *Store) Requeue() int {
	n := 0
	for _, rec := range s.List() {
		if rec.Status == Analysing || rec.Stale() {
			if _, err := s.Update(rec.ID, func(r *Recording) { r.Status = Queued }); err == nil {
				n++
			}
		}
	}
	return n
}

// Statuses.
const (
	Queued    = "queued"
	Analysing = "analysing"
	Done      = "done"
	Failed    = "failed"
)

// AudioExts are the files a recording may be: what FFmpeg reads from an
// iPhone (Voice Memos, the camera), a PC or a recorder.
var AudioExts = map[string]bool{".m4a": true, ".mp4": true, ".mov": true, ".wav": true, ".flac": true, ".mp3": true,
	".aac": true, ".caf": true, ".aif": true, ".aiff": true, ".ogg": true, ".opus": true, ".webm": true, ".3gp": true}

// MaxUpload is the largest recording taken (about three hours of iPhone
// lossless audio, or an hour of video).
const MaxUpload = 2 << 30

// ErrNotFound is a recording that is not there.
var ErrNotFound = errors.New("no such recording")

// Store keeps recordings in a folder: each in its own folder, with its
// details (recording.json), the audio as uploaded (audio.EXT), and its
// result (result.json).
type Store struct {
	Dir string
	mu  sync.Mutex
}

func (s *Store) dir(id string) string { return filepath.Join(s.Dir, id) }

func validID(id string) bool {
	if len(id) < 3 || len(id) > 40 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// Add keeps a new recording: its audio read from audio (at most MaxUpload
// bytes) and its details. It starts queued for analysis.
func (s *Store) Add(r Recording, audio io.Reader) (Recording, error) {
	ext := strings.ToLower(filepath.Ext(r.File))
	if !AudioExts[ext] {
		return r, fmt.Errorf("not an audio or video file this can read: %q", r.File)
	}
	b := make([]byte, 6)
	rand.Read(b)
	r.ID = "ls" + hex.EncodeToString(b)
	r.Added = time.Now().UTC().Truncate(time.Second)
	r.Status = Queued
	d := s.dir(r.ID)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return r, err
	}
	path := filepath.Join(d, "audio"+ext)
	f, err := os.Create(path + ".part")
	if err != nil {
		return r, err
	}
	n, err := io.Copy(f, io.LimitReader(audio, MaxUpload+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > MaxUpload {
		err = fmt.Errorf("the recording is larger than %d GB", MaxUpload>>30)
	}
	if err == nil && n == 0 {
		err = errors.New("the recording is empty")
	}
	if err != nil {
		os.RemoveAll(d)
		return r, err
	}
	if err := os.Rename(path+".part", path); err != nil {
		os.RemoveAll(d)
		return r, err
	}
	r.Size = n
	if err := s.put(r); err != nil {
		os.RemoveAll(d)
		return r, err
	}
	return r, nil
}

func (s *Store) put(r Recording) error {
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return err
	}
	p := filepath.Join(s.dir(r.ID), "recording.json")
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// Get returns a recording's details.
func (s *Store) Get(id string) (Recording, error) {
	var r Recording
	if !validID(id) {
		return r, ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(s.dir(id), "recording.json"))
	if errors.Is(err, os.ErrNotExist) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}

// Update changes a recording's details under the store's lock.
func (s *Store) Update(id string, change func(*Recording)) (Recording, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.Get(id)
	if err != nil {
		return r, err
	}
	change(&r)
	return r, s.put(r)
}

// List returns every recording, newest first.
func (s *Store) List() []Recording {
	entries, _ := os.ReadDir(s.Dir)
	out := []Recording{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if r, err := s.Get(e.Name()); err == nil {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Added.After(out[j].Added) })
	return out
}

// Audio is the path of a recording's audio.
func (s *Store) Audio(id string) (string, error) {
	r, err := s.Get(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.dir(id), "audio"+strings.ToLower(filepath.Ext(r.File))), nil
}

// Played is where a recording's "what played" is kept once worked out
// (played.kb/.lp/.sp, the joined performance as the piano got it, and
// played.json, its tracks), so a later analysis checks it against the same
// performance, whatever playback's settings have become since.
func (s *Store) Played(id string) (base, tracks string) {
	return filepath.Join(s.dir(id), "played"), filepath.Join(s.dir(id), "played.json")
}

// Result returns a recording's result (nil if there is none yet).
func (s *Store) Result(id string) (*Result, error) {
	if !validID(id) {
		return nil, ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(s.dir(id), "result.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var res Result
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// SaveResult keeps a recording's result and marks it done.
func (s *Store) SaveResult(id string, res Result) (Recording, error) {
	b, err := json.Marshal(res)
	if err != nil {
		return Recording{}, err
	}
	p := filepath.Join(s.dir(id), "result.json")
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return Recording{}, err
	}
	if err := os.Rename(p+".tmp", p); err != nil {
		return Recording{}, err
	}
	return s.Update(id, func(r *Recording) {
		r.Status, r.Error = Done, ""
		r.Version = res.Version
		r.Seconds, r.Heard, r.Loudness = res.Seconds, res.Heard, res.Loudness
		r.Tracks, r.Found, r.Pairs = len(res.Tracks), 0, len(res.Pairs)
		r.Calibration, r.Flagged = res.Calibration != nil, 0
		if res.Calibration != nil {
			r.Flagged = res.Calibration.Flagged
		}
		for _, t := range res.Tracks {
			if t.Found {
				r.Found++
			}
		}
	})
}

// Delete removes a recording and everything kept with it.
func (s *Store) Delete(id string) error {
	if _, err := s.Get(id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.RemoveAll(s.dir(id))
}
