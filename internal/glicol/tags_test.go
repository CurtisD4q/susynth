package glicol

import "testing"

func TestWhatASetSaysItIs(t *testing.T) {
	code := "// title Night Drive\n// artist: Curtis D\n// title Another\n//album Demos  \na: sin 440\n"
	title, artist, album := TagsOf(code)
	if title != "Night Drive" || artist != "Curtis D" || album != "Demos" {
		t.Errorf("%q %q %q", title, artist, album)
	}
	if ms := Mistakes(code); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
	if title, artist, album := TagsOf("// the title\n// artists\na: sin 440\n"); title+artist+album != "" {
		t.Errorf("read from other words: %q %q %q", title, artist, album)
	}
}
