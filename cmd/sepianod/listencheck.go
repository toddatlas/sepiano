package main

// sepianod listen-check: a recording of the piano checked against the SE
// files it played (package listen; docs/LISTEN.md), on this computer. The
// files are joined in order, as an album or play list plays them.

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sepiano/library"
	"sepiano/listen"
	"sepiano/se"
)

func listenCheckCmd(args []string) int {
	fl := flag.NewFlagSet("sepianod listen-check", flag.ExitOnError)
	jsonOut := fl.String("json", "", "write the whole result to this file")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sepianod listen-check [-json FILE] RECORDING FILE.kb [FILE.kb ...]")
		fl.PrintDefaults()
	}
	fl.Parse(args)
	if fl.NArg() < 2 {
		fl.Usage()
		return 2
	}
	var perfs []*se.Performance
	var names []string
	for _, f := range fl.Args()[1:] {
		var p *se.Performance
		var err error
		if strings.HasSuffix(f, ".notes.json") {
			var found se.Found
			if found, err = readFound(f); err == nil {
				p, err = se.FromFound(found, se.Curves["disklavier"], time.Second, "")
			}
		} else {
			p, err = se.Load(f)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		perfs = append(perfs, p)
		names = append(names, strings.TrimSuffix(strings.TrimSuffix(filepath.Base(f), ".notes.json"), filepath.Ext(f)))
	}
	joined, starts, err := library.JoinPerformances(perfs, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var tracks []listen.Track
	for i := range perfs {
		end := joined.KB.End
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		tracks = append(tracks, listen.Track{Title: names[i], Start: float64(starts[i]) / se.TicksPerSecond, End: float64(end) / se.TicksPerSecond})
	}
	t0 := time.Now()
	samples, err := listen.Decode(context.Background(), fl.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	res := listen.Analyze(samples, listen.FromPerformance(joined, tracks))
	fmt.Printf("%s: %.0f s of recording, analysed in %.1f s\n", fl.Arg(0), res.Seconds, time.Since(t0).Seconds())
	fmt.Printf("heard %.1f%% of the notes; loudness follows the files at %.3f (median track)\n", 100*res.Heard, res.Loudness)
	for i, t := range res.Tracks {
		fmt.Printf("  %2d %-40.40s found %-5v at %7.2f s (strength %4.1f, drift %+.0f ppm): %d notes, %.1f%% heard, loudness %.3f, strike %+.1f ms, release %.0f ms (%d), pedal landing %.0f ms (%d)\n",
			i+1, t.Title, t.Found, t.AudioStart, t.Strength, t.DriftPPM, t.Notes, 100*float64(t.Heard)/float64(max(1, t.Notes)), t.Loudness, t.StrikeMs, t.ReleaseMs, t.Releases, t.LandingMs, t.Landings)
	}
	var flagged []string
	for _, k := range res.Keys {
		if len(k.Flags) > 0 {
			flagged = append(flagged, fmt.Sprintf("%s(%s: level %+.1f dB, strike %+.0f ms, release %+.0f ms, %d/%d heard)", noteName(k.Key), strings.Join(k.Flags, ","), k.LevelOff, k.StrikeOff, k.ReleaseOff, k.Heard, k.Notes))
		}
	}
	fmt.Printf("keys out of line with their neighbours: %d\n", len(flagged))
	for _, f := range flagged {
		fmt.Println("  " + f)
	}
	for _, p := range res.Pairs {
		c := p.Compare
		fmt.Printf("pair %d-%d: %d of %d/%d notes matched; files alike %.3f; heard alike %.3f; level %+.1f dB (spread %.1f); ranges %.1f / %.1f dB\n",
			p.A+1, p.B+1, c.Matched, c.NotesA, c.NotesB, c.FilesAlike, c.Level, c.LevelDiff, c.Spread, c.RangeA, c.RangeB)
	}
	if *jsonOut != "" {
		b, _ := json.Marshal(res)
		if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return 0
}
