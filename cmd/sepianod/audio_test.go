package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"sepiano/smf"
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

func TestNoteBurst(t *testing.T) {
	// 40 notes starting within 40 ms: a storm no pianist plays.
	var msgs []smf.Message
	for i := range 40 {
		at := time.Second + time.Duration(i)*time.Millisecond // 1 ms apart
		msgs = append(msgs, smf.Message{Time: at, Status: 0x90, Data1: byte(30 + i), Data2: 80},
			smf.Message{Time: at + 300*time.Millisecond, Status: 0x80, Data1: byte(30 + i), Data2: 0})
	}
	sort.Slice(msgs, func(i, j int) bool { return msgs[i].Time < msgs[j].Time })
	b, err := smf.Write(msgs, 1000, "storm")
	if err != nil {
		t.Fatal(err)
	}
	if n, _, err := noteBurst(b); err != nil || n < 35 {
		t.Errorf("storm: %d notes (%v)", n, err)
	}
}
