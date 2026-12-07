package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"sepiano/se"
)

func TestTrackOfName(t *testing.T) {
	for _, c := range []struct {
		file  string
		n     int
		title string
	}{
		{`C:\cds\Arrau - Chopin\03 - Ballade No. 1 in G minor, Op. 23.wav`, 3, "Ballade No. 1 in G minor, Op. 23"},
		{"Track07.wav", 7, "Track 7"},
		{"track 7.flac", 7, "Track 7"},
		{"12. Nocturne.mp3", 12, "Nocturne"},
		{"1_Prelude.wav", 1, "Prelude"},
		{"Moonlight Sonata.wav", 0, "Moonlight Sonata"},
		{"04 Etude Op. 10 No. 4.wav", 4, "Etude Op. 10 No. 4"},
	} {
		n, title := trackOfName(c.file)
		if n != c.n || title != c.title {
			t.Errorf("%s: got %d %q, want %d %q", c.file, n, title, c.n, c.title)
		}
	}
}

// writeWAV writes 16-bit stereo samples at 44.1 kHz.
func writeWAV(t *testing.T, path string, frames [][2]int16) {
	t.Helper()
	var b bytes.Buffer
	data := len(frames) * 4
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+data))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(2), uint32(44100), uint32(44100 * 4), uint16(4), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(data))
	for _, f := range frames {
		binary.Write(&b, binary.LittleEndian, f)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUnreadableGaps(t *testing.T) {
	const sr = 44100
	tone := func(i int) [2]int16 {
		v := int16(8000 * math.Sin(2*math.Pi*440*float64(i)/sr))
		return [2]int16{v, v / 2}
	}
	var clean, damaged [][2]int16
	for i := range 20 * sr {
		clean = append(clean, tone(i))
		f := tone(i)
		switch {
		case i >= 5*sr && i < 7*sr: // 2 s the drive could not read
			f = [2]int16{0, 0}
		case i >= 12*sr && i < 12*sr+sr/20: // 50 ms stuck on one value
			f = [2]int16{-49, -641}
		}
		damaged = append(damaged, f)
	}
	dir := t.TempDir()
	writeWAV(t, filepath.Join(dir, "clean.wav"), clean)
	writeWAV(t, filepath.Join(dir, "damaged.wav"), damaged)
	if g, err := unreadableGaps(filepath.Join(dir, "clean.wav")); err != nil || len(g) != 0 {
		t.Errorf("clean: %v %v", g, err)
	}
	g, err := unreadableGaps(filepath.Join(dir, "damaged.wav"))
	if err != nil || len(g) != 2 || math.Abs(g[0][0]-5) > 0.01 || math.Abs(g[0][1]-7) > 0.01 || math.Abs(g[1][0]-12) > 0.01 {
		t.Errorf("damaged: %v %v", g, err)
	}
}

func TestAlbumSources(t *testing.T) {
	a := albumInfo{Source: "https://www.youtube.com/playlist?list=X", Sources: []string{"https://youtu.be/a", "", "https://youtu.be/c"}}
	for n, want := range map[int]string{1: "https://youtu.be/a", 2: a.Source, 3: "https://youtu.be/c", 4: a.Source, 0: a.Source} {
		if got := a.sourceOf(n); got != want {
			t.Errorf("track %d: %q, want %q", n, got, want)
		}
	}
	if got := (albumInfo{}).sourceOf(1); got != "" {
		t.Errorf("no source: %q", got)
	}
}

func TestAudioPerfKey(t *testing.T) {
	bach := albumInfo{Album: "Bach: The Well-Tempered Clavier, Book I (Glenn Gould)", Performer: "Glenn Gould"}
	ligeti := albumInfo{Album: "Ligeti: Musica ricercata (Pierre-Laurent Aimard)", Performer: "Pierre-Laurent Aimard"}
	a, b := audioPerfKey(bach, 2, "Track 2"), audioPerfKey(ligeti, 2, "Track 2")
	if a == b || a != "audio|glenn gould|bach: the well-tempered clavier, book i (glenn gould)|2" {
		t.Errorf("keys %q and %q", a, b)
	}
	if audioPerfKey(bach, 2, "Fuga") != a {
		t.Error("a track's key changed with its title")
	}
	if audioPerfKey(bach, 0, "Moonlight Sonata") == audioPerfKey(bach, 0, "Nocturne") {
		t.Error("unnumbered pieces of one album share a key")
	}
}

func TestSetAsideKeepsEveryRead(t *testing.T) {
	dir := t.TempDir()
	track := filepath.Join(dir, "01 - October 17, 1988.wav")
	var got []string
	for read := range 3 {
		if err := os.WriteFile(track, []byte{byte(read)}, 0o644); err != nil {
			t.Fatal(err)
		}
		aside, err := setAside(track)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.Base(aside))
		if b, err := os.ReadFile(aside); err != nil || len(b) != 1 || b[0] != byte(read) {
			t.Errorf("read %d: %v %v", read, b, err)
		}
	}
	want := []string{"01 - October 17, 1988.unreadable.wav", "01 - October 17, 1988.read2.unreadable.wav", "01 - October 17, 1988.read3.unreadable.wav"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("read %d set aside as %q, want %q", i+1, got[i], want[i])
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, want[0])); err != nil || b[0] != 0 {
		t.Errorf("the first read was overwritten: %v %v", b, err)
	}
	if _, err := os.Stat(track); !os.IsNotExist(err) {
		t.Errorf("the track is still there: %v", err)
	}
}

func TestNoteBurst(t *testing.T) {
	// 40 notes starting within 40 ms: a storm no pianist plays.
	var f se.Found
	for i := range 40 {
		at := 1 + float64(i)/1000 // 1 ms apart
		f.Notes = append(f.Notes, se.FoundNote{Start: at, End: at + 0.3, Key: byte(30 + i), Loudness: 80})
	}
	if n, at := noteBurst(f); n != 40 || at != 1 {
		t.Errorf("storm: %d notes at %v", n, at)
	}
	f.Notes = f.Notes[:3]
	if n, _ := noteBurst(f); n != 3 {
		t.Errorf("three notes: %d", n)
	}
}

// A transcription as transkun_notes.py writes it becomes SE files.
func TestFoundFile(t *testing.T) {
	dir := t.TempDir()
	audio := filepath.Join(dir, "01 - Aria.wav")
	js := `{"format":"sepiano-transkun-notes","version":1,"notes":[[0.5,1.25,67,62.37],[0.51,1.0,55,40.5]],"damper":[[0.4,1.3]],"soft":[]}`
	if err := os.WriteFile(notesPath(audio), []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	if notesPath(audio) != filepath.Join(dir, "01 - Aria.notes.json") {
		t.Errorf("notes path %s", notesPath(audio))
	}
	found, err := readFound(notesPath(audio))
	if err != nil || len(found.Notes) != 2 || found.Notes[0].Loudness != 62.37 {
		t.Fatalf("read %+v, %v", found, err)
	}
	files, err := foundToSE(found, audio)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].name != "01 - Aria.kb" || files[1].name != "01 - Aria.lp" || files[2].name != "01 - Aria.sp" {
		t.Fatalf("files %v", files)
	}
	kb, err := se.ParseKB(files[0].data)
	if err != nil {
		t.Fatal(err)
	}
	if on := kb.Notes()[0]; on.Tick != 1200 || on.Vel != se.DefaultCurve.ToSEFrom(62.37) {
		t.Errorf("first note %+v", on)
	}
	if err := os.WriteFile(notesPath(audio), []byte(`{"notes":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFound(notesPath(audio)); err == nil {
		t.Error("a file not written by sepianod audio was read")
	}
}
