package main

// sepianod rolls imports Terry Smythe's reproducing piano rolls: Ampico,
// Duo-Art and Welte, whose scans have the roll's expression worked out
// into MIDI velocities (the owner chose "Reproducing rolls only",
// 2026-11-28; docs/LIBRARIES.md, "Terry Smythe's reproducing rolls"). The
// 88-note rolls (one loudness), the organ rolls and the undescribed
// A-Rolls are left out.
//
// Each roll's details come from the text Terry Smythe put in the file
// (/title, /composer, /performer, /roll_number, /roll_type …), else from
// its file name. Left out, and listed by -n:
//   - a roll scanned twice (the same system and roll number): the copy
//     with fewer details;
//   - a roll already in the library from the holiday collection (the same
//     roll number), which keeps its details and star;
//   - a Welte red (T-100) roll SUPRA already has (the same roll number),
//     unless -welte-overlap keep;
//   - a "very heavy" roll for the solenoids (piano.MeasureWork), unless
//     -heavy: the owner decides those one by one.
// Each system is its own collection, so each gets its own loudness map.

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// rollSystems are the folders imported, by reproducing system.
var rollSystems = []struct{ folder, system, collection, capturedOn string }{
	{"ampico-without-mp3s", "Ampico", "Ampico rolls (Terry Smythe)", "Ampico reproducing roll"},
	{"duo-art", "Duo-Art", "Duo-Art rolls (Terry Smythe)", "Duo-Art reproducing roll"},
	{"welte", "Welte", "Welte rolls (Terry Smythe)", "Welte-Mignon reproducing roll"},
}

const smytheLicence = "Terry Smythe's roll scans (Internet Archive): for personal enjoyment, not commercial use"

type rollInfo struct {
	system, collection, capturedOn string
	file                           string // relative to the datasets folder
	title, subtitle                string
	composer, performer            string
	roll, rollType                 string
	detailed                       bool // the file had /title text
	data                           []byte
	work                           piano.Work
	skip                           string // why it is left out, if it is
	minutes                        float64
}

func rollsCmd(args []string) int {
	fl := flag.NewFlagSet("sepianod rolls", flag.ExitOnError)
	server := fl.String("server", "http://127.0.0.1", "running sepianod to import into")
	dry := fl.Bool("n", false, "survey: list every roll and what would happen to it, import nothing")
	out := fl.String("csv", "", "with -n: also write the survey to this CSV file")
	heavy := fl.Bool("heavy", false, "import very heavy rolls too")
	welte := fl.String("welte-overlap", "skip", "Welte rolls SUPRA already has: skip or keep")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sepianod rolls [-server URL] [-n [-csv FILE]] [-heavy] [-welte-overlap skip|keep] DATASETS")
		fl.PrintDefaults()
	}
	fl.Parse(args)
	if fl.NArg() != 1 {
		fl.Usage()
		return 2
	}
	dir := fl.Arg(0)
	rolls, err := surveyRolls(dir, *heavy, *welte == "keep")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	counts := map[string]int{}
	for _, r := range rolls {
		counts[r.system+": "+cmpOr(r.skip, "import")]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%5d  %s\n", counts[k], k)
	}
	if *dry {
		if *out != "" {
			if err := writeRollSurvey(*out, rolls); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		return 0
	}
	base := strings.TrimRight(*server, "/")
	added, dups, failed := 0, 0, 0
	for i, r := range rolls {
		if r.skip != "" {
			continue
		}
		waitIdle(base)
		_, dup, err := importNew(base, dsItem{label: r.file, files: []namedFile{{path.Base(r.file), r.data}}, curve: "disklavier", meta: rollMeta(r)})
		switch {
		case err != nil:
			failed++
			fmt.Fprintf(os.Stderr, "%s: %v\n", r.file, err)
		case dup:
			dups++
		default:
			added++
		}
		if (i+1)%100 == 0 || i == len(rolls)-1 {
			fmt.Printf("%s %d of %d: %d added, %d already there, %d failed\n", time.Now().Format("15:04:05"), i+1, len(rolls), added, dups, failed)
		}
	}
	fmt.Printf("done: %d added, %d already there, %d failed\n", added, dups, failed)
	if failed > 0 {
		return 1
	}
	return 0
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// surveyRolls reads every reproducing roll and decides which to import.
func surveyRolls(dir string, heavy, keepWelte bool) ([]*rollInfo, error) {
	downloads := filepath.Join(dir, "downloads")
	var rolls []*rollInfo
	for _, s := range rollSystems {
		folder := filepath.Join(downloads, "terrysmythe", "x", s.folder)
		entries, err := os.ReadDir(folder)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".mid") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(folder, e.Name()))
			if err != nil {
				return nil, err
			}
			r := describeRoll(b, e.Name())
			r.system, r.collection, r.capturedOn = s.system, s.collection, s.capturedOn
			r.file = "downloads/terrysmythe/x/" + s.folder + "/" + e.Name()
			r.data = b
			perf, err := se.FromMIDI(b, se.DefaultCurve, time.Second, "")
			if err != nil {
				r.skip = "unreadable: " + err.Error()
			} else {
				r.work = piano.MeasureWork(perf)
				r.minutes = perf.Duration().Minutes()
			}
			rolls = append(rolls, r)
		}
	}
	// A roll scanned twice: keep the copy with the most details.
	byRoll := map[string][]*rollInfo{}
	for _, r := range rolls {
		if r.roll != "" && r.skip == "" {
			k := r.system + "|" + r.roll
			byRoll[k] = append(byRoll[k], r)
		}
	}
	for _, rs := range byRoll {
		if len(rs) < 2 {
			continue
		}
		sort.SliceStable(rs, func(i, j int) bool {
			if rs[i].detailed != rs[j].detailed {
				return rs[i].detailed
			}
			return rs[i].file < rs[j].file
		})
		for _, r := range rs[1:] {
			r.skip = "scanned twice: " + path.Base(rs[0].file)
		}
	}
	// Already in the library from the holiday collection.
	holiday := map[string]bool{} // file, and system|roll
	if hr, hc, err := readCatalogue(filepath.Join(dir, "holiday", "holiday_catalog.csv"), "source", "file", "grade", "duplicate_of"); err == nil {
		for _, row := range hr {
			if row[hc["source"]] != "Terry Smythe rolls" || row[hc["duplicate_of"]] != "" || !strings.HasPrefix(row[hc["grade"]], "reproducing roll") {
				continue
			}
			holiday[row[hc["file"]]] = true
			h := describeRoll(nil, path.Base(row[hc["file"]]))
			for _, s := range rollSystems {
				if strings.Contains(row[hc["file"]], "/"+s.folder+"/") && h.roll != "" {
					holiday[s.system+"|"+h.roll] = true
				}
			}
		}
	}
	// SUPRA's Welte-Mignon (red) rolls, by number.
	supra := map[string]string{}
	if sr, sc, err := readCatalogue(filepath.Join(downloads, "supra", "catalog.csv"), "label", "title"); err == nil {
		for _, row := range sr {
			if n, ok := strings.CutPrefix(row[sc["label"]], "Welte-Mignon "); ok {
				supra[strings.ToUpper(strings.TrimSpace(n))] = row[sc["title"]]
			}
		}
	}
	for _, r := range rolls {
		switch {
		case r.skip != "":
		case holiday[r.file] || r.roll != "" && holiday[r.system+"|"+r.roll]:
			r.skip = "already in the library (holiday collection)"
		case r.system == "Welte" && !keepWelte && redWelte(r) && supra[r.roll] != "":
			r.skip = "SUPRA has this roll: " + supra[r.roll]
		case !heavy && r.work.Level == "very heavy":
			r.skip = "very heavy for the solenoids"
		}
	}
	return rolls, nil
}

