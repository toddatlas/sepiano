package main

// sepianod manifest imports a list of MIDI files with their details: the
// "high quality" transcriptions the owner chose on 2026-11-28 (about
// 41,500; docs/LIBRARY-SCALE.md), listed by the conversions session in
// datasets/import/good_manifest.csv. Columns: file (relative to the
// datasets folder), source, grade, composer ("Surname, First"), title,
// movement, performer, minutes, quality, source_id, note.
//
// Each file is uploaded to the running sepianod, which converts it with the
// Disklavier curve and keeps the original; then its details are set. A
// piece already in the library (the same performance) keeps its own
// details. Movements of one work by one named performer become an album.
// The importer waits while the piano plays, records or runs a program, so
// the memory card is the player's.
//
// The e-Competition rows are left out (-sources): the 1,279 the library
// lacked were imported on 2026-11-26, and the other 389 are MAESTRO's
// performances in other cuts (121 matched by title, 268 with the same notes
// and timing), already in the library as MAESTRO pieces.

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"sepiano/library"
)

// manifestSources describes each source: its collection, licence and how its
// files were made.
var manifestSources = map[string]struct{ collection, licence, how string }{
	"PERiScoPe": {"PERiScoPe", "CC BY-NC-SA 4.0 (PianoCoRe, Borovik, TISMIR 2026); the transcriptions are for non-commercial research and educational purposes only: personal use",
		"transcribed by Transkun V2 for PianoCoRe"},
	"ATEPP": {"ATEPP", "CC BY 4.0 (ATEPP, Zhang et al., ISMIR 2022); transcribed from a commercial recording: personal use",
		"transcribed from a commercial recording"},
	"Aria-MIDI": {"Aria-MIDI", "CC BY-NC-SA 4.0 (Aria-MIDI, Bradshaw & Colton, 2025); may contain third-party material: personal use",
		"transcribed from a recording"},
	"GiantMIDI": {"GiantMIDI-Piano", "CC BY 4.0 (GiantMIDI-Piano, Kong et al., 2022); transcribed from YouTube recordings: personal use",
		"transcribed from a YouTube recording"},
}

type manifestRow struct {
	file, source, grade, composer, title, movement, performer, quality, sourceID, note string
	minutes                                                                            float64
}

