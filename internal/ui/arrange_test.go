package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

const songSet = "// a song\n// bpm 120\n// section intro 4 bars: drums pad\n// section verse 8 bars: drums pad bass\n// section chorus 8 bars: all\n// chorus tempo 132\n\ndrums: seq 60 60 60 60 >> bd 0.2\npad: seq 60 _ 64 _ >> sawsynth 0.3 0.5 >> mul 0.1\nbass: seq 36 _ 36 _ >> sawsynth 0.01 0.2\n"

func paneText(a *App, w, h int) string {
	f := newFrame(w, h, a.th.Base)
	switch a.side {
	case sideArrange:
		a.drawArrange(f, w, h)
	case sideAutomation:
		a.drawAutomation(f, w, h)
	case sideDevice:
		a.drawDevice(f, w, h)
	}
	var b strings.Builder
	for y := 0; y < h; y++ {
		row := make([]rune, w)
		for x := 0; x < w; x++ {
			row[x] = f.cells[y*w+x].r
		}
		b.WriteString(strings.TrimRight(string(row), " ") + "\n")
	}
	return b.String()
}

func hit(a *App, keys ...any) {
	for _, k := range keys {
		switch k := k.(type) {
		case rune:
			a.handleKey(key{kind: kRune, r: k})
		case keyKind:
			a.handleKey(key{kind: k})
		}
	}
}

func typeIn(a *App, text string) {
	if a.prompt == nil {
		return
	}
	a.prompt.buf = []rune(text)
	a.handleKey(key{kind: kEnter})
}

// Alt+A shows the song as a grid, and each key in it writes the section
// lines: a chain in or out, bars, tempo, key, a new section, the order.
func TestAltATheArrangementWritesTheSectionLines(t *testing.T) {
	a := testApp()
	a.ed = newEditor(songSet)
	a.lineSnap = a.ed.Lines()
	a.handleKey(key{kind: kRune, r: 'A', alt: true})
	if a.side != sideArrange || !a.tp.focus {
		t.Fatalf("the pane: %v %v", a.side, a.tp.focus)
	}
	got := paneText(a, 46, 10)
	want := "ARRANGEMENT · 3 sections · 20 bars · 0:39\n" +
		"       intro  verse  chorus\n" +
		"bars       4      8       8\n" +
		"tempo    120    120     132\n" +
		"key        ·      ·       ·\n" +
		"level      ·      ·       ·\n" +
		"drums      ■      ■       ■\n" +
		"pad        ■      ■       ■\n" +
		"bass       ·      ■       ■\n\n"
	if got != want {
		t.Fatalf("drawn:\n%s\nwant:\n%s", got, want)
	}
	has := func(what, line string) {
		t.Helper()
		if !strings.Contains(a.ed.Text(), line+"\n") {
			t.Fatalf("%s: no line %q in\n%s\n(said %q)", what, line, a.ed.Text(), lastSaid(a))
		}
	}
	// the bass into the intro: down to its row, Space
	hit(a, kDown, kDown, kDown, kDown, kDown, kDown, ' ')
	has("a chain in: now every chain", "// section intro 4 bars: all")
	hit(a, ' ')
	has("and out again", "// section intro 4 bars: drums pad")
	// bars, tempo and key, stepped and typed
	hit(a, kHome, kUp, kUp, kUp, kUp, kUp, kUp, '+', '+')
	has("bars up", "// section intro 6 bars: drums pad")
	hit(a, kEnter)
	typeIn(a, "16")
	has("bars typed", "// section intro 16 bars: drums pad")
	hit(a, kDown, '-')
	has("tempo down from the set's", "// intro tempo 119")
	hit(a, '0')
	if strings.Contains(a.ed.Text(), "intro tempo") {
		t.Fatalf("0 did not take the tempo out:\n%s", a.ed.Text())
	}
	hit(a, kEnter)
	typeIn(a, "90.5")
	has("tempo typed", "// intro tempo 90.5")
	hit(a, kDown, '+', '+', '+')
	has("key up three", "// intro key +3")
	hit(a, kEnter)
	typeIn(a, "-2")
	has("key typed", "// intro key -2")
	hit(a, kDown, '-', '-')
	has("level down two", "// intro level -2 dB")
	hit(a, kEnter)
	typeIn(a, "+1.5 dB")
	has("level typed", "// intro level +1.5 dB")
	if ms := glicoltest.Mistakes(a.ed.Text()); len(ms) != 0 {
		t.Fatalf("mistakes: %+v", ms)
	}
	// a new section after the verse, renamed, moved first; then deleted
	hit(a, kRight, 'n')
	has("a new section", "// section verse2 8 bars: drums pad bass")
	if a.arr.col != 2 {
		t.Errorf("the cursor is on section %d", a.arr.col)
	}
	hit(a, 'r')
	typeIn(a, "bridge")
	has("renamed", "// section bridge 8 bars: drums pad bass")
	hit(a, '<', '<')
	if names := sectionsOf(a); names != "bridge intro verse chorus" || a.arr.col != 0 {
		t.Fatalf("moved: %s, cursor %d", names, a.arr.col)
	}
	hit(a, '<')
	if !said(a, "at the end already") {
		t.Errorf("moved past the first: %q", lastSaid(a))
	}
	hit(a, 'x')
	if sectionsOf(a) != "bridge intro verse chorus" || !said(a, "x again takes the section bridge out") {
		t.Fatalf("deleted at once: %q", lastSaid(a))
	}
	hit(a, 'x')
	if sectionsOf(a) != "intro verse chorus" {
		t.Fatalf("not deleted: %s", sectionsOf(a))
	}
	hit(a, 'l')
	has("goes round", "// song repeat")
	if !strings.Contains(paneText(a, 60, 9), "goes round") {
		t.Error("the pane does not say the song goes round")
	}
	hit(a, 'l')
	if strings.Contains(a.ed.Text(), "song repeat") {
		t.Error("still goes round")
	}
	// what cannot be: said, and nothing written
	before := a.ed.Text()
	hit(a, kHome, kUp, kUp, kUp, kUp, kUp, kEnter)
	typeIn(a, "0")
	hit(a, kDown, kEnter)
	typeIn(a, "9")
	hit(a, kDown, kEnter)
	typeIn(a, "40")
	hit(a, 'r')
	typeIn(a, "verse")
	if a.ed.Text() != before {
		t.Errorf("something that cannot be was written:\n%s", a.ed.Text())
	}
	hit(a, kEsc)
	if a.tp.focus {
		t.Error("Esc did not give the keys back")
	}
	// one undo takes back one change
	a.ed.Undo()
	if !strings.Contains(a.ed.Text(), "song repeat") {
		t.Error("undo did not bring the repeat back")
	}
}