// redWelte says whether a Welte roll is a red (T-100) one, SUPRA's kind.
func redWelte(r *rollInfo) bool {
	t := strings.ToLower(r.rollType)
	return t == "" || strings.Contains(t, "red") || strings.Contains(t, "t100") || strings.Contains(t, "t-100")
}

var rollFileNumber = regexp.MustCompile(`(?i)[ _-]+(\d{3,6} ?[a-z]{0,2})$`)

// describeRoll reads a roll's details from its text, else its file name.
func describeRoll(data []byte, name string) *rollInfo {
	r := &rollInfo{}
	fields := map[string]string{}
	var rollLine string
	for _, t := range midiTexts(data) {
		if k, v, ok := strings.Cut(t, ":"); ok && strings.HasPrefix(k, "/") {
			fields[strings.TrimPrefix(k, "/")] = oneSpace(v)
		} else if n, ok := strings.CutPrefix(t, "Roll Number "); ok {
			rollLine = n
		}
	}
	base := oneSpace(strings.ReplaceAll(strings.TrimSuffix(name, path.Ext(name)), "_", " "))
	fileTitle, fileRoll := smytheTitle(base)
	if fileRoll == "" {
		if m := rollFileNumber.FindStringSubmatchIndex(base); m != nil {
			fileTitle, fileRoll = strings.TrimSpace(base[:m[0]]), base[m[2]:m[3]]
		}
	}
	r.title = fields["title"]
	r.detailed = r.title != ""
	if r.title == "" {
		r.title = fileTitle
	}
	r.subtitle = fields["subtitle"]
	r.composer = fields["composer"]
	r.performer = personFirst(fields["performer"])
	if r.performer == "?" {
		r.performer = ""
	}
	r.rollType = fields["roll_type"]
	r.roll = cmpOr(fields["roll_number"], cmpOr(rollLine, fileRoll))
	r.roll = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(r.roll), " ", ""))
	if r.roll == "?" {
		r.roll = ""
	}
	return r
}

