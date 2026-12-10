package api

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"sepiano/library"
)

// The logo at the top of the app: an image the owner uploads (a maker's
// logo is theirs to put on their own piano's app; it is kept in the data
// folder, so it is in the data backups, and never in the code).
// Settings.HeaderLogo says one is there.

// MaxLogo is the largest logo taken.
const MaxLogo = 512 << 10

func (s *Server) logoPath() string { return filepath.Join(s.DataDir, "header-logo") }

// logoType is an image's content type, or "" if it is not one the app
// shows: PNG, JPEG, GIF, WebP or SVG.
func logoType(b []byte) string {
	switch t := http.DetectContentType(b); t {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return t
	}
	head := bytes.ToLower(b[:min(len(b), 1024)])
	if bytes.Contains(head, []byte("<svg")) {
		return "image/svg+xml"
	}
	return ""
}

func (s *Server) getLogo(w http.ResponseWriter, r *http.Request) {
	if s.DataDir == "" {
		fail(w, 404, "no logo")
		return
	}
	b, err := os.ReadFile(s.logoPath())
	if errors.Is(err, fs.ErrNotExist) {
		fail(w, 404, "no logo")
		return
	}
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	t := logoType(b)
	if t == "" {
		fail(w, 404, "no logo")
		return
	}
	w.Header().Set("Content-Type", t)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// An SVG opened on its own runs no script and loads nothing.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}

func (s *Server) putLogo(w http.ResponseWriter, r *http.Request) {
	if s.DataDir == "" {
		fail(w, 503, "no data folder")
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, MaxLogo+1))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if len(b) > MaxLogo {
		fail(w, 413, "the logo is too large (512 KB at most)")
		return
	}
	if len(b) == 0 || logoType(b) == "" {
		fail(w, 400, "not a picture the app can show (PNG, JPEG, GIF, WebP or SVG)")
		return
	}
	if err := library.WriteAtomic(s.logoPath(), b); err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.setHeaderLogo(w, true)
}

func (s *Server) deleteLogo(w http.ResponseWriter, r *http.Request) {
	if s.DataDir != "" {
		if err := os.Remove(s.logoPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fail(w, 500, err.Error())
			return
		}
	}
	s.setHeaderLogo(w, false)
}

func (s *Server) setHeaderLogo(w http.ResponseWriter, on bool) {
	set := s.Lib.Settings()
	set.HeaderLogo = on
	if err := s.Lib.SaveSettings(set); err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, set)
}
