package main

// sepianod scores sets each transcription's Score (library.Piece.Score):
// PianoCoRe's probability that it is of high quality, which orders the
// transcriptions within "Best first" (docs/LIBRARY-SCALE.md). From
// downloads/pianocore/periscope_catalog.csv (PERiScoPe, by performance id)
// and grades_for_our_files.csv (ATEPP, Aria-MIDI and GiantMIDI files).
// Only pieces whose score differs are changed; it waits while the piano
// plays.

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"sepiano/library"
)

func scoresCmd(args []string) int {
	fl := flag.NewFlagSet("sepianod scores", flag.ExitOnError)
	server := fl.String("server", "http://127.0.0.1", "running sepianod")
	dry := fl.Bool("n", false, "count what would change, change nothing")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sepianod scores [-server URL] [-n] DATASETS")
		fl.PrintDefaults()
	}
	fl.Parse(args)
	if fl.NArg() != 1 {
		fl.Usage()
		return 2
	}
	pc := filepath.Join(fl.Arg(0), "downloads", "pianocore")
	// collection -> source name -> score
	scores := map[string]map[string]float64{"PERiScoPe": {}, "ATEPP": {}, "Aria-MIDI": {}, "GiantMIDI-Piano": {}}
	rows, col, err := readCatalogue(filepath.Join(pc, "periscope_catalog.csv"), "performance_id", "prob_high_quality")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	for _, r := range rows {
		if s, err := strconv.ParseFloat(r[col["prob_high_quality"]], 64); err == nil {
			scores["PERiScoPe"][r[col["performance_id"]]] = s
		}
	}
	rows, col, err = readCatalogue(filepath.Join(pc, "grades_for_our_files.csv"), "our_file", "source", "prob_high_quality")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	collectionOf := map[string]string{"ATEPP": "ATEPP", "Aria-MIDI": "Aria-MIDI", "GiantMIDI": "GiantMIDI-Piano", "GiantMIDI-Piano": "GiantMIDI-Piano"}
	for _, r := range rows {
		c := collectionOf[r[col["source"]]]
		s, err := strconv.ParseFloat(r[col["prob_high_quality"]], 64)
		if c == "" || err != nil {
			continue
		}
		f := path.Base(r[col["our_file"]])
		scores[c][strings.TrimSuffix(f, path.Ext(f))] = s
	}
	base := strings.TrimRight(*server, "/")
	changed, same, unknown, failed := 0, 0, 0, 0
	for c, byName := range scores {
		resp, err := http.Get(base + "/api/v1/pieces?view=rows&each=1&hidden=all&limit=0&collection=" + url.QueryEscape(c))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		var page library.Page
		err = json.NewDecoder(resp.Body).Decode(&page)
		resp.Body.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, c+":", err)
			return 1
		}
		n := 0
		for _, r := range page.Rows {
			p := r.Piece
			s, ok := byName[p.SourceName]
			switch {
			case !ok:
				unknown++
				continue
			case p.Score == s:
				same++
				continue
			}
			n++
			if *dry {
				continue
			}
			waitIdle(base)
			if err := patchPiece(base+"/api/v1", p.ID, map[string]any{"score": s}); err != nil {
				failed++
				fmt.Fprintf(os.Stderr, "%s %s: %v\n", c, p.SourceName, err)
				continue
			}
			changed++
			if changed%1000 == 0 {
				fmt.Printf("%d scores set\n", changed)
			}
		}
		fmt.Printf("%s: %d pieces, %d to set\n", c, len(page.Rows), n)
	}
	fmt.Printf("done: %d set, %d already right, %d with no score, %d failed\n", changed, same, unknown, failed)
	if failed > 0 {
		return 1
	}
	return 0
}