func sectionsOf(a *App) string {
	var names []string
	for _, s := range glicoltest.Set(a.ed.Text()).Song.Sections {
		names = append(names, s.Name)
	}
	return strings.Join(names, " ")
}

// A set with no sections is given its first by n.
func TestTheArrangementMakesTheFirstSection(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// mine\n\nkick: seq 60 60 >> bd 0.2\n")
	a.lineSnap = a.ed.Lines()
	a.handleKey(key{kind: kRune, r: 'A', alt: true})
	if !strings.Contains(paneText(a, 60, 6), "This set has no sections") || !said(a, "n makes the first") {
		t.Fatalf("an empty arrangement: %q\n%s", lastSaid(a), paneText(a, 60, 6))
	}
	hit(a, ' ', 'x', '+', 'n')
	if a.ed.Text() != "// mine\n// section intro 8 bars: all\n\nkick: seq 60 60 >> bd 0.2\n" {
		t.Fatalf("the first section:\n%q", a.ed.Text())
	}
	if !strings.Contains(paneText(a, 60, 6), "ARRANGEMENT · 1 section · 8 bars") {
		t.Errorf("drawn:\n%s", paneText(a, 60, 6))
	}
}

// Alt+W shows a control's moves as points, and each key writes its line.
func TestAltWTheAutomationEditorWritesTheMoves(t *testing.T) {
	a := testApp()
	a.ed = newEditor("drums: seq 60 60 >> bd 0.2\nbass: seq 36 _ >> sawsynth 0.01 0.2\n\n// move 0 level drums 1\n// move 8 level drums 0.5 over 4\n// move 4 filter bass 800\n")
	a.lineSnap = a.ed.Lines()
	a.handleKey(key{kind: kRune, r: 'W', alt: true})
	if a.side != sideAutomation || !a.tp.focus {
		t.Fatalf("the pane: %v %v", a.side, a.tp.focus)
	}
	got := paneText(a, 48, 9)
	for _, want := range []string{"AUTOMATION · level drums · 1 of 2", "beat 0 … 16 (bar 5)", "  0         1              at once    bar 1", "  8         0.5            over 4     bar 3"} {
		if !strings.Contains(got, want) {
			t.Fatalf("no %q in\n%s", want, got)
		}
	}
	curve := strings.Split(got, "\n")[2]
	if !strings.HasPrefix(curve, "████") || !strings.HasSuffix(curve, "▁▁▁▁") {
		t.Errorf("the curve: %q", curve)
	}
	has := func(what, line string) {
		t.Helper()
		if !strings.Contains(a.ed.Text(), line+"\n") {
			t.Fatalf("%s: no line %q in\n%s\n(said %q)", what, line, a.ed.Text(), lastSaid(a))
		}
	}
	hit(a, kDown, kLeft, kLeft)
	has("value down", "// move 8 level drums 0.4 over 4")
	hit(a, ']', '}')
	has("beat later", "// move 9.25 level drums 0.4 over 4")
	hit(a, 'O', 'O', 'O', 'O', 'O')
	has("no glide", "// move 9.25 level drums 0.4")
	hit(a, 'o')
	has("a glide", "// move 9.25 level drums 0.4 over 1")
	hit(a, kEnter)
	typeIn(a, "12 0.8 2")
	has("typed", "// move 12 level drums 0.8 over 2")
	hit(a, 'n')
	has("a new point", "// move 16 level drums 0.8 over 2")
	if a.auto.sel != 2 {
		t.Errorf("the cursor is on point %d", a.auto.sel)
	}
	// moved before the others, the cursor goes with it
	hit(a, kEnter)
	typeIn(a, "0.5 0.2")
	hit(a, '[')
	has("moved to the front", "// move 0 level drums 0.2")
	if a.auto.sel != 1 { // after the point that was at beat 0 already
		t.Errorf("the cursor did not follow the point: %d", a.auto.sel)
	}
	hit(a, 'x')
	if !strings.Contains(a.ed.Text(), "// move 0 level drums 0.2") || !said(a, "x again deletes the point") {
		t.Fatalf("deleted at once: %q", lastSaid(a))
	}
	hit(a, 'x')
	if strings.Contains(a.ed.Text(), "// move 0 level drums 0.2") {
		t.Fatal("not deleted")
	}
	// the next control: a filter moves in parts of an octave
	hit(a, kTab)
	if a.auto.target != "filter bass" {
		t.Fatalf("Tab: %q", a.auto.target)
	}
	hit(a, kLeft, kLeft, kLeft, kLeft)
	has("an octave down", "// move 4 filter bass 400")
	// a new control
	hit(a, 'a')
	typeIn(a, "mute bass")
	has("a mute", "// move 0 mute bass off")
	if a.auto.target != "mute bass" {
		t.Errorf("shown: %q", a.auto.target)
	}
	hit(a, kRight)
	has("toggled", "// move 0 mute bass on")
	hit(a, 'o')
	if !said(a, "it has no glide") {
		t.Errorf("a mute's glide: %q", lastSaid(a))
	}
	before := a.ed.Text()
	for typed, why := range map[string]string{"level nothing": "no chain called nothing", "volume": "a control is level CHAIN", "mute bass": "has its points already"} {
		hit(a, 'a')
		typeIn(a, typed)
		if a.ed.Text() != before || !said(a, why) {
			t.Errorf("%q: %q", typed, lastSaid(a))
		}
	}
	hit(a, kEnter)
	typeIn(a, "x on")
	hit(a, kEnter)
	typeIn(a, "2 maybe")
	if a.ed.Text() != before {
		t.Error("a point that cannot be was written")
	}
	if ms := glicoltest.Mistakes(a.ed.Text()); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
}

// A set with no moves is given its first control by a.
func TestTheAutomationEditorAddsTheFirstControl(t *testing.T) {
	a := testApp()
	a.ed = newEditor("drums: seq 60 60 >> bd 0.2\n")
	a.lineSnap = a.ed.Lines()
	a.handleKey(key{kind: kRune, r: 'W', alt: true})
	if !strings.Contains(paneText(a, 60, 6), "This set has no moves") {
		t.Fatalf("drawn:\n%s", paneText(a, 60, 6))
	}
	hit(a, kLeft, 'x', 'n', 'a')
	typeIn(a, "filter drums")
	if a.ed.Text() != "drums: seq 60 60 >> bd 0.2\n\n// move 0 filter drums 20000\n" {
		t.Fatalf("the first control: %q", a.ed.Text())
	}
}
