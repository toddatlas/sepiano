package main

import "testing"

func TestRollNames(t *testing.T) {
	for in, want := range map[string]string{
		"Stoessel, Albert":                     "Albert Stoessel",
		"Zeisler":                              "Zeisler",
		"Bauer, Harold & Gabrilowitsch, Ossip": "Harold Bauer & Ossip Gabrilowitsch",
		"Farquar, Robert aka Milne, Frank":     "Robert Farquar aka Frank Milne",
	} {
		if got := personFirst(in); got != want {
			t.Errorf("personFirst(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"Donaldson, Walter": "Donaldson", "Ager & Dougherty": "Ager & Dougherty", "Chopin": "Chopin"} {
		if got := rollComposer(in); got != want {
			t.Errorf("rollComposer(%q) = %q, want %q", in, got, want)
		}
	}
}
