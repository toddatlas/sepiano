package main

import "testing"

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
