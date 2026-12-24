package songmodel

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// A change given as line edits is the same change: made of the set's
// text they give its text, and taken into a new change they give its
// text, where each line went, and whether it added to the set's end.
func TestAChangeAsEditsIsTheSameChange(t *testing.T) {
	rnd := rand.New(rand.NewSource(7))
	for round := range 3000 {
		var lines []string
		for range rnd.Intn(9) {
			switch rnd.Intn(4) {
			case 0:
				lines = append(lines, "")
			case 1:
				lines = append(lines, fmt.Sprintf("# note %d", rnd.Intn(99)))
			default:
				lines = append(lines, fmt.Sprintf("p%d: 60 _ %d", len(lines), rnd.Intn(99)))
			}
		}
		code := strings.Join(lines, "\n")
		set := For(langtest.Taps.Reader, code)
		r := set.Rewrite()
		n := len(set.Lines)
		var did []string
		for range rnd.Intn(5) {
			at := 1 + rnd.Intn(n)
			switch k := rnd.Intn(7); k {
			case 0:
				r.SetLine(at, fmt.Sprintf("set%d", round))
				did = append(did, fmt.Sprint("set ", at))
			case 1:
				r.Delete(at)
				did = append(did, fmt.Sprint("delete ", at))
			case 2:
				r.Above(at, "above", "")
				did = append(did, fmt.Sprint("above ", at))
			case 3:
				r.After(at, "after")
				did = append(did, fmt.Sprint("after ", at))
			case 4:
				r.Append(rnd.Intn(2) == 0, "added\n\nmore")
				did = append(did, "append")
			case 5:
				r.SetSpan(at, 0, min(1, len([]rune(set.Lines[at-1]))), "S")
				did = append(did, fmt.Sprint("span ", at))
			case 6:
				r.Append(false, "")
			}
		}
		edits := r.Edits()
		got, err := lang.Apply(code, edits)
		if err != nil || got != r.Text() {
			t.Fatalf("%q after %v: its edits %+v give\n%q (%v), and it\n%q", code, did, edits, got, err, r.Text())
		}
		if !r.Changed() && len(edits) != 0 {
			t.Fatalf("%q after %v: no change, and edits %+v", code, did, edits)
		}
		again := set.Rewrite()
		if err := again.Edit(edits); err != nil || again.Text() != r.Text() || again.Added() != r.Added() {
			t.Fatalf("%q after %v: its edits %+v taken in give\n%q (%v, added %v), and it\n%q (added %v)", code, did, edits, again.Text(), err, again.Added(), r.Text(), r.Added())
		}
		if !r.Added() { // with lines added, the blank lines before them are gone, and are nowhere
			for i := 1; i <= n; i++ {
				if r.Where(i) != 0 && again.Where(i) != r.Where(i) { // a line taken out may be read as one put anew
					t.Fatalf("%q after %v: line %d is at %d, and by its edits %+v at %d", code, did, i, r.Where(i), edits, again.Where(i))
				}
			}
		}
		// and edits of edits are the same edits
		if back, err := lang.Apply(code, again.Edits()); err != nil || back != r.Text() {
			t.Fatalf("%q after %v: edits of its edits give %q (%v)", code, did, back, err)
		}
	}
}

// Edits a language gives are made as lang.Apply makes them, whatever
// they are; those that do not fit the set are refused whole.
func TestEditsTakenIntoAChange(t *testing.T) {
	code := "a\nb\nc\n"
	for _, edits := range [][]lang.Edit{
		nil,
		{{First: 2, Last: 2, Lines: []string{"B", "B2", ""}}},
		{{First: 1, Last: 3}},
		{{First: 1, Last: 4, Lines: []string{"all"}}},
		{{First: 5, Last: 4, Lines: []string{"", "end", ""}}},
		{{First: 4, Last: 4, Lines: []string{"last", "and more"}}, {First: 1, Last: 0, Lines: []string{"top"}}},
		{{First: 2, Last: 1, Lines: []string{"in"}}, {First: 3, Last: 4, Lines: []string{"x", "y", "z"}}},
	} {
		want, err := lang.Apply(code, edits)
		if err != nil {
			t.Fatal(err)
		}
		r := For(langtest.Taps.Reader, code).Rewrite()
		if err := r.Edit(edits); err != nil || r.Text() != want {
			t.Errorf("%+v: %q (%v), want %q", edits, r.Text(), err, want)
		}
	}
	r := For(langtest.Taps.Reader, code).Rewrite()
	if err := r.Edit([]lang.Edit{{First: 1, Last: 1, Lines: []string{"A"}}, {First: 9, Last: 9}}); err == nil || r.Changed() {
		t.Errorf("edits that do not fit: %v, changed %v", err, r.Changed())
	}
	// the lines of the set keep their numbers through a change of several
	r.SetLine(3, "C")
	if err := r.Edit([]lang.Edit{{First: 1, Last: 1, Lines: []string{"A", "A2"}}}); err != nil || r.Text() != "A\nA2\nb\nC\n" || r.Where(3) != 4 {
		t.Errorf("an edit in a change: %q %v, line 3 at %d", r.Text(), err, r.Where(3))
	}
}
