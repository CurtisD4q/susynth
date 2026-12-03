package ui

import (
	"strings"
	"testing"
)

// The gutter shows line numbers of up to four digits whole: it is two
// digits wide for a short file and grows with the file.
func TestLineNumbersUpToFourDigits(t *testing.T) {
	for _, c := range []struct{ lines, digits int }{{1, 2}, {99, 2}, {100, 3}, {999, 3}, {1000, 4}, {9999, 4}, {25000, 4}} {
		if got := gutterDigits(c.lines); got != c.digits {
			t.Errorf("gutterDigits(%d) = %d, want %d", c.lines, got, c.digits)
		}
	}
	if lineNumber(7, 2) != " 7" || lineNumber(123, 3) != "123" || lineNumber(42, 4) != "  42" || lineNumber(9999, 4) != "9999" || lineNumber(12345, 4) != "2345" {
		t.Error("lineNumber")
	}
	for _, n := range []int{150, 1234, 9999} {
		a := testApp()
		a.ed = newEditor(strings.Repeat("sleep 1\n", n-1) + "play 60")
		a.lineSnap = a.ed.Lines()
		a.ed.row = n - 1 // the last line
		text := frameText(a)
		for _, want := range []int{n - 1, n} {
			num := lineNumber(want, gutterDigits(n))
			if !strings.Contains(text, num+" sleep 1") && !strings.Contains(text, num+" play 60") {
				t.Errorf("%d lines: line %d's number is not whole in\n%s", n, want, text)
			}
		}
	}
}
