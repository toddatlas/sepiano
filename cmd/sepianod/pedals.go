package main

// sepianod pedals: how pieces use the damper and soft pedals
// (piano.MeasurePedal), compared with the Zenph files made for SE pianos
// (docs/LIBRARIES.md, "Pedal depth"). For a library folder, by collection
// with the Zenph Steinway files apart; for an import manifest (the MIDI
// files as they were imported), by source; for SE or MIDI files, one line
// each. -csv writes every piece's figures.

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// zenphGroup names the Zenph Steinway files in the summary.
const zenphGroup = "Zenph Steinway (reference)"

// pedalPiece is one piece to measure.
type pedalPiece struct {
	group, id, title, composer, performer string
	load                                  func() (*se.Performance, error)
	converted                             bool // converted MIDI: the pedal map applies
}

func pedalsCmd(args []string) int {
	fl := flag.NewFlagSet("sepianod pedals", flag.ExitOnError)
	lib := fl.String("library", "", "a data folder (as sepianod's -data): every piece, by collection")
	manifest := fl.String("manifest", "", "an import manifest (sepianod manifest): its MIDI files, by source")
	root := fl.String("root", "", "with -manifest: the folder its file names start from (default: the manifest's folder's parent)")
	only := fl.String("collection", "", "only this collection or source (and the Zenph reference)")
	performer := fl.String("performer", "", "only pieces whose performer contains this")
	composer := fl.String("composer", "", "only pieces whose composer contains this")
	byPerformer := fl.Bool("by-performer", false, "group by collection and performer")
	csvOut := fl.String("csv", "", "write each piece's figures to this CSV file")
	mapped := fl.Bool("mapped", false, "measure converted pieces as they play: after the pedal map (piano.MapPedals) and the speed limit")
	check := fl.Bool("check", false, "with -mapped: check every converted pedal as it plays: from rest, no move faster than Wayne Stahnke's own (115 a sample), a jump faster than that slowed to a full stroke in about 80 ms (piano.CheckPlayedPedal)")
	curve := fl.String("curve", "disklavier", "velocity curve for MIDI files (disklavier, bosendorfer)")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sepianod pedals -library DIR | -manifest CSV [-root DIR] [-collection NAME] [-performer NAME] [-composer NAME] [-by-performer] [-csv FILE]\n       sepianod pedals [-curve NAME] FILE.kb|FILE.mid ...")
		fl.PrintDefaults()
	}
	fl.Parse(args)
	vc, ok := se.Curves[*curve]
	if !ok {
		fmt.Fprintf(os.Stderr, "no such curve %q\n", *curve)
		return 2
	}
	keep := func(group, perf, comp string) bool {
		if group == zenphGroup {
			return true
		}
		return (*only == "" || group == *only) &&
			(*performer == "" || strings.Contains(strings.ToLower(perf), strings.ToLower(*performer))) &&
			(*composer == "" || strings.Contains(strings.ToLower(comp), strings.ToLower(*composer)))
	}

	var items []pedalPiece
	switch {
	case *lib != "":
		l, err := library.Open(*lib)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		l.Each(func(p library.Piece) {
			group := p.Collection
			if library.ZenphSteinway(&p) {
				group = zenphGroup
			}
			if p.Hidden || group == "" || !keep(group, p.Performer, p.Composer) {
				return
			}
			dir, base, err := l.Files(p.ID)
			if err != nil {
				return
			}
			items = append(items, pedalPiece{group, p.ID, p.Title, p.Composer, p.Performer, func() (*se.Performance, error) {
				return loadPedals(filepath.Join(dir, base))
			}, piano.Converted(p.Grade) && p.Origin != library.OriginEdited})
		})
	case *manifest != "":
		rows, err := readManifest(*manifest)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if *root == "" {
			*root = filepath.Dir(filepath.Dir(*manifest))
		}
		for _, r := range rows {
			if !keep(r.source, r.performer, r.composer) {
				continue
			}
			file := filepath.Join(*root, filepath.FromSlash(r.file))
			title := r.title
			if r.movement != "" {
				title += ": " + r.movement
			}
			items = append(items, pedalPiece{r.source, r.sourceID, title, r.composer, r.performer, func() (*se.Performance, error) {
				b, err := os.ReadFile(file)
				if err != nil {
					return nil, err
				}
				return se.FromMIDI(b, vc, time.Second, "")
			}, true})
		}
	default:
		if fl.NArg() == 0 {
			fl.Usage()
			return 2
		}
		for _, f := range fl.Args() {
			items = append(items, pedalPiece{"files", "", filepath.Base(f), "", "", func() (*se.Performance, error) {
				switch strings.ToLower(filepath.Ext(f)) {
				case ".mid", ".midi":
					b, err := os.ReadFile(f)
					if err != nil {
						return nil, err
					}
					return se.FromMIDI(b, vc, time.Second, "")
				}
				return se.Load(strings.TrimSuffix(f, filepath.Ext(f)))
			}, isMIDI(f)})
		}
	}

	// Measure on every core.
	type result struct {
		it   pedalPiece
		d, s piano.PedalStats
		min  float64
		err  error
		bad  []string // -check: what is wrong as it plays
	}
	results := make([]result, len(items))
	var wg sync.WaitGroup
	next := make(chan int)
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				r := result{it: items[i]}
				perf, err := items[i].load()
				if err != nil {
					r.err = err
				} else {
					// As playback does: the pedal map and the speed limit for
					// converted pieces only; native SE files as recorded.
					var redrawn [2]bool
					if *mapped && items[i].converted {
						m := piano.MapPedals(perf)
						redrawn = [2]bool{m.Damper.Samples > 0, m.Soft.Samples > 0}
					}
					var given [2][]byte
					for k, ped := range []*se.Pedal{perf.Damper, perf.Soft} {
						if ped != nil {
							given[k] = append([]byte(nil), ped.Samples...)
						}
					}
					if *mapped && items[i].converted {
						piano.LimitPedals(perf, redrawn[0], redrawn[1])
					}
					if *check && items[i].converted {
						for k, ped := range []*se.Pedal{perf.Damper, perf.Soft} {
							if ped == nil {
								continue
							}
							if msg := piano.CheckPlayedPedal(given[k], ped.Samples, redrawn[k], false); msg != "" {
								r.bad = append(r.bad, []string{"damper", "soft pedal"}[k]+": "+msg)
							}
						}
					}
					r.d, r.s = piano.PieceDamper(perf), piano.PieceSoft(perf)
					if perf.Damper != nil {
						r.min = float64(len(perf.Damper.Samples)) * float64(se.DamperPeriod) / se.TicksPerSecond / 60
					}
				}
				results[i] = r
			}
		}()
	}
	for i := range items {
		if i > 0 && i%5000 == 0 {
			fmt.Fprintf(os.Stderr, "%d of %d…\n", i, len(items))
		}
		next <- i
	}
	close(next)
	wg.Wait()

	var w *csv.Writer
	if *csvOut != "" {
		f, err := os.Create(*csvOut)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer f.Close()
		w = csv.NewWriter(f)
		defer w.Flush()
		w.Write([]string{"group", "id", "title", "composer", "performer", "minutes",
			"damper_down", "damper_presses_per_min", "damper_onoff", "damper_p50", "damper_p90", "damper_peak25", "damper_peak50", "damper_peak75", "damper_hold50", "damper_hold_share", "damper_max",
			"soft_down", "soft_presses_per_min", "soft_p50", "soft_peak50", "soft_hold50", "soft_max",
			"damper_rest", "damper_half", "damper_stepped", "soft_rest", "soft_stepped"})
	}
	pools := map[string]*[2]piano.PedalPool{}
	failed := 0
	if len(items) <= 50 && *lib == "" && *manifest == "" {
		fmt.Println(pedalHeader)
	}
	for _, r := range results {
		if r.err != nil {
			fmt.Fprintf(os.Stderr, "%s %s: %v\n", r.it.id, r.it.title, r.err)
			failed++
			continue
		}
		group := r.it.group
		if *byPerformer && group != zenphGroup {
			group += " · " + r.it.performer
		}
		pp := pools[group]
		if pp == nil {
			pp = &[2]piano.PedalPool{}
			pools[group] = pp
		}
		pp[0].Add(r.d)
		pp[1].Add(r.s)
		if len(items) <= 50 && *lib == "" && *manifest == "" {
			fmt.Println(pedalLine(r.it.title, r.d, 1, 0, [3]int{}))
		}
		if w != nil {
			f1 := func(x float64) string { return strconv.FormatFloat(x, 'f', 3, 64) }
			i := strconv.Itoa
			d, s := r.d, r.s
			w.Write([]string{r.it.group, r.it.id, r.it.title, r.it.composer, r.it.performer, f1(r.min),
				f1(d.Down), f1(d.PressesPerMinute()), strconv.FormatBool(d.OnOff), i(d.Pressed[2]), i(d.Pressed[4]), i(d.Peak[0]), i(d.Peak[1]), i(d.Peak[2]), i(d.Hold[1]), f1(d.HoldShare), i(d.Max),
				f1(s.Down), f1(s.PressesPerMinute()), i(s.Pressed[2]), i(s.Peak[1]), i(s.Hold[1]), i(s.Max),
				i(d.DownRest()), f1(d.HalfShare()), strconv.FormatBool(d.Segmented()), i(s.DownRest()), strconv.FormatBool(s.Segmented())})
		}
	}
	fmt.Printf("%d pieces measured, %d failed\n", len(items)-failed, failed)
	if *check {
		bad := 0
		for _, r := range results {
			if len(r.bad) > 0 {
				bad++
				if bad <= 20 {
					fmt.Printf("  not within the limits: %s %s: %s\n", r.it.id, r.it.title, strings.Join(r.bad, "; "))
				}
			}
		}
		fmt.Printf("pedals as they play: %d of %d pieces within the limits\n", len(items)-failed-bad, len(items)-failed)
		failed += bad
	}
	printPools(pools)
	if failed > 0 {
		return 1
	}
	return 0
}

