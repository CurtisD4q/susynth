package modhost

import "testing"

func TestTheNameOfASampleToFetch(t *testing.T) {
	for s, want := range map[string]bool{"kick": true, "808hh": true, "a_1": true, "": false, "_a": false, "../x": false, "a/b": false, "a.b": false, "Kick": false, "a\n": false, "é": false,
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": true, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": false} {
		if sampleName(s) != want {
			t.Errorf("%q: %v", s, !want)
		}
	}
}
