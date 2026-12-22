package ui

import (
	mint "github.com/CurtisD4q/min-kit"
	"os"
	"strings"
	"testing"
	"time"
)

// sideText is the pane beside the code drawn at w by h, as text.
func sideText(a *App, w, h int) string {
	f := newFrame(w, h, a.th.Base)
	a.drawSidePane(f, w, h)
	var b strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c, _ := f.at(x, y)
			b.WriteRune(c.r)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Alt+r then a number puts that tool in the pane; + and - step through
// them, round the ends, with Alt held or not. Anything else changes
// nothing, and the editor gets none of it.
func TestAltRChoosesThePanesTool(t *testing.T) {
	a := chooseApp(t)
	text := a.ed.Text()
	for _, c := range []struct {
		keys []key
		want sidePane
	}{
		{[]key{altKey('r'), rk('3')}, sideMixer},
		{[]key{altKey('r'), rk('+')}, sideLog},
		{[]key{altKey('r'), altKey('-')}, sideMixer},
		{[]key{altKey('r'), altKey('5')}, sideSounds},
		{[]key{altKey('r'), rk('6')}, sidePlugins},
		{[]key{altKey('r'), rk('=')}, sideArrange},
		{[]key{altKey('r'), rk('8')}, sideAutomation},
		{[]key{altKey('r'), rk('9')}, sideDevice},
		{[]key{altKey('r'), rk('c')}, sideChain},
		{[]key{altKey('r'), rk('s')}, sideSong},
		{[]key{altKey('r'), rk('w')}, sideSample},
		{[]key{altKey('r'), rk('=')}, sideSample}, // after the last tool: the code alone
		{[]key{altKey('r'), rk('=')}, sideTracks}, // and round the end
		{[]key{altKey('r'), rk('-')}, sideTracks}, // back to the code alone
		{[]key{altKey('r'), rk('-')}, sideSample},
		{[]key{altKey('r'), rk('x')}, sideSample},
		{[]key{altKey('r'), escKey}, sideSample},
		{[]key{altKey('r'), rk('4')}, sideLog},
		{[]key{altKey('r'), rk('2')}, sideRoll},
		{[]key{altKey('r'), rk('1')}, sideTracks},
	} {
		press(a, c.keys...)
		if a.side != c.want || a.awaiting != "" {
			t.Fatalf("%v: pane %d (waiting %q), want %d", c.keys, a.side, a.awaiting, c.want)
		}
	}
	if a.ed.Text() != text {
		t.Error("keys after Alt+r reached the editor")
	}
}

// The Mixer in the pane has the keys after Alt+c, keeps its own strip
// apart from the Mixer page's, and Esc gives the keys back.
func TestMixerInThePane(t *testing.T) {
	a := chooseApp(t)
	text := a.ed.Text()
	press(a, altKey('r'), rk('3'))
	if txt := sideText(a, 44, 24); !strings.Contains(txt, "drums") || !strings.Contains(txt, "bass") {
		t.Fatalf("the Mixer's strips in the pane:\n%s", txt)
	}
	press(a, altKey('c'))
	if !a.tp.focus {
		t.Fatal("Alt+c gives the Mixer in the pane the keys")
	}
	if !a.sideps.wide || !a.sideps.slim {
		t.Fatal("the Mixer in the pane is the slim desk, its faders upright")
	}
	press(a, key{kind: kRight}, rk('u')) // the second strip: bass
	if !track(a, "bass").Mute {
		t.Error("u in the pane mutes the strip under its cursor")
	}
	if a.ps.strip != 0 || a.sideps.strip != 1 {
		t.Errorf("the pane's strip %d, the page's %d: the pane keeps its own", a.sideps.strip, a.ps.strip)
	}
	if !strings.Contains(a.hints(pagePlay), "Esc back") {
		t.Errorf("the key line is the Mixer's: %q", a.hints(pagePlay))
	}
	press(a, escKey)
	if a.tp.focus || a.ed.Text() != text {
		t.Error("Esc gives the keys back, and nothing was typed")
	}
}

// Sounds in the pane: ↑↓ move, ←→ fold, i inserts the example.
func TestSoundsInThePane(t *testing.T) {
	a := chooseApp(t)
	press(a, altKey('r'), rk('5'), altKey('c'))
	if txt := sideText(a, 44, 24); !strings.Contains(txt, "▾ ") {
		t.Fatalf("Sounds' groups in the pane:\n%s", txt)
	}
	before := len(a.ed.lines)
	press(a, key{kind: kDown}, rk('i'))
	if a.sideps.sel != 1 || a.ps.sel != 0 {
		t.Errorf("the pane's place %d, the page's %d", a.sideps.sel, a.ps.sel)
	}
	if len(a.ed.lines) <= before || a.page != pagePlay {
		t.Error("i puts the sound's example in the set, staying on Play")
	}
	press(a, key{kind: kUp}, key{kind: kLeft}) // fold the first group
	if rows := a.withSideRows(); len(rows) > 0 && !a.sideps.closed[rows[0].group] {
		t.Error("← on a group folds it")
	}
}

func (a *App) withSideRows() (rows []soundRow) {
	a.withSide(func() { rows = a.soundRows() })
	return rows
}

// Plug-ins in the pane: the set's plug-ins; Enter opens one's controls,
// + changes one, ← goes back to the list.
func TestPlugInsInThePane(t *testing.T) {
	a, _ := plugApp(t)
	a.gotoPage(pagePlay)
	press(a, altKey('r'), rk('6'), altKey('c'))
	txt := sideText(a, 44, 24)
	if !strings.Contains(txt, "in the set") {
		t.Fatalf("the set's plug-ins in the pane:\n%s", txt)
	}
	press(a, key{kind: kEnter})
	if a.sideps.plug == "" || a.ps.plug != "" {
		t.Fatalf("Enter opens the controls in the pane only: pane %q, page %q", a.sideps.plug, a.ps.plug)
	}
	if txt := sideText(a, 44, 24); !strings.Contains(txt, a.sideps.plug+" · ") {
		t.Errorf("its controls:\n%s", txt)
	}
	press(a, key{kind: kBackspace})
	if a.sideps.plug != "" {
		t.Error("Backspace goes back to the list")
	}
}

// The Help page has the Layout rows (they were a page of their own) in a
// pane beside the keys: the pane's tools, then the pages that open in a
// window; it says which tool the pane shows, Tab is left to Mint to reach
// it, and Enter on a window runs the terminal.
func TestLayoutIsOnTheHelpPage(t *testing.T) {
	a := viewApp(t)
	s := a.screen(pageHelp)
	if len(s.Panes) != 1 || s.Panes[0].Title != "Layout" || s.TopTitle != "Keys" {
		t.Fatalf("the keys, and a Layout pane beside them: %q and %d panes", s.TopTitle, len(s.Panes))
	}
	// two headings and a spacer, the pane's tools and the code alone, a
	// row per window and a note
	if rows := s.Panes[0].Sections[0].Rows; len(rows) != 3+len(sideTools)+1+len(viewPages)+1+1 { // and the code window
		t.Fatalf("the Layout pane has %d rows", len(rows))
	}
	if a.grab(nil, &mint.Key{Name: "\t"}) {
		t.Error("susynth-glicol took Tab on Help, so the Layout rows cannot be reached")
	}
	for _, n := range pageNames {
		if n == "Layout" {
			t.Error("Layout is still a page")
		}
	}
	if len(pageIcons) != int(numPages) {
		t.Error("every page has an icon")
	}
	a.showSide(sideSounds)
	if a.side != sideSounds || !strings.Contains(s.Panes[0].Info(), "Sounds") {
		t.Errorf("the pane says what is beside the code: %q", s.Panes[0].Info())
	}
	// what Enter on a row runs: with a terminal named, no question first
	dir := t.TempDir()
	script := dir + "/term.sh"
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+dir+"/ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.cfg.ViewTerm = script + " -e {cmd}"
	a.askOpenView(viewPages[2])
	var b []byte
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && len(b) == 0; time.Sleep(20 * time.Millisecond) {
		b, _ = os.ReadFile(dir + "/ran")
	}
	if !strings.Contains(string(b), "view\nmixer\n") {
		t.Errorf("the Mixer's window was not opened: %q", b)
	}
}
