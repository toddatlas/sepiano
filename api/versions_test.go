package api

import (
	"encoding/json"
	"testing"

	"sepiano/library"
	"sepiano/se"
	"sepiano/sim"
)

// What you edit is what plays (the owner, 2026-12-15): a transcription of
// the owner's own audio opens in the editor as the piano plays it (here:
// Transkun's soft pedal let up), and a version saved from it keeps exactly
// that and plays as drawn, with no correction applied a second time.
func TestEditorOpensAsPlayed(t *testing.T) {
	e := newEnv(t)
	perf := sim.Phrase(10 * se.TicksPerSecond)
	for i := range perf.Soft.Samples {
		perf.Soft.Samples[i] = 200 // Transkun's soft pedal, held throughout
	}
	kb, lp, sp, err := perf.Encode()
	if err != nil {
		t.Fatal(err)
	}
	id := e.upload(map[string][]byte{"Ballade.kb": kb, "Ballade.lp": lp, "Ballade.sp": sp}).Added[0].ID
	code, b := e.do("PATCH", "/api/v1/pieces/"+id, map[string]any{"grade": library.GradeTranscribed,
		"grade_why": "notes found by software (Transkun) in your own recording's audio", "collection": "My CDs (transcribed)"})
	if code != 200 {
		t.Fatalf("patch: %d %s", code, b)
	}
	type doc struct {
		Notes    [][4]int64 `json:"notes"`
		Damper   []int      `json:"damper"`
		Soft     []int      `json:"soft"`
		End      int64      `json:"end"`
		AsPlayed bool       `json:"as_played"`
	}
	get := func(id string) doc {
		t.Helper()
		var d doc
		code, b := e.do("GET", "/api/v1/pieces/"+id+"/performance", nil)
		if code != 200 || json.Unmarshal(b, &d) != nil {
			t.Fatalf("performance %s: %d %.200s", id, code, b)
		}
		return d
	}
	most := func(xs []int) int {
		m := 0
		for _, x := range xs {
			m = max(m, x)
		}
		return m
	}
	opened := get(id)
	if !opened.AsPlayed || most(opened.Soft) >= 200 {
		t.Fatalf("opened: as played %v, soft pedal up to %d (stored 200)", opened.AsPlayed, most(opened.Soft))
	}

	// Saved with a note changed, the pedals as shown (not sent: unchanged).
	opened.Notes[0][3] = 120
	code, b = e.do("POST", "/api/v1/pieces/"+id+"/edits", map[string]any{"notes": opened.Notes, "end": opened.End, "replace": true})
	var saved struct {
		Piece library.Piece `json:"piece"`
	}
	if code != 201 || json.Unmarshal(b, &saved) != nil || !saved.Piece.AsDrawn || saved.Piece.Collection != "My CDs (transcribed)" {
		t.Fatalf("save: %d %s", code, b)
	}
	v := get(saved.Piece.ID)
	if v.AsPlayed {
		t.Error("the saved version was corrected again on opening")
	}
	if most(v.Soft) != most(opened.Soft) || v.Notes[0][3] != 120 {
		t.Fatalf("the saved version: soft pedal up to %d (shown %d), first note %d", most(v.Soft), most(opened.Soft), v.Notes[0][3])
	}
}
