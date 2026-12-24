package ui

import (
	"strings"
	"testing"
)

// A refusal that fits its row is one row, as it always was; one that does
// not goes on over more rows with nothing left out, so the address of the
// module to add can be read.
func TestARefusalTooLongForItsRowIsShownWhole(t *testing.T) {
	short := codeErr{Line: 3, Text: "no such node: sqr"}
	long := codeErr{Line: 1, Text: "reverb is not found: it is an effect the sonicpi module brings, and that module is not added (susynth modules add; https://github.com/CurtisD4q/susynth-sonicpi-module)"}

	rows := refusalRows([]codeErr{short}, 60, 7, 14)
	if len(rows) != 1 || rows[0] != "✗ "+short.String() {
		t.Fatalf("a short refusal should be its one row, got %q", rows)
	}

	rows = refusalRows([]codeErr{short, long}, 60, 7, 14)
	if len(rows) < 3 || rows[0] != "✗ "+short.String() {
		t.Fatalf("the short one first and the long one over more rows, got %q", rows)
	}
	for _, r := range rows {
		if n := len([]rune(r)); n > 60 {
			t.Errorf("a row of %d cells in a pane of 60: %q", n, r)
		}
	}
	whole := strings.Join(strings.Fields(strings.Join(rows[1:], " ")), " ")
	if whole != "✗ "+long.String() {
		t.Errorf("the long refusal is not whole:\n got %q\nwant %q", whole, "✗ "+long.String())
	}

	// more than the room: the newest are kept, and the newest is never dropped
	rows = refusalRows([]codeErr{long, long, long}, 60, 7, 5)
	if len(rows) == 0 || len(rows) > 5 || !strings.HasPrefix(rows[0], "✗ ") {
		t.Errorf("three long refusals in five rows: %q", rows)
	}
	// a word longer than a row is broken, not dropped
	rows = wrapWhole("see "+strings.Repeat("x", 50), 20, 2)
	if got := strings.Join(strings.Fields(strings.Join(rows, "")), ""); got != "see"+strings.Repeat("x", 50) {
		t.Errorf("a long word was not kept whole: %q", rows)
	}
}