// loadPedals reads only a piece's pedal files (base.lp, base.sp): the
// notes are not needed here, and the library holds 2.5 GB of them.
func loadPedals(base string) (*se.Performance, error) {
	p := &se.Performance{}
	for _, f := range []struct {
		ext string
		dst **se.Pedal
	}{{".lp", &p.Damper}, {".sp", &p.Soft}} {
		b, err := os.ReadFile(base + f.ext)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if *f.dst, err = se.ParsePedal(b); err != nil {
			return nil, fmt.Errorf("%s: %w", f.ext, err)
		}
	}
	return p, nil
}

const pedalHeader = " down  presses/min  short lifts  press ms p25  p50  p75  pressed p10 p25 p50 p75 p90  peak p25 p50 p75  hold p25 p50 p75 (share)  rest  half  max  pieces (on/off)  piece depth p10 p50 p90  group"

func pedalLine(name string, s piano.PedalStats, pieces, onOff int, spread [3]int) string {
	return fmt.Sprintf("%4.0f%%  %11.1f  %10.0f%%  %12d %4d %4d  %11d %3d %3d %3d %3d  %8d %3d %3d  %8d %3d %3d (%3.0f%%)  %4d  %3.0f%%  %3d  %6d (%5d)  %15d %3d %3d  %s",
		s.Down*100, s.PressesPerMinute(), shortShare(s), s.Length[0], s.Length[1], s.Length[2], s.Pressed[0], s.Pressed[1], s.Pressed[2], s.Pressed[3], s.Pressed[4],
		s.Peak[0], s.Peak[1], s.Peak[2], s.Hold[0], s.Hold[1], s.Hold[2], s.HoldShare*100, s.DownRest(), s.HalfShare()*100, s.Max, pieces, onOff,
		spread[0], spread[1], spread[2], name)
}

