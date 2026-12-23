package main

// sepianod audio: recordings (a ripped CD, WAV/FLAC/MP3 files) to pieces
// the piano plays (docs/AUDIO.md). On the PC: each recording is transcribed
// by Transkun (a Python tool in its own folder), and its notes are kept
// beside it as Transkun found them, before any MIDI (transkun_notes.py;
// once: a recording transcribed before is not done again). They become SE
// files directly (se.FromFound: times and loudness rounded once, to the SE
// scales) and join the piano's library as an album, graded "transcribed".
// The audio and the notes stay on the PC; only the piece goes to the Pi.
// On the Pi it plays through the loudness map and the speed limits like
// the other transcriptions.

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"sepiano/library"
	"sepiano/piano"
	"sepiano/se"
)

// audioExts are the recordings sepianod audio takes.
var audioExts = map[string]bool{".wav": true, ".flac": true, ".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".opus": true, ".wma": true, ".aiff": true, ".aif": true}

// albumInfo is a ripped CD's details (album.json beside its tracks, written
// by Convert-CD.ps1, or by hand): what the folder name and the file names
// cannot tell.
type albumInfo struct {
	Album     string   `json:"album"`
	Performer string   `json:"performer"`
	Composer  string   `json:"composer"`
	Year      string   `json:"year"`
	Tracks    []string `json:"tracks"` // titles, in order (optional)
	// Where the audio came from (Convert-YouTube.ps1: the link), for the
	// whole album or, in Sources, one per track in order.
	Source  string   `json:"source"`
	Sources []string `json:"sources"`
	// Note goes into every piece's notes as it is (how a track was put
	// together, say).
	Note string `json:"note"`
}

// sourceOf is where track n's audio came from, if album.json says.
func (a albumInfo) sourceOf(track int) string {
	if track >= 1 && track <= len(a.Sources) && a.Sources[track-1] != "" {
		return a.Sources[track-1]
	}
	return a.Source
}

func audioCmd(args []string) int {
	fl := flag.NewFlagSet("sepianod audio", flag.ExitOnError)
	server := fl.String("server", "http://raspberrypi.local", "the piano service to add the pieces to")
	python := fl.String("python", defaultPython(), "Transkun's Python (python.exe in the environment Transkun is installed in)")
	album := fl.String("album", "", "album name (default: album.json's, else the folder's name)")
	performer := fl.String("performer", "", "the pianist (default: album.json's)")
	composer := fl.String("composer", "", "the composer (default: album.json's)")
	collection := fl.String("collection", "My CDs (transcribed)", "the library collection the pieces join")
	device := fl.String("device", "cpu", "where Transkun runs: cpu (or cuda on a PC with an NVIDIA card)")
	again := fl.Bool("again", false, "transcribe again even where a transcription (.notes.json) exists")
	only := fl.Bool("transcribe-only", false, "transcribe, but add nothing to the piano")
	dry := fl.Bool("n", false, "list what would be done, and do nothing")
	check := fl.Bool("check", false, "review only: report unreadable stretches in each ripped track and the densest burst of notes in each transcription; change nothing")
	noWait := fl.Bool("no-wait", false, "do not wait while the piano plays before adding a piece")
	force := fl.Bool("force", false, "add a transcription even with bursts of notes no pianist plays (damaged audio)")
	keepFLAC := fl.Bool("flac", true, "keep each ripped WAV as FLAC once it is transcribed (lossless, about half the size; checked to give the very same audio before the WAV is removed)")
	replace := fl.Bool("replace", false, "replace earlier conversions of these recordings on the piano (the same album and file): "+
		"the new piece takes the earlier one's details as corrected there, and the earlier one moves to an album of its own, hidden")
	gapCheck := fl.Bool("gaps", true, "set aside WAV files with stretches a CD drive could not read (exact digital silence or a stuck sound inside the music); "+
		"-gaps=false for audio that may hold real digital silence, as a video of several pieces can")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sepianod audio [-server URL] [-album NAME] [-performer NAME] [-composer NAME] [-collection NAME] [-transcribe-only] FOLDER|FILE ...")
		fl.PrintDefaults()
	}
	fl.Parse(args)
	if fl.NArg() == 0 {
		fl.Usage()
		return 2
	}

	type job struct {
		file  string
		info  albumInfo
		track int
		title string
	}
	var jobs []job
	for _, a := range fl.Args() {
		st, err := os.Stat(a)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		var files []string
		dir := filepath.Dir(a)
		if st.IsDir() {
			dir = a
			ents, err := os.ReadDir(a)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			stems := map[string]int{} // one recording per name: its WAV before its FLAC
			for _, e := range ents {
				name := strings.ToLower(e.Name())
				if e.IsDir() || !audioExts[filepath.Ext(name)] || strings.Contains(name, ".unreadable.") { // set aside: not a recording to convert
					continue
				}
				f := filepath.Join(a, e.Name())
				stem := strings.TrimSuffix(name, filepath.Ext(name))
				if i, ok := stems[stem]; ok {
					// A WAV and its FLAC (compressing it was cut off): the WAV,
					// which is compressed again.
					if filepath.Ext(name) == ".wav" {
						files[i] = f
					}
					continue
				}
				stems[stem] = len(files)
				files = append(files, f)
			}
			sort.Slice(files, func(i, j int) bool { return trackSortKey(files[i]) < trackSortKey(files[j]) })
		} else {
			files = []string{a}
		}
		info := readAlbumInfo(dir)
		if *album != "" {
			info.Album = *album
		}
		if info.Album == "" {
			info.Album = filepath.Base(dir)
		}
		if *performer != "" {
			info.Performer = *performer
		}
		if *composer != "" {
			info.Composer = *composer
		}
		if info.Performer == "" {
			// "Artist - Album", as the CD ripper names its folders.
			if p, al, ok := strings.Cut(filepath.Base(dir), " - "); ok && *album == "" && readAlbumInfo(dir).Album == "" {
				info.Performer, info.Album = strings.TrimSpace(p), strings.TrimSpace(al)
			}
		}
		for i, f := range files {
			n, title := trackOfName(f)
			if n == 0 {
				n = i + 1
			}
			if n-1 < len(info.Tracks) && strings.TrimSpace(info.Tracks[n-1]) != "" {
				title = info.Tracks[n-1]
			}
			jobs = append(jobs, job{file: f, info: info, track: n, title: title})
		}
	}
	if len(jobs) == 0 {
		fmt.Fprintln(os.Stderr, "no recordings found (WAV, FLAC, MP3, M4A, OGG …)")
		return 1
	}
	if *dry {
		for _, j := range jobs {
			fmt.Printf("  %2d  %-40s  %s | %s | %s\n", j.track, j.title, j.info.Album, j.info.Performer, filepath.Base(j.file))
		}
		return 0
	}
	if *check {
		// Review only: what the checks before transcribing and before
		// adding would find, for every recording; nothing is changed.
		bad := 0
		for _, j := range jobs {
			line := fmt.Sprintf("  %2d  %-40.40s", j.track, j.title)
			if strings.EqualFold(filepath.Ext(j.file), ".wav") {
				gaps, err := unreadableGaps(j.file)
				switch {
				case err != nil:
					line += "  audio: " + err.Error()
				case len(gaps) > 0:
					var where []string
					for _, g := range gaps {
						where = append(where, fmt.Sprintf("%s to %s", clock(g[0]), clock(g[1])))
					}
					line += "  UNREADABLE at " + strings.Join(where, ", ")
					bad++
				default:
					line += "  audio clean"
				}
			}
			if found, err := readFound(notesPath(j.file)); err == nil {
				n, at := noteBurst(found)
				line += fmt.Sprintf("; densest: %d notes in 0.1 s at %s", n, clock(at))
				if n > maxBurst {
					line += " TOO DENSE"
					bad++
				}
			}
			fmt.Println(line)
		}
		if bad > 0 {
			return 1
		}
		return 0
	}
	if _, err := os.Stat(*python); err != nil {
		fmt.Fprintf(os.Stderr, "Transkun's Python not found at %s (docs/AUDIO.md: install it, or give -python)\n", *python)
		return 1
	}

	base := strings.TrimRight(*server, "/")
	var earlier []library.Piece // -replace: the collection's pieces on the piano
	if *replace && !*only {
		var err error
		if earlier, err = collectionPieces(base, *collection); err != nil {
			fmt.Fprintf(os.Stderr, "reading the piano's %q: %v\n", *collection, err)
			return 1
		}
	}
	failed := 0
	started := time.Now()
	var added []string // the albums that got a track
	for i, j := range jobs {
		notes := notesPath(j.file)
		// A rip with stretches the drive could not read (zeros where the
		// music was) is set aside, not transcribed: a cleaned CD ripped
		// again gives the whole track.
		if _, err := os.Stat(notes); err != nil && *gapCheck && strings.EqualFold(filepath.Ext(j.file), ".wav") {
			if gaps, err := unreadableGaps(j.file); err == nil && len(gaps) > 0 {
				var total float64
				var where []string
				for _, g := range gaps {
					total += g[1] - g[0]
					where = append(where, fmt.Sprintf("%s to %s", clock(g[0]), clock(g[1])))
				}
				aside, err := setAside(j.file)
				if err != nil {
					fmt.Fprintf(os.Stderr, "  %s: %v\n", filepath.Base(j.file), err)
					failed++
					continue
				}
				fmt.Fprintf(os.Stderr, "  %s: the CD could not be read at %s (%.0f s of silence or a stuck sound where the music was). "+
					"Set aside as %s, not transcribed. Clean the CD (from the centre outwards) and convert it again: only this track is ripped again.\n",
					filepath.Base(j.file), strings.Join(where, ", "), total, filepath.Base(aside))
				failed++
				continue
			}
		}
		if _, err := os.Stat(notes); err != nil || *again {
			t := time.Now()
			fmt.Printf("%s transcribing %d of %d: %s\n", time.Now().Format("15:04:05"), i+1, len(jobs), filepath.Base(j.file))
			if err := transcribe(*python, *device, j.file, notes); err != nil {
				fmt.Fprintf(os.Stderr, "  %s: %v\n", filepath.Base(j.file), err)
				failed++
				continue
			}
			fmt.Printf("  done in %v\n", time.Since(t).Round(time.Second))
		} else {
			fmt.Printf("already transcribed: %s\n", filepath.Base(notes))
		}
		// The rip is kept as FLAC from now on: half the room, the very same
		// sound, for transcribing again one day.
		if strings.EqualFold(filepath.Ext(j.file), ".wav") && *keepFLAC {
			if flac, err := keepAsFLAC(j.file); err != nil {
				fmt.Fprintf(os.Stderr, "  %s: kept as WAV: %v\n", filepath.Base(j.file), err)
			} else {
				j.file = flac
			}
		}
		if *only {
			continue
		}
		found, err := readFound(notes)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  %s: %v\n", filepath.Base(notes), err)
			failed++
			continue
		}
		// Damaged audio transcribes as storms of notes no pianist plays,
		// which would hammer the piano's action: such a piece stays off the
		// piano (-force adds it anyway).
		if n, at := noteBurst(found); n > maxBurst && !*force {
			fmt.Fprintf(os.Stderr, "  %s: %d notes start within a tenth of a second at %s (a pianist plays at most about %d): "+
				"the audio is probably damaged there. Not added to the piano.\n", j.title, n, clock(at), maxBurst)
			failed++
			continue
		}
		if !*noWait {
			waitIdle(base)
		}
		first := fmt.Sprintf(transcribedFrom+"%s (%s), straight to SE: no MIDI.", filepath.Base(j.file), time.Now().Format("2006-01-02"))
		meta := map[string]any{
			"title": j.title, "album": j.info.Album, "track": j.track, "perf_key": audioPerfKey(j.info, j.track, j.title),
			"collection": *collection, "captured_on": "Transcribed from audio", "instrument": "Audio transcription",
			"grade":     library.GradeTranscribed,
			"grade_why": transkunWhy,
			"licence":   "Transcribed from your own recording, for your own use",
			"notes":     first,
		}
		if j.info.Performer != "" {
			meta["performer"] = j.info.Performer
		}
		if j.info.Composer != "" {
			meta["composer"] = j.info.Composer
		}
		if j.info.Year != "" {
			// MusicBrainz's year is when the edition was released (a 2012
			// reissue of Gould's 1962–65 recordings, say), not when it was
			// recorded: a note, not the recording date.
			meta["notes"] = meta["notes"].(string) + " From the CD edition released in " + j.info.Year + "."
		}
		if s := j.info.sourceOf(j.track); s != "" {
			meta["notes"] = meta["notes"].(string) + " Audio from " + s + "."
		}
		if j.info.Note != "" {
			meta["notes"] = meta["notes"].(string) + " " + j.info.Note
		}
		files, err := foundToSE(found, j.file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  %s: %v\n", j.title, err)
			failed++
			continue
		}
		var olds []library.Piece
		if *replace {
			olds = earlierOf(earlier, j.info.Album, filepath.Base(j.file))
			takeDetails(meta, olds, filepath.Base(j.file), first)
		}
		id, dup, err := importNew(base, dsItem{label: j.file, files: files, meta: meta})
		if err == nil { // also when already added: a run cut off before this
			for _, o := range olds {
				err = patchPiece(base+"/api/v1", o.ID, map[string]any{"album": o.Album + oldAlbumSuffix, "hidden": true})
				if err != nil {
					err = fmt.Errorf("moving the earlier conversion %s aside: %w", o.ID, err)
					break
				}
			}
			if err == nil && len(olds) > 0 {
				fmt.Printf("  the earlier conversion (%d) moved to %q, hidden\n", len(olds), olds[0].Album+oldAlbumSuffix)
			}
		}
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "  adding %s: %v\n", j.title, err)
			failed++
		case dup:
			fmt.Printf("  already on the piano: %s (%s)\n", j.title, id)
			// Pieces added before 2026-11-30 took their performance from the
			// file name alone, so "02 - Track 2" of two CDs were one row.
			if err := patchPiece(base+"/api/v1", id, map[string]any{"perf_key": meta["perf_key"]}); err != nil {
				fmt.Fprintf(os.Stderr, "  %s: %v\n", j.title, err)
			}
		default:
			fmt.Printf("  added to the piano: %d. %s (%s)\n", j.track, j.title, id)
			if !slices.Contains(added, j.info.Album) {
				added = append(added, j.info.Album)
			}
		}
	}
	// Each album that grew, against Zenph's recordings: too loud, it is
	// turned down (its page's "Shape the sound").
	for _, a := range added {
		if line, err := loudnessCheck(base, a); err != nil {
			fmt.Fprintf(os.Stderr, "  loudness of %q not checked: %v\n", a, err)
		} else {
			fmt.Println(line)
		}
	}
	fmt.Printf("%d recordings in %v; %d failed\n", len(jobs), time.Since(started).Round(time.Second), failed)
	if failed > 0 {
		return 1
	}
	return 0
}