// personFirst turns "Stoessel, Albert" into "Albert Stoessel".
func personFirst(s string) string {
	// Several pianists ("Bauer, Harold & Gabrilowitsch, Ossip"), or another
	// name ("Farquar, Robert aka Milne, Frank"): each in turn.
	for _, sep := range []string{" & ", " aka "} {
		if parts := strings.Split(s, sep); len(parts) > 1 {
			for i, p := range parts {
				parts[i] = personFirst(p)
			}
			return strings.Join(parts, sep)
		}
	}
	if sur, first, ok := strings.Cut(s, ","); ok && strings.TrimSpace(first) != "" {
		return strings.TrimSpace(first) + " " + strings.TrimSpace(sur)
	}
	return strings.TrimSpace(s)
}

// rollMeta is a roll's details for the library.
func rollMeta(r *rollInfo) map[string]any {
	title := r.title
	if r.subtitle != "" && !strings.EqualFold(r.subtitle, title) {
		title += " (" + r.subtitle + ")"
	}
	note := "A " + r.system + " reproducing roll"
	if r.roll != "" {
		note += ", roll " + r.roll
	}
	if r.rollType != "" && r.rollType != "?" {
		note += " (" + r.rollType + ")"
	}
	note += ", scanned for Terry Smythe's archive, with the roll's expression worked out into loudness; in his words a very close approximation of the roll."
	if !r.detailed {
		note += " The scan carries no details: title from its file name."
	}
	meta := map[string]any{
		"title": title, "collection": r.collection, "licence": smytheLicence,
		"captured_on": r.capturedOn, "instrument": r.capturedOn,
		"grade": library.GradeRoll,
		"grade_why": "a reproducing piano roll (" + r.system + "), scanned with its expression worked out: the pianist's timing as punched, " +
			"loudness from the roll's expression code (brought to this piano's own by the loudness map); pedals slowed for this piano as it plays",
		"notes": note,
	}
	if r.composer != "" && r.composer != "?" {
		meta["composer"] = rollComposer(r.composer)
	}
	if r.performer != "" {
		meta["performer"] = r.performer
	}
	return meta
}

func writeRollSurvey(file string, rolls []*rollInfo) error {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Write([]string{"system", "file", "title", "composer", "performer", "roll", "roll_type", "details", "minutes",
		"workload", "avg_held", "held_10s", "longest_hold_s", "action"})
	for _, r := range rolls {
		details := "file name"
		if r.detailed {
			details = "roll text"
		}
		w.Write([]string{r.system, r.file, r.title, r.composer, r.performer, r.roll, r.rollType, details,
			fmt.Sprintf("%.1f", r.minutes), r.work.Level, fmt.Sprintf("%.1f", r.work.AvgHeld), fmt.Sprint(r.work.Held10s),
			fmt.Sprintf("%.0f", r.work.LongestHoldS), cmpOr(r.skip, "import")})
	}
	w.Flush()
	return os.WriteFile(file, append([]byte(bom), buf.Bytes()...), 0o644)
}

// midiTexts returns a MIDI file's text events (types 1 to 7), in order.
func midiTexts(data []byte) []string {
	var out []string
	if len(data) < 14 || string(data[:4]) != "MThd" {
		return nil
	}
	vlq := func(b []byte, i int) (int, int) {
		v := 0
		for i < len(b) {
			c := b[i]
			i++
			v = v<<7 | int(c&0x7f)
			if c&0x80 == 0 {
				break
			}
		}
		return v, i
	}
	p := 8 + int(binary.BigEndian.Uint32(data[4:8]))
	for p+8 <= len(data) {
		id, n := string(data[p:p+4]), int(binary.BigEndian.Uint32(data[p+4:p+8]))
		body := data[p+8 : min(p+8+n, len(data))]
		p += 8 + n
		if id != "MTrk" {
			continue
		}
		var status byte
		for i := 0; i < len(body); {
			if _, i = vlq(body, i); i >= len(body) {
				break
			}
			switch c := body[i]; {
			case c == 0xFF && i+1 < len(body):
				typ := body[i+1]
				l, j := vlq(body, i+2)
				end := min(j+l, len(body))
				if typ >= 1 && typ <= 7 {
					if t := strings.TrimSpace(string(body[j:end])); t != "" {
						out = append(out, t)
					}
				}
				i = end
				continue
			case c == 0xF0 || c == 0xF7:
				l, j := vlq(body, i+1)
				i = j + l
				continue
			case c&0x80 != 0:
				status = c
				i++
			}
			if k := status & 0xF0; k == 0xC0 || k == 0xD0 {
				i++
			} else {
				i += 2
			}
		}
	}
	return out
}

// rollComposer turns "Donaldson, Walter" into "Donaldson", the surname the
// library uses; "Ager & Dougherty" and "Chopin" stay as they are.
func rollComposer(s string) string {
	if sur, _, ok := strings.Cut(s, ","); ok && strings.TrimSpace(sur) != "" {
		return strings.TrimSpace(sur)
	}
	return strings.TrimSpace(s)
}
