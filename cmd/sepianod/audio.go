package main

// sepianod audio: recordings (a ripped CD, WAV/FLAC/MP3 files) to pieces
// the piano plays (docs/AUDIO.md). On the PC: each recording is transcribed
// by Transkun (a Python tool in its own folder) into a MIDI file kept
// beside it (once: a recording transcribed before is not done again), then
// converted with the Disklavier curve and added to the piano's library as
// an album, graded "transcribed". The audio and the MIDI stay on the PC;
// only the piece goes to the Pi. On the Pi it plays through the loudness
// map and the speed limits like the other transcriptions.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"sepiano/library"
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
}

func audioCmd(args []string) int {
	fl := flag.NewFlagSet("sepianod audio", flag.ExitOnError)
	server := fl.String("server", "http://raspberrypi.local", "the piano service to add the pieces to")
	transkun := fl.String("transkun", defaultTranskun(), "the Transkun program (its Python environment's transkun.exe)")
	album := fl.String("album", "", "album name (default: album.json's, else the folder's name)")
	performer := fl.String("performer", "", "the pianist (default: album.json's)")
	composer := fl.String("composer", "", "the composer (default: album.json's)")
	collection := fl.String("collection", "My CDs (transcribed)", "the library collection the pieces join")
	device := fl.String("device", "cpu", "where Transkun runs: cpu (or cuda on a PC with an NVIDIA card)")
	again := fl.Bool("again", false, "transcribe again even where a MIDI file exists")
	only := fl.Bool("transcribe-only", false, "transcribe, but add nothing to the piano")
	dry := fl.Bool("n", false, "list what would be done, and do nothing")
	noWait := fl.Bool("no-wait", false, "do not wait while the piano plays before adding a piece")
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
			for _, e := range ents {
				if !e.IsDir() && audioExts[strings.ToLower(filepath.Ext(e.Name()))] {
					files = append(files, filepath.Join(a, e.Name()))
				}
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
	if _, err := os.Stat(*transkun); err != nil {
		fmt.Fprintf(os.Stderr, "Transkun not found at %s (docs/AUDIO.md: install it, or give -transkun)\n", *transkun)
		return 1
	}

	base := strings.TrimRight(*server, "/")
	failed := 0
	started := time.Now()
	for i, j := range jobs {
		mid := strings.TrimSuffix(j.file, filepath.Ext(j.file)) + ".mid"
		if _, err := os.Stat(mid); err != nil || *again {
			t := time.Now()
			fmt.Printf("%s transcribing %d of %d: %s\n", time.Now().Format("15:04:05"), i+1, len(jobs), filepath.Base(j.file))
			if err := transcribe(*transkun, *device, j.file, mid); err != nil {
				fmt.Fprintf(os.Stderr, "  %s: %v\n", filepath.Base(j.file), err)
				failed++
				continue
			}
			fmt.Printf("  done in %v\n", time.Since(t).Round(time.Second))
		} else {
			fmt.Printf("already transcribed: %s\n", filepath.Base(mid))
		}
		if *only {
			continue
		}
		data, err := os.ReadFile(mid)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			failed++
			continue
		}
		if !*noWait {
			waitIdle(base)
		}
		meta := map[string]any{
			"title": j.title, "album": j.info.Album, "track": j.track,
			"collection": *collection, "captured_on": "Transcribed from audio", "instrument": "Audio transcription",
			"grade": library.GradeTranscribed,
			"grade_why": "notes found by software (Transkun) in your own recording's audio: the pianist's timing, loudness estimated " +
				"from the sound (brought to this piano's own by the loudness map), pedals on or off, slowed for this piano as they play; " +
				"now and then a wrong or missed note",
			"licence": "Transcribed from your own recording, for your own use",
			"notes":   fmt.Sprintf("Transcribed by Transkun on this PC from %s (%s).", filepath.Base(j.file), time.Now().Format("2006-01-02")),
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
		id, dup, err := importNew(base, dsItem{label: j.file, files: []namedFile{{filepath.Base(mid), data}}, curve: "disklavier", meta: meta})
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "  adding %s: %v\n", j.title, err)
			failed++
		case dup:
			fmt.Printf("  already on the piano: %s (%s)\n", j.title, id)
		default:
			fmt.Printf("  added to the piano: %d. %s (%s)\n", j.track, j.title, id)
		}
	}
	fmt.Printf("%d recordings in %v; %d failed\n", len(jobs), time.Since(started).Round(time.Second), failed)
	if failed > 0 {
		return 1
	}
	return 0
}

// defaultTranskun is where docs/AUDIO.md installs Transkun.
func defaultTranskun() string {
	if p := os.Getenv("SEPIANO_TRANSKUN"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "sepiano", "tools", "wav2se", "venv", "Scripts", "transkun.exe")
}

// transcribe runs Transkun on one recording. Anything but WAV is first
// decoded to a temporary WAV with FFmpeg, which every Transkun install can
// read.
func transcribe(transkun, device, audio, mid string) error {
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
	part := mid + ".part"
	cmd := exec.Command(transkun, in, part, "--device", device)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	// PyTorch's notices about its own future are not for the owner.
	cmd.Env = append(os.Environ(), "PYTHONWARNINGS=ignore")
	if err := cmd.Run(); err != nil {
		os.Remove(part)
		return fmt.Errorf("transkun: %w", err)
	}
	if st, err := os.Stat(part); err != nil || st.Size() == 0 {
		os.Remove(part)
		return errors.New("transkun wrote no MIDI file")
	}
	return os.Rename(part, mid)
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