func manifestCmd(args []string) int {
	fl := flag.NewFlagSet("sepianod manifest", flag.ExitOnError)
	server := fl.String("server", "http://127.0.0.1", "running sepianod to import into")
	root := fl.String("root", "", "the folder the manifest's file names start from (default: the manifest's folder's parent)")
	sources := fl.String("sources", "PERiScoPe,ATEPP,Aria-MIDI,GiantMIDI", "which sources, comma-separated")
	dry := fl.Bool("n", false, "list what would be imported, and import nothing")
	from := fl.Int("from", 0, "start at this item (after an interruption; items already there are passed over quickly anyway)")
	limit := fl.Int("limit", 0, "import at most this many items (0: all)")
	noWait := fl.Bool("no-wait", false, "do not wait while the piano plays")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sepianod manifest [-server URL] [-root DIR] [-sources LIST] [-n] [-from N] [-limit N] MANIFEST.csv")
		fl.PrintDefaults()
	}
	fl.Parse(args)
	if fl.NArg() != 1 {
		fl.Usage()
		return 2
	}
	file := fl.Arg(0)
	if *root == "" {
		*root = filepath.Dir(filepath.Dir(file))
	}
	want := map[string]bool{}
	for _, s := range strings.Split(*sources, ",") {
		want[strings.TrimSpace(s)] = true
	}
	rows, err := readManifest(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	items := manifestItems(rows, want)
	fmt.Printf("%d items of %d rows\n", len(items), len(rows))
	if *from > 0 && *from < len(items) {
		items = items[*from:]
	}
	if *limit > 0 && len(items) > *limit {
		items = items[:*limit]
	}
	if *dry {
		for _, it := range items {
			fmt.Printf("  %s | %v | %v | %v | %v %v\n", it.row.file, it.meta["composer"], it.meta["title"], it.meta["performer"], it.meta["album"], it.meta["track"])
		}
		return 0
	}
	base := strings.TrimRight(*server, "/")
	added, dups, failed := 0, 0, 0
	started := time.Now()
	for i, it := range items {
		if !*noWait {
			waitIdle(base)
		}
		data, err := os.ReadFile(filepath.Join(*root, filepath.FromSlash(it.row.file)))
		if err == nil {
			var dup bool
			_, dup, err = importNew(base, dsItem{label: it.row.file, files: []namedFile{{path.Base(it.row.file), data}}, curve: "disklavier", meta: it.meta})
			if dup {
				dups++
			}
		}
		switch {
		case err != nil:
			failed++
			fmt.Fprintf(os.Stderr, "%d %s: %v\n", *from+i, it.row.file, err)
		default:
			added++
		}
		if (i+1)%200 == 0 || i == len(items)-1 {
			el := time.Since(started)
			left := time.Duration(float64(el) / float64(i+1) * float64(len(items)-i-1))
			fmt.Printf("%s %d of %d (item %d): %d added, %d already there, %d failed; about %v to go\n",
				time.Now().Format("15:04:05"), i+1, len(items), *from+i+1, added-dups, dups, failed, left.Round(time.Minute))
		}
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func readManifest(file string) ([]manifestRow, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	if b, err := br.Peek(3); err == nil && string(b) == string(rune(0xFEFF)) {
		br.Discard(3) // the byte-order mark PowerShell writes
	}
	rd := csv.NewReader(br)
	head, err := rd.Read()
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.TrimSpace(h)] = i
	}
	for _, need := range []string{"file", "source", "grade", "composer", "title", "movement", "performer", "minutes", "quality", "source_id", "note"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("%s: no %q column", file, need)
		}
	}
	var rows []manifestRow
	for {
		r, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		g := func(k string) string { return strings.TrimSpace(r[col[k]]) }
		m, _ := strconv.ParseFloat(g("minutes"), 64)
		rows = append(rows, manifestRow{file: g("file"), source: g("source"), grade: g("grade"), composer: g("composer"),
			title: g("title"), movement: g("movement"), performer: g("performer"), quality: g("quality"),
			sourceID: g("source_id"), note: g("note"), minutes: m})
	}
	return rows, nil
}

type manifestItem struct {
	row  manifestRow
	meta map[string]any
}

// manifestComposer turns "Albéniz, Isaac" into the surname the library
// uses; several composers ("A, B / C, D") keep each surname.
func manifestComposer(s string) string {
	var out []string
	for _, p := range strings.Split(s, "/") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if sur, _, ok := strings.Cut(p, ","); ok {
			out = append(out, strings.TrimSpace(sur))
		} else {
			f := strings.Fields(p)
			out = append(out, f[len(f)-1])
		}
	}
	return strings.Join(out, " / ")
}

var leadingNumber = regexp.MustCompile(`^\s*(\d{1,3})\s*[.):]`)

