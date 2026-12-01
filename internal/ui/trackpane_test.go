package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func chooseApp(t *testing.T) *App {
	t.Helper()
	a := layoutApp(t, "default", pagePlay)
	busyDesk(a) // drums, bass, hats (muted), keys, lead, pad
	return a
}

func press(a *App, ks ...key) {
	for _, k := range ks {
		a.handleKey(k)
	}
}

var escKey = key{kind: kEsc}

// Esc c gives the keys to the Tracks pane, ↑↓ choose, the Mixer's keys act
// on the chosen track only, and Esc gives the keys back to the editor.
func TestTracksPaneKeys(t *testing.T) {
	a := chooseApp(t)
	text := a.ed.Text()
	press(a, escKey, rk('c'))
	if !a.tp.focus {
		t.Fatal("Esc c should give the keys to the Tracks pane")
	}
	if got := a.eng.Snapshot().Tracks[a.chosen(a.eng.Snapshot())].Name; got != "drums" {
		t.Fatalf("starts on %q, want the first track", got)
	}
	press(a, key{kind: kDown}, key{kind: kDown}) // hats
	press(a, rk('u'))
	if track(a, "hats").Mute {
		t.Error("u should unmute the chosen track")
	}
	press(a, key{kind: kLeft}, key{kind: kLeft})
	if got := track(a, "hats").Level; got < 0.89 || got > 0.91 {
		t.Errorf("two steps down is %v, want 90%%", got)
	}
	press(a, rk('s'))
	if !track(a, "hats").Solo {
		t.Error("s should solo the chosen track")
	}
	press(a, rk('s'))
	if track(a, "hats").Solo {
		t.Error("s again should clear the solo")
	}
	if track(a, "drums").Level != 1 || track(a, "drums").Mute {
		t.Error("another track changed")
	}
	if a.ed.Text() != text {
		t.Error("keys meant for the pane reached the editor")
	}
	// the footer shows the pane's keys while it has them
	if h := a.hints(pagePlay); !strings.Contains(h, "↑↓ choose") {
		t.Errorf("footer while choosing: %q", h)
	}
	press(a, escKey)
	if a.tp.focus {
		t.Fatal("Esc should give the keys back to the editor")
	}
	if h := a.hints(pagePlay); !strings.Contains(h, "Esc c tracks") {
		t.Errorf("footer in the editor: %q", h)
	}
	a.escAt = time.Time{} // later than the Esc window, or x would be Esc x
	press(a, rk('x'))
	if a.ed.Text() == text {
		t.Error("typing should reach the editor again")
	}
}

// Esc c while choosing gives the keys back (its Esc does, and the c does
// not take them again); a fresh Esc c later takes them.
func TestTracksPaneEscCToggles(t *testing.T) {
	a := chooseApp(t)
	press(a, escKey, rk('c'))
	press(a, escKey, rk('c'))
	if a.tp.focus {
		t.Fatal("Esc c while choosing should give the keys back")
	}
	press(a, escKey, rk('c'))
	if !a.tp.focus {
		t.Fatal("a fresh Esc c should take them again")
	}
}

// The choice follows the track, not the row, and moves on when its track
// stops; Enter puts the editor on the chosen loop.
func TestTracksPaneChoiceFollowsTrack(t *testing.T) {
	a := chooseApp(t)
	a.ed.SetText("live_loop :drums do\n  sleep 1\nend\n\nlive_loop :pad do\n  sleep 1\nend\n")
	press(a, escKey, rk('c'), key{kind: kEnd})
	v := a.eng.Snapshot()
	if got := v.Tracks[a.chosen(v)].Name; got != "pad" {
		t.Fatalf("End chose %q", got)
	}
	press(a, key{kind: kEnter})
	if a.tp.focus || a.ed.row != 4 {
		t.Errorf("Enter: focus %v, editor row %d, want the editor on line 5", a.tp.focus, a.ed.row)
	}
	// from inside a loop, Esc c starts on that loop
	a.ed.row = 1
	press(a, escKey, rk('c'))
	v = a.eng.Snapshot()
	if got := v.Tracks[a.chosen(v)].Name; got != "drums" {
		t.Errorf("Esc c inside :drums chose %q", got)
	}
}

// With more tracks than fit, the list scrolls to keep the chosen one shown.
func TestTrackWindow(t *testing.T) {
	for _, c := range []struct{ top, sel, n, rows, want int }{
		{0, -1, 3, 5, 0},
		{0, 4, 10, 3, 2},
		{5, 1, 10, 3, 1},
		{8, -1, 10, 3, 7},
		{2, 3, 10, 3, 2},
	} {
		if got := trackWindow(c.top, c.sel, c.n, c.rows); got != c.want {
			t.Errorf("trackWindow(%d, %d, %d, %d) = %d, want %d", c.top, c.sel, c.n, c.rows, got, c.want)
		}
	}
	a := chooseApp(t)
	press(a, escKey, rk('c'), key{kind: kEnd})
	lines := a.drawText(110, 14) // room for three of the six tracks
	if !strings.Contains(strings.Join(lines, "\n"), "▸6 :pad") {
		t.Errorf("the chosen last track is not shown with its marker:\n%s", strings.Join(lines, "\n"))
	}
}

// Every page's key line fits an 80-column terminal whole. Past its room
// Mint drops hints from the front, which is where the important ones are:
// ^E run went first when Esc c tracks was added.
func TestKeyLinesFit80Columns(t *testing.T) {
	check := func(name string, a *App, p page) {
		h := a.hints(p)
		if n := len([]rune(h)); n > 76 {
			t.Errorf("%s: key line is %d cells, room for 76: %q", name, n, h)
		}
	}
	a := chooseApp(t)
	for p := page(0); p < numPages; p++ {
		check(fmt.Sprint("page ", p), a, p)
	}
	a.ps.plug, a.ps.presets = "x", false
	check("plug-in controls", a, pagePlugins)
	a.ps.presets = true
	check("plug-in presets", a, pagePlugins)
	a.ps.plug = ""
	press(a, escKey, rk('c'))
	check("tracks", a, pagePlay)
	press(a, escKey)
	if l := a.drawText(80, 24)[23]; !strings.Contains(l, "^E run") || !strings.Contains(l, "^Q quit") {
		t.Errorf("the Play page's footer at 80 columns: %q", l)
	}
}
