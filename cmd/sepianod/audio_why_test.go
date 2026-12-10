package main

import (
	"testing"

	"sepiano/library"
)

// What the converter writes on a piece keeps it known to the service as
// Transkun's, so every piece it makes from now on plays with the
// corrections (piano/transkun.go).
func TestConverterMarksTranskun(t *testing.T) {
	p := library.Piece{Grade: library.GradeTranscribed, GradeWhy: transkunWhy, Notes: transcribedFrom + "x.flac (2026-12-09), straight to SE: no MIDI."}
	if !p.FromTranskun() {
		t.Fatal("a piece the converter makes is not known as Transkun's")
	}
}
