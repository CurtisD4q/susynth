package words

import (
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// A line is said in each language's words, and of two wordings the one
// for a language that has, or has not, a word for where notes are written.
func TestIn(t *testing.T) {
	glicol := lang.Description{Name: "glicol", Title: "Glicol", PartWord: "chain", NotesWord: "seq", CommentMark: "//", Extensions: []string{".glicol"}}
	taps := lang.Description{Name: "taps", PartWord: "line", CommentMark: "#", Extensions: []string{".taps"}}
	line := "{Lang}: no [[{notes}||{part}]] plays in the {parts} of set{.ext} ({//} {PART} level 1). {Part}"
	if got, want := In(glicol, line), "Glicol: no seq plays in the chains of set.glicol (// CHAIN level 1). Chain"; got != want {
		t.Errorf("Glicol: %q, want %q", got, want)
	}
	if got, want := In(taps, line), "taps: no line plays in the lines of set.taps (# LINE level 1). Line"; got != want {
		t.Errorf("taps: %q, want %q", got, want)
	}
	// a language that says little of itself breaks nothing
	if got := In(lang.Description{Name: "bare"}, "a {part}, a {Part}, set{.ext}"); got != "a , a , set" {
		t.Errorf("bare: %q", got)
	}
}
