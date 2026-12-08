package ui

import (
	"strings"
	"testing"
)

// The Tracks page is the tracks with the page to themselves: a row for
// each loop playing, the steps spread across the width, and the keys
// without Alt+c first: ↑↓ choose, ←→ the level, u mute, and Enter goes to
// the loop's code on Play.
func TestTracksPage(t *testing.T) {
	a := layoutApp(t, "default", pageTracks)
	busyDesk(a)
	rows := a.drawText(110, 32)
	text := strings.Join(rows, "\n")
	for _, want := range []string{" tracks ", "1 drums", "2 bass", "6 pad", "▸1", "65%"} {
		if !strings.Contains(text, want) {
			t.Errorf("the Tracks page should show %q\n%s", want, text)
		}
	}
	// the steps take the width: the last one is past the middle of the page
	steps := ""
	for _, r := range rows {
		if strings.Contains(r, "·") && strings.Contains(r, "◆") {
			steps = strings.TrimRight(r, " ")
			break
		}
	}
	if n := len([]rune(steps)); n < 70 {
		t.Errorf("the steps stop at column %d of 110: %q", n, steps)
	}
	press(a, key{kind: kDown}) // bass
	was := track(a, "bass").Level
	press(a, key{kind: kRight}, rk('u'))
	if got := track(a, "bass"); got.Level <= was || !got.Mute {
		t.Errorf("↓ → u on the page: bass at %v (was %v), mute %v", got.Level, was, got.Mute)
	}
	if a.tp.focus {
		t.Error("the page's keys were given to the pane beside the code")
	}
	if !strings.Contains(a.hints(pageTracks), "m pages") {
		t.Errorf("the page's key line: %q", a.hints(pageTracks))
	}
	press(a, key{kind: kEnter})
	if a.page != pagePlay || !strings.Contains(a.ed.Line(a.ed.row), "live_loop :bass") {
		t.Errorf("Enter: page %d, the cursor on %q", a.page, a.ed.Line(a.ed.row))
	}
	// Esc is the page's: back to Play, as from any page
	a.gotoPage(pageTracks)
	press(a, escKey)
	if a.page != pagePlay {
		t.Errorf("Esc left the page at %d", a.page)
	}
}

// The piano roll page is the roll with the page to itself.
func TestPianoRollPage(t *testing.T) {
	a := layoutApp(t, "default", pageRoll)
	busyDesk(a)
	text := strings.Join(a.drawText(110, 32), "\n")
	for _, want := range []string{" piano roll ", "c4", "1 drums", "6 pad"} {
		if !strings.Contains(text, want) {
			t.Errorf("the piano roll page should show %q\n%s", want, text)
		}
	}
	// its width is the page's: a bar line in the left quarter
	for _, r := range a.drawText(110, 32)[4:8] {
		if i := strings.IndexAny(r, "┇"); i >= 0 && len([]rune(r[:i])) > 30 {
			t.Errorf("the roll does not start at the left: %q", r)
		}
	}
	press(a, key{kind: kDown}, rk('u')) // nothing to press
	if a.page != pageRoll {
		t.Error("a key left the page")
	}
}