// loudnessCheck has the piano compare an album with Zenph's recordings
// (api/benchmark.go), turning it down if it is too loud, and says so.
func loudnessCheck(base, album string) (string, error) {
	resp, err := http.Post(base+"/api/v1/albums/"+url.PathEscape(album)+"/loudness", "application/json", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(b))
	}
	var c struct {
		piano.LoudnessCheck
		Loudness int  `json:"loudness"`
		ByHand   bool `json:"by_hand"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return "", err
	}
	how := fmt.Sprintf("%.1f steps louder than", c.Steps)
	if c.Steps < 0 {
		how = fmt.Sprintf("%.1f steps quieter than", -c.Steps)
	}
	line := fmt.Sprintf("Loudness of %q: %s Zenph's recordings", album, how)
	switch {
	case c.Verdict == piano.LoudnessUnknown:
		return fmt.Sprintf("Loudness of %q: too few notes to compare", album), nil
	case c.ByHand:
		line += fmt.Sprintf("; you have set it to %+d by hand, so it stays", c.Loudness)
	case c.Verdict == piano.LoudnessTooLoud:
		line += fmt.Sprintf(", too loud: its album loudness is set to %+d. Change it on the album's page, under Shape the sound", c.Loudness)
	case c.Verdict == piano.LoudnessLoud:
		line += fmt.Sprintf(", at the loud end of their range: left as it is. If it sounds too loud, try %+d under Shape the sound", c.Suggest)
	case c.Verdict == piano.LoudnessQuiet:
		line += ": left as it is, so a quiet recording stays quiet"
	default:
		line += ": within their range"
	}
	return line + ".", nil
}

// keepAsFLAC compresses a WAV to FLAC beside it and removes the WAV, once
// FFmpeg has decoded both to the very same samples (FLAC is lossless; a
// WAV it could not hold exactly stays). It returns the FLAC's path.
func keepAsFLAC(wav string) (string, error) {
	flac := strings.TrimSuffix(wav, filepath.Ext(wav)) + ".flac"
	part := flac + ".part"
	defer os.Remove(part)
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", wav,
		"-map", "0:a", "-c:a", "flac", "-compression_level", "8", "-f", "flac", part).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("compressing with ffmpeg: %v: %s", err, bytes.TrimSpace(out))
	}
	a, err := audioMD5(wav)
	if err != nil {
		return "", err
	}
	b, err := audioMD5(part)
	if err != nil {
		return "", err
	}
	if a != b {
		return "", errors.New("the FLAC does not give back the very same audio")
	}
	if err := os.Rename(part, flac); err != nil {
		return "", err
	}
	return flac, os.Remove(wav)
}

// audioMD5 is the MD5 of a file's audio as FFmpeg decodes it (32-bit
// samples, so 16- and 24-bit sound is compared exactly).
func audioMD5(file string) (string, error) {
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-i", file,
		"-map", "0:a", "-c:a", "pcm_s32le", "-f", "md5", "-").Output()
	if err != nil {
		return "", fmt.Errorf("decoding %s: %v", filepath.Base(file), err)
	}
	s := strings.TrimSpace(string(out))
	if !strings.HasPrefix(s, "MD5=") {
		return "", fmt.Errorf("decoding %s: no checksum", filepath.Base(file))
	}
	return s, nil
}

// oldAlbumSuffix names the album an earlier conversion moves to (-replace).
const oldAlbumSuffix = " (old conversion, through MIDI)"

// transcribedFrom starts the notes of every piece sepianod audio adds.
const transcribedFrom = "Transcribed by Transkun on this PC from "

// transkunWhy is the grade's reason on a piece the converter makes. The
// service knows the piece by "(Transkun)" in it (library.Piece.FromTranskun)
// and plays it with Transkun's corrections (piano/transkun.go).
const transkunWhy = "notes found by software (Transkun) in your own recording's audio, made into SE files directly (no MIDI): " +
	"the pianist's timing; loudness estimated from the sound, on Transkun's own scale, measured against Zenph's files for this piano; " +
	"pedals on or off, slowed for this piano as they play; put right as they play (no invented soft pedal, the treble as Zenph plays it, " +
	"the damper on time: Piano, Fit by collection); now and then a wrong or missed note, and a note repeated quickly on one key heard as one"

// collectionPieces lists every piece of a collection on the piano, hidden
// ones too.
func collectionPieces(base, collection string) ([]library.Piece, error) {
	var page struct {
		Rows []struct {
			Piece library.Piece `json:"piece"`
		} `json:"rows"`
	}
	u := base + "/api/v1/pieces?view=rows&each=1&hidden=all&limit=0&collection=" + url.QueryEscape(collection)
	resp, err := http.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("%s: %s", resp.Status, b)
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return nil, err
	}
	out := make([]library.Piece, 0, len(page.Rows))
	for _, r := range page.Rows {
		out = append(out, r.Piece)
	}
	return out, nil
}

// earlierOf finds the earlier conversions of one recording: pieces of the
// album transcribed from the same file, not straight to SE. The visible
// one comes first: its details are the ones corrected on the piano.
func earlierOf(ps []library.Piece, album, file string) []library.Piece {
	var out []library.Piece
	for _, p := range ps {
		if p.Album == album && firstSentence(p.Notes, file) > 0 && !strings.Contains(p.Notes, "straight to SE") {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return !out[i].Hidden && out[j].Hidden })
	return out
}

// takeDetails gives a new piece the details of the earlier conversion it
// replaces, as corrected on the piano: title, track, pianist, composer,
// performance. Its notes are first (the new first sentence) and what
// followed the earlier one's first sentence ("Transcribed … from FILE
// (YYYY-MM-DD)."): the CD's edition, where the audio came from.
func takeDetails(meta map[string]any, olds []library.Piece, file, first string) {
	if len(olds) == 0 {
		return
	}
	o := olds[0]
	meta["title"], meta["track"], meta["perf_key"] = o.Title, o.Track, o.PerfKey
	if o.Performer != "" {
		meta["performer"] = o.Performer
	}
	if o.Composer != "" {
		meta["composer"] = o.Composer
	}
	meta["notes"] = first
	if n := firstSentence(o.Notes, file); n > 0 {
		if rest := strings.TrimSpace(o.Notes[n:]); rest != "" {
			meta["notes"] = first + " " + rest
		}
	}
}

// firstSentence is the length of a piece's first sentence of notes,
// "Transcribed by Transkun on this PC from NAME.EXT (YYYY-MM-DD).", when
// it names this recording in any of its formats (the WAV it was, the FLAC
// it is now); else 0.
func firstSentence(notes, file string) int {
	p := transcribedFrom + strings.TrimSuffix(file, filepath.Ext(file)) + "."
	if !strings.HasPrefix(notes, p) {
		return 0
	}
	ext, after, ok := strings.Cut(notes[len(p):], " (")
	const date = "2006-01-02)."
	if !ok || !audioExts["."+strings.ToLower(ext)] || len(after) < len(date) || after[len(date)-2:len(date)] != ")." {
		return 0
	}
	return len(notes) - len(after) + len(date)
}

// defaultPython is the Python of the environment docs/AUDIO.md installs
// Transkun in.
func defaultPython() string {
	if p := os.Getenv("SEPIANO_TRANSKUN_PYTHON"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "sepiano", "tools", "wav2se", "venv", "Scripts", "python.exe")
}

// transkunNotes runs Transkun and keeps its notes before any MIDI.
//
//go:embed transkun_notes.py
var transkunNotes []byte

// notesPath is where a recording's transcription is kept: beside it.
func notesPath(audio string) string {
	return strings.TrimSuffix(audio, filepath.Ext(audio)) + ".notes.json"
}

// foundFile is what transkun_notes.py writes.
type foundFile struct {
	Format string       `json:"format"`
	Notes  [][4]float64 `json:"notes"` // start s, end s, key, loudness
	Damper [][2]float64 `json:"damper"`
	Soft   [][2]float64 `json:"soft"`
}

// readFound reads a transcription kept beside a recording.
func readFound(path string) (se.Found, error) {
	var f foundFile
	b, err := os.ReadFile(path)
	if err != nil {
		return se.Found{}, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return se.Found{}, err
	}
	if f.Format != "sepiano-transkun-notes" {
		return se.Found{}, fmt.Errorf("not a transcription made by sepianod audio")
	}
	out := se.Found{Damper: f.Damper, Soft: f.Soft}
	for _, n := range f.Notes {
		if n[2] >= 1 && n[2] <= 127 {
			out.Notes = append(out.Notes, se.FoundNote{Start: n[0], End: n[1], Key: byte(n[2]), Loudness: n[3]})
		}
	}
	return out, nil
}

// foundToSE makes the SE files of a transcription: the Disklavier curve,
// on whose recordings Transkun learned its loudness, and a second's lead-in
// as every converted piece has.
func foundToSE(found se.Found, audio string) ([]namedFile, error) {
	name := strings.TrimSuffix(filepath.Base(audio), filepath.Ext(audio))
	perf, err := se.FromFound(found, se.Curves["disklavier"], time.Second, "Transcribed from "+filepath.Base(audio)+"\r\n")
	if err != nil {
		return nil, err
	}
	kb, lp, sp, err := perf.Encode()
	if err != nil {
		return nil, err
	}
	return []namedFile{{name + ".kb", kb}, {name + ".lp", lp}, {name + ".sp", sp}}, nil
}

// transcribe runs Transkun on one recording (transkun_notes.py, with
// Transkun's own Python). Anything but WAV is first decoded to a temporary
// WAV with FFmpeg, which every Transkun install can read.
func transcribe(python, device, audio, notes string) error {
	in := audio
	if !strings.EqualFold(filepath.Ext(audio), ".wav") {
		tmp, err := os.CreateTemp("", "sepiano-*.wav")
		if err != nil {
			return err
		}
		tmp.Close()
		defer os.Remove(tmp.Name())
		out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", audio, "-ac", "2", "-ar", "44100", tmp.Name()).CombinedOutput()
		if err != nil {
			return fmt.Errorf("decoding with ffmpeg: %v: %s", err, bytes.TrimSpace(out))
		}
		in = tmp.Name()
	}
	script, err := os.CreateTemp("", "sepiano-transkun-*.py")
	if err != nil {
		return err
	}
	defer os.Remove(script.Name())
	if _, err := script.Write(transkunNotes); err != nil {
		script.Close()
		return err
	}
	script.Close()
	// The script writes NOTES.part, then renames it: a transcription cut
	// off leaves nothing that looks finished.
	cmd := exec.Command(python, script.Name(), in, notes, "--device", device)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	// PyTorch's notices about its own future are not for the owner.
	cmd.Env = append(os.Environ(), "PYTHONWARNINGS=ignore")
	if err := cmd.Run(); err != nil {
		os.Remove(notes + ".part")
		return fmt.Errorf("transkun: %w", err)
	}
	if st, err := os.Stat(notes); err != nil || st.Size() == 0 {
		return errors.New("transkun wrote no notes")
	}
	return nil
}

// trackOfName reads "03 - Ballade No. 1.wav", "Track03.wav" or "3. Title":
// the track number (0 if none) and the title.
var trackName = regexp.MustCompile(`^\s*(?:track\s*)?(\d{1,3})(?:\s*[-._)]\s*|\s+)?(.*)$`)

func trackOfName(file string) (int, string) {
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	m := trackName.FindStringSubmatch(strings.ToLower(name))
	if m == nil {
		return 0, name
	}
	n, _ := strconv.Atoi(m[1])
	title := strings.TrimSpace(name[len(name)-len(m[2]):])
	if title == "" {
		title = fmt.Sprintf("Track %d", n)
	}
	return n, title
}

func trackSortKey(file string) string {
	n, _ := trackOfName(file)
	return fmt.Sprintf("%04d %s", n, strings.ToLower(filepath.Base(file)))
}

func readAlbumInfo(dir string) albumInfo {
	var a albumInfo
	b, err := os.ReadFile(filepath.Join(dir, "album.json"))
	if err != nil {
		return a
	}
	b = bytes.TrimPrefix(b, []byte(bom)) // PowerShell writes one
	json.Unmarshal(b, &a)
	return a
}

// audioPerfKey names the performance a converted track is: one track of one
// pianist's album. Left to the file name, "02 - Track 2" of a Ligeti CD and
// of a Bach CD were taken for two renderings of one performance and shown as
// one row (2026-11-30).
func audioPerfKey(info albumInfo, track int, title string) string {
	part := title
	if track > 0 {
		part = strconv.Itoa(track)
	}
	return strings.ToLower(strings.Join([]string{"audio", info.Performer, info.Album, part}, "|"))
}

// setAside renames a damaged rip "NAME.unreadable.wav" (which the folder
// listing skips), never over an earlier read of it: "NAME.read2.unreadable.wav"
// and so on. Two reads of a damaged CD fail differently (2026-11-30: the
// second read of the Paris Concert also slipped 6.56 s past the damage), so
// each one is kept.
func setAside(file string) (string, error) {
	base := strings.TrimSuffix(file, filepath.Ext(file))
	aside := base + ".unreadable.wav"
	for k := 2; ; k++ {
		if _, err := os.Stat(aside); os.IsNotExist(err) {
			break
		}
		aside = fmt.Sprintf("%s.read%d.unreadable.wav", base, k)
	}
	return aside, os.Rename(file, aside)
}

// unreadableGaps finds where a ripped CD track holds digital silence in
// the middle of music: a second or more of samples exactly 0 on both
// channels, with sound on each side. Recorded music, even a silent hall,
// never holds exact zeros; a ripper fills blocks the drive cannot read
// with them (2026-11-30: 29.9 s of Keith Jarrett's Paris Concert, ending
// on CD block boundaries). Gaps are [start, end] in seconds. Only 16-bit
// PCM WAV files are checked.
func unreadableGaps(path string) ([][2]float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var hdr [12]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil || string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return nil, errors.New("not a WAV file")
	}
	channels, bits, rate := 0, 0, 0
	for {
		var ch [8]byte
		if _, err := io.ReadFull(r, ch[:]); err != nil {
			return nil, err
		}
		size := int(binary.LittleEndian.Uint32(ch[4:]))
		if string(ch[0:4]) == "fmt " {
			b := make([]byte, size+size&1)
			if _, err := io.ReadFull(r, b); err != nil {
				return nil, err
			}
			channels, rate, bits = int(binary.LittleEndian.Uint16(b[2:])), int(binary.LittleEndian.Uint32(b[4:])), int(binary.LittleEndian.Uint16(b[14:]))
			continue
		}
		if string(ch[0:4]) != "data" {
			if _, err := r.Discard(size + size&1); err != nil {
				return nil, err
			}
			continue
		}
		if channels == 0 || bits != 16 || rate == 0 {
			return nil, errors.New("not 16-bit PCM")
		}
		frame := 2 * channels
		frames := size / frame
		chunk := make([]byte, frame*65536)
		var gaps [][2]float64
		run, runStart, loud := 0, 0, false // loud: sound before the current run
		minRun := rate                     // a second
		// A "stuck" stretch: one sample value, not silence, held 20 ms or
		// more, as a drive repeats its last good value over blocks it cannot
		// read (right after the Paris gap). Music never holds still so long.
		prev := make([]byte, frame)
		held, heldStart := 0, 0
		minHeld := rate / 50
		for i := 0; i < frames; {
			n := min(frames-i, 65536)
			if _, err := io.ReadFull(r, chunk[:n*frame]); err != nil {
				break
			}
			for f := 0; f < n; f, i = f+1, i+1 {
				b := chunk[f*frame : (f+1)*frame]
				zero := true
				for k := range b {
					if b[k] != 0 {
						zero = false
						break
					}
				}
				if !zero && bytes.Equal(b, prev) {
					if held == 0 {
						heldStart = i - 1
					}
					held++
				} else {
					if held+1 >= minHeld && i > 2*rate {
						gaps = append(gaps, [2]float64{float64(heldStart) / float64(rate), float64(i) / float64(rate)})
					}
					held = 0
				}
				copy(prev, b)
				if zero {
					if run == 0 {
						runStart = i
					}
					run++
					continue
				}
				// Sound again: a run of zeros long enough, with sound before
				// it and not at the track's start, is a gap.
				if run >= minRun && loud && runStart > 2*rate {
					gaps = append(gaps, [2]float64{float64(runStart) / float64(rate), float64(i) / float64(rate)})
				}
				run, loud = 0, true
			}
		}
		sort.Slice(gaps, func(a, b int) bool { return gaps[a][0] < gaps[b][0] })
		// Shorter zero runs between gaps (a block or two read) join them.
		var joined [][2]float64
		for _, g := range gaps {
			if n := len(joined); n > 0 && g[0]-joined[n-1][1] < 3 {
				joined[n-1][1] = g[1]
				continue
			}
			joined = append(joined, g)
		}
		return joined, nil
	}
}

// clock writes seconds as m:ss.
func clock(s float64) string {
	return fmt.Sprintf("%d:%02d", int(s)/60, int(s)%60)
}

// maxBurst is the most notes that may start within a tenth of a second.
// Two hands' chord with a run in it is some 15; a glissando 10 to 15.
const maxBurst = 30

// noteBurst finds the most note onsets within any tenth of a second of a
// transcription, and where (seconds).
func noteBurst(f se.Found) (n int, at float64) {
	var on []float64
	for _, x := range f.Notes {
		if x.Key >= 21 && x.Key <= 108 {
			on = append(on, x.Start)
		}
	}
	sort.Float64s(on)
	j := 0
	for i := range on {
		for on[i]-on[j] >= 0.1 {
			j++
		}
		if c := i - j + 1; c > n {
			n, at = c, on[j]
		}
	}
	return n, at
}