// manifestItems describes each row. The movements of one work by one named
// performer, from one source, become an album, tracks in movement order.
func manifestItems(rows []manifestRow, want map[string]bool) []manifestItem {
	var items []manifestItem
	groups := map[string][]int{} // album key -> item indexes
	for _, r := range rows {
		src, ok := manifestSources[r.source]
		if !ok || !want[r.source] {
			continue
		}
		composer := manifestComposer(r.composer)
		title := r.title
		if r.movement != "" {
			title += ": " + r.movement
		}
		if title == "" {
			title = path.Base(r.file)
		}
		why := "notes found by software in a recording's audio (" + src.how + "; PianoCoRe grades it high quality): the pianist's timing, " +
			"loudness estimated from the sound (brought to this piano's own by the loudness map), pedals slowed for this piano as they play; now and then a wrong or missed note"
		note := src.collection + ": " + src.how + " (" + r.sourceID + ")."
		meta := map[string]any{
			"title": title, "collection": src.collection, "licence": src.licence,
			"captured_on": "Transcribed from audio", "instrument": "Audio transcription",
			"grade": library.GradeTranscribed, "grade_why": why, "notes": note,
		}
		if composer != "" {
			meta["composer"] = composer
		}
		if r.performer != "" {
			meta["performer"] = r.performer
		}
		items = append(items, manifestItem{row: r, meta: meta})
		if r.movement != "" && r.performer != "" && r.title != "" {
			k := r.source + "|" + r.composer + "|" + r.title + "|" + r.performer
			groups[k] = append(groups[k], len(items)-1)
		}
	}
	for _, idx := range groups {
		if len(idx) < 2 {
			continue
		}
		// A movement twice means several recordings of the work: no album
		// (the lists cannot tell which movements belong together).
		seen := map[string]bool{}
		several := false
		for _, i := range idx {
			m := strings.ToLower(items[i].row.movement)
			several = several || seen[m]
			seen[m] = true
		}
		if several {
			continue
		}
		// Tracks in movement order: by a leading number, else by name.
		sort.SliceStable(idx, func(a, b int) bool {
			ma, mb := items[idx[a]].row.movement, items[idx[b]].row.movement
			na, nb := movementNumber(ma), movementNumber(mb)
			if na != nb {
				return na < nb
			}
			return ma < mb
		})
		r := items[idx[0]].row
		album := r.title + " (" + r.performer + ", " + manifestSources[r.source].collection + ")"
		if c := manifestComposer(r.composer); c != "" {
			album = c + ": " + album
		}
		for t, i := range idx {
			items[i].meta["album"] = album
			items[i].meta["track"] = t + 1
		}
	}
	return items
}

func movementNumber(m string) int {
	if s := leadingNumber.FindStringSubmatch(m); s != nil {
		n, _ := strconv.Atoi(s[1])
		return n
	}
	return 1 << 20
}

// importNew uploads a piece and, if it is new, sets its details; a piece
// already in the library keeps its own.
func importNew(server string, it dsItem) (string, bool, error) {
	id, dup, err := uploadItem(server, it)
	if err != nil {
		return id, dup, err
	}
	if dup {
		// Already here. It keeps its details, unless it has none yet (an
		// import stopped between a piece's upload and its details).
		var p library.Piece
		resp, err := http.Get(server + "/api/v1/pieces/" + id)
		if err != nil {
			return id, dup, err
		}
		err = json.NewDecoder(resp.Body).Decode(&p)
		resp.Body.Close()
		if err != nil || p.Collection != "" {
			return id, dup, err
		}
	}
	b, _ := json.Marshal(it.meta)
	req, _ := http.NewRequest("PATCH", server+"/api/v1/pieces/"+id, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return id, false, err
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return id, false, fmt.Errorf("details: %s: %s", resp.Status, body)
	}
	return id, false, nil
}

// waitIdle waits while the piano plays, records or runs a program.
func waitIdle(server string) {
	for waited := false; ; waited = true {
		resp, err := http.Get(server + "/api/v1/status")
		if err != nil {
			return // the upload will say what is wrong
		}
		var st struct{ State string }
		json.NewDecoder(resp.Body).Decode(&st)
		resp.Body.Close()
		switch st.State {
		case "idle", "offline", "connecting", "fault", "":
			if waited {
				fmt.Printf("%s the piano is idle again: going on\n", time.Now().Format("15:04:05"))
			}
			return
		}
		if !waited {
			fmt.Printf("%s the piano is %s: waiting\n", time.Now().Format("15:04:05"), st.State)
		}
		time.Sleep(15 * time.Second)
	}
}
