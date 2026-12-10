package listen

import (
	"strings"
	"testing"
)

// A recording analysed by an older analysis, or left analysing, is queued
// again; one analysed by this one is not.
func TestRequeue(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	add := func() string {
		r, err := s.Add(Recording{File: "take.wav", What: What{Kind: "piece", ID: "x"}}, strings.NewReader("RIFF....WAVEfmt "))
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	old, now, left := add(), add(), add()
	if _, err := s.SaveResult(old, Result{Version: ResultVersion - 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveResult(now, Result{Version: ResultVersion}); err != nil {
		t.Fatal(err)
	}
	s.Update(left, func(r *Recording) { r.Status = Analysing })
	if n := s.Requeue(); n != 2 {
		t.Fatalf("queued %d again, want 2", n)
	}
	for id, want := range map[string]string{old: Queued, now: Done, left: Queued} {
		if r, _ := s.Get(id); r.Status != want {
			t.Errorf("%s: %s, want %s", id, r.Status, want)
		}
	}
}
