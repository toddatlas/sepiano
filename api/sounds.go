package api

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// The piano sound for hearing edits in the browser (docs/PIANO-SOUND.md):
// sample sets kept in the data folder's sounds/ (never in the repository;
// VCSL's Steinway B, CC0), one folder per set, with NoSus/ (each sampled
// note, pedal up) and Rel/ (key-release noises). The browser plays them;
// the Pi only serves the files.

// soundExt are the files a set may serve.
var soundExt = map[string]string{".m4a": "audio/mp4", ".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".wav": "audio/wav"}

func (s *Server) soundRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/sounds", s.listSounds)
	m.HandleFunc("GET /sounds/{set}/{part}/{file}", s.soundFile)
}

func (s *Server) soundsDir() string { return filepath.Join(s.DataDir, "sounds") }

// soundSet is one set of samples: its notes (pedal up) and releases, as
// file names, for the browser to map to keys and layers.
type soundSet struct {
	Name     string   `json:"name"`
	Notes    []string `json:"notes"`
	Releases []string `json:"releases"`
}

// listSounds says which sample sets are present: none until fetched.
func (s *Server) listSounds(w http.ResponseWriter, r *http.Request) {
	out := []soundSet{}
	if s.DataDir != "" {
		sets, _ := os.ReadDir(s.soundsDir())
		for _, e := range sets {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			set := soundSet{Name: e.Name(), Notes: soundFiles(filepath.Join(s.soundsDir(), e.Name(), "NoSus")),
				Releases: soundFiles(filepath.Join(s.soundsDir(), e.Name(), "Rel"))}
			if len(set.Notes) > 0 {
				out = append(out, set)
			}
		}
	}
	writeJSON(w, 200, map[string]any{"sets": out})
}

func soundFiles(dir string) []string {
	var names []string
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if _, ok := soundExt[strings.ToLower(filepath.Ext(e.Name()))]; ok && e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if names == nil {
		names = []string{}
	}
	return names
}

// soundFile serves one sample, read-only. The files never change, so the
// browser keeps them (a year); only the set's two folders and the audio
// types are served, never a listing or anything else in the data folder.
func (s *Server) soundFile(w http.ResponseWriter, r *http.Request) {
	set, part, file := r.PathValue("set"), r.PathValue("part"), r.PathValue("file")
	ct, ok := soundExt[strings.ToLower(path.Ext(file))]
	if s.DataDir == "" || !ok || (part != "NoSus" && part != "Rel") || !safeName(set) || !safeName(file) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(s.soundsDir(), set, part, file))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, file, st.ModTime(), f)
}

// safeName is a single path element: no separators, no "..", not hidden.
func safeName(s string) bool {
	return s != "" && !strings.HasPrefix(s, ".") && !strings.ContainsAny(s, `/\:`) && s == filepath.Base(s)
}
