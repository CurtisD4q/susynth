package main

import "testing"

func TestSuggestionsSayWhereFrom(t *testing.T) {
	for _, s := range suggestions {
		if s.Pacman == "" && s.Apt == "" && s.Get == "" || s.Match == "" || (s.Kind != "instrument" && s.Kind != "effects") {
			t.Errorf("%s: says no way to get it, or how to see it is installed", s.Name)
		}
	}
}
