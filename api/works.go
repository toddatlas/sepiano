package api

import (
	"net/http"
	"strconv"
)

// Browsing by composer and work (library/works.go; the owner, 2026-12-06:
// finding things in 50,000 pieces had become difficult).

// getComposers lists the composers, spellings brought together, the most
// pieces first.
func (s *Server) getComposers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"composers": s.Lib.Composers()})
}

// listWorks lists a composer's works (?composer=KEY), or the works a
// search names (?q=…), at most ?limit.
func (s *Server) listWorks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			fail(w, 400, "limit must be a number")
			return
		}
		limit = n
	}
	if q.Get("composer") == "" && q.Get("q") == "" {
		fail(w, 400, "give composer or q")
		return
	}
	writeJSON(w, 200, map[string]any{"works": s.Lib.Works(q.Get("composer"), q.Get("q"), limit)})
}

// getWork is one work, the sets it belongs to and, for a set, its works.
func (s *Server) getWork(w http.ResponseWriter, r *http.Request) {
	page, err := s.Lib.GetWork(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "no such work")
		return
	}
	writeJSON(w, 200, page)
}