func printPools(pools map[string]*[2]piano.PedalPool) {
	names := make([]string, 0, len(pools))
	for n := range pools {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if (names[i] == zenphGroup) != (names[j] == zenphGroup) {
			return names[i] == zenphGroup
		}
		return names[i] < names[j]
	})
	for k, label := range []string{"Damper", "Soft pedal"} {
		fmt.Printf("\n%s\n%s\n", label, pedalHeader)
		for _, n := range names {
			st, pieces, onOff := pools[n][k].Stats()
			fmt.Println(pedalLine(n, st, pieces, onOff, pools[n][k].Spread()))
		}
		fmt.Printf("\n%s: share of the time held still at each depth (bins of 16)\n", label)
		fmt.Print("               ")
		for b := range 16 {
			fmt.Printf("%4d", b*16)
		}
		fmt.Println()
		for _, n := range names {
			st, _, _ := pools[n][k].Stats()
			h := st.Histogram(true)
			fmt.Printf("%-14.14s ", n)
			for _, x := range h {
				fmt.Printf("%4.0f", x*100)
			}
			fmt.Println()
		}
	}
}

// shortShare is the share of the lifts lasting piano.SegmentLiftMs or less, in %.
func shortShare(s piano.PedalStats) float64 {
	if s.Lifts == 0 {
		return 0
	}
	return 100 * float64(s.ShortLifts) / float64(s.Lifts)
}

func isMIDI(f string) bool {
	switch strings.ToLower(filepath.Ext(f)) {
	case ".mid", ".midi":
		return true
	}
	return false
}
