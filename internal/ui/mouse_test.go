package ui

import (
	"fmt"
	"strings"
	"testing"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/min-kit/term"
	"github.com/susynth/susynth-glicol/internal/engine"
)

const mouseW, mouseH = 120, 34

// screenAt draws a's page and finds text on it: the screen row and column
// (from 1, as mouse reports count) of its first character.
func screenAt(t *testing.T, a *App, text string) (row, col int) {
	t.Helper()
	grid := a.drawText(mouseW, mouseH)
	for r, line := range grid {
		if i := strings.Index(line, text); i >= 0 {
			return r + 1, len([]rune(line[:i])) + 1
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", text, strings.Join(grid, "\n"))
	return 0, 0
}

// pianoKey is where the letter r is on the piano drawn at w by h: on the
// row over the piano's foot, which names its first C.
func pianoKey(t *testing.T, a *App, w, h int, r rune) (row, col int) {
	t.Helper()
	grid := a.drawText(w, h)
	for y, line := range grid {
		if y == 0 || !strings.Contains(line, "▀▀") || !strings.Contains(line, "C4") {
			continue
		}
		foot := []rune(line)
		from := strings.Index(line, "C4")
		for x, c := range []rune(grid[y-1]) {
			if c == r && x >= len([]rune(line[:from])) && x < len(foot) && (foot[x] == '▀' || x < len([]rune(line[:from]))+3) {
				return y, x + 1
			}
		}
	}
	t.Fatalf("no key %q on a piano:\n%s", r, strings.Join(grid, "\n"))
	return 0, 0
}

// mpress sends a button (0 left, 2 right, 64 and 65 the wheel, plus 8 for
// Alt) at row, col, and says whether susynth-glicol took it.
func mpress(a *App, btn, row, col int) bool {
	if btn&^(4|8|16) == 0 {
		term.MouseKey(fmt.Sprintf("%d;%d;%d", btn, col, row), true) // the pointer, for a drag
	}
	return a.mouse(&mint.Mouse{Btn: btn, Row: row, Col: col, Click: btn == 0,
		WheelUp: btn == 64, WheelDown: btn == 65})
}

// release lets the left button go at row, col.
func release(a *App, row, col int) {
	term.MouseKey(fmt.Sprintf("0;%d;%d", col, row), false)
	a.pollDrag()
}

// moveTo moves the pointer with the left button held, as a drag does.
func moveTo(a *App, row, col int) {
	term.MouseKey(fmt.Sprintf("32;%d;%d", col, row), true)
	a.pollDrag()
}

func mouseApp(t *testing.T, code string) *App {
	t.Helper()
	a := testApp()
	a.ed = newEditor(code)
	a.lineSnap = a.ed.Lines()
	return a
}

// A click puts the cursor where it lands, and gives the keys to the code.
func TestAClickPutsTheCursorThere(t *testing.T) {
	a := mouseApp(t, "drums: seq 60 _ 60 _ >> sp \\808bd\nbass: saw 55 >> mul 0.3\n")
	a.tp.focus = true
	row, col := screenAt(t, a, "saw 55")
	if !mpress(a, 0, row, col+4) {
		t.Fatal("the click on the code was not taken")
	}
	release(a, row, col+4)
	if a.ed.row != 1 || a.ed.col != len("bass: saw ") {
		t.Fatalf("the cursor is at %d:%d", a.ed.row, a.ed.col)
	}
	if a.tp.focus {
		t.Error("the tool kept the keys after a click on the code")
	}
}

// A double click selects a word, a triple click the line, and a drag what
// it passes over.
func TestClicksAndADragSelect(t *testing.T) {
	a := mouseApp(t, "drums: seq 60 _ 60 _ >> sp \\808bd\nbass: saw 55 >> mul 0.3\n")
	row, col := screenAt(t, a, "saw 55")
	mpress(a, 0, row, col+1)
	mpress(a, 0, row, col+1)
	if got := a.ed.SelectedText(); got != "saw" {
		t.Fatalf("a double click selected %q", got)
	}
	mpress(a, 0, row, col+1)
	release(a, row, col+1)
	if got := a.ed.SelectedText(); got != "bass: saw 55 >> mul 0.3\n" && got != "bass: saw 55 >> mul 0.3" {
		t.Fatalf("a triple click selected %q", got)
	}
	// a drag, from saw to the end of 55, after the double-click time
	a.ms.last.n = 0
	mpress(a, 0, row, col)
	moveTo(a, row, col+6)
	release(a, row, col+6)
	if got := a.ed.SelectedText(); got != "saw 55" {
		t.Fatalf("a drag selected %q", got)
	}
}

// The wheel scrolls the code and leaves the cursor; Alt and the wheel
// turn the number under the pointer.
func TestTheWheelScrollsAndAltTurnsANumber(t *testing.T) {
	var b strings.Builder
	for i := range 80 {
		fmt.Fprintf(&b, "c%d: sin %d >> mul 0.1\n", i, 200+i)
	}
	a := mouseApp(t, b.String())
	row, col := screenAt(t, a, "c0:")
	mpress(a, 65, row, col)
	if a.ed.top != 3 || a.ed.row != 0 {
		t.Fatalf("after the wheel: top %d, cursor on line %d", a.ed.top, a.ed.row)
	}
	row, col = screenAt(t, a, "sin 203")
	mpress(a, 64|8, row, col+5)
	if got := a.ed.Line(3); !strings.Contains(got, "sin 204") {
		t.Fatalf("Alt and the wheel up left %q", got)
	}
	// a key brings the view back to the cursor
	a.handleKey(key{kind: kRight})
	if a.ed.free {
		t.Error("a key left the view where the wheel put it")
	}
}

// The right button opens a menu of the code's keys; what is chosen is
// done.
func TestTheRightButtonOpensAMenu(t *testing.T) {
	a := mouseApp(t, "bass: saw 55 >> mul 0.3\n")
	var offered []string
	a.ms.choose = func(title string, items []string) (string, bool) {
		offered = items
		return "Select all  ^A", true
	}
	row, col := screenAt(t, a, "saw 55")
	mpress(a, 2, row, col)
	if len(offered) == 0 || !strings.Contains(strings.Join(offered, "|"), "Run this block") {
		t.Fatalf("the menu offered %q", offered)
	}
	if got := a.ed.SelectedText(); !strings.HasPrefix(got, "bass: saw 55") {
		t.Fatalf("choosing Select all selected %q", got)
	}
}

// On the Mixer beside the code, m and s under a strip mute and solo it,
// and a click on its fader sets the level there.
func TestTheMixerTakesClicks(t *testing.T) {
	a := testApp()
	busyDesk(a)
	a.showSide(sideMixer)
	trackNamed := func(name string) (id int, mute, solo bool, level float64) {
		for _, tr := range a.eng.Snapshot().Tracks {
			if tr.Name == name {
				return tr.ID, tr.Mute, tr.Solo, tr.Level
			}
		}
		t.Fatalf("no track %s", name)
		return
	}
	id, _, _, before := trackNamed("lead")
	_ = id
	nameRow, nameCol := screenAt(t, a, "lead") // with its number before it when there is room
	if line := []rune(a.drawText(mouseW, mouseH)[nameRow-1]); nameCol > 2 && line[nameCol-2] == ' ' && line[nameCol-3] >= '0' && line[nameCol-3] <= '9' {
		nameCol -= 2 // "5 lead": the strip starts at its number
	}
	grid := a.drawText(mouseW, mouseH)
	// the strip's m s is on the first row under it that says "m s"
	msRow := 0
	for r := nameRow; r < len(grid); r++ {
		if line := []rune(grid[r]); nameCol-1+3 <= len(line) && string(line[nameCol-1:nameCol-1+3]) == "m s" {
			msRow = r + 1
			break
		}
	}
	if msRow == 0 {
		t.Fatalf("no m s under the lead strip:\n%s", strings.Join(grid, "\n"))
	}
	mpress(a, 0, msRow, nameCol)
	if _, mute, _, _ := trackNamed("lead"); !mute {
		t.Error("a click on m did not mute the strip")
	}
	a.drawText(mouseW, mouseH)
	mpress(a, 0, msRow, nameCol+2)
	if _, _, solo, _ := trackNamed("lead"); !solo {
		t.Error("a click on s did not solo the strip")
	}
	if !a.tp.focus {
		t.Error("the Mixer did not take the keys when clicked")
	}
	// the fader's top row is the loudest it goes
	a.drawText(mouseW, mouseH)
	mpress(a, 0, nameRow+3, nameCol+1)
	release(a, nameRow+3, nameCol+1)
	if _, _, _, after := trackNamed("lead"); after <= before {
		t.Errorf("a click at the top of the fader left the level at %.2f (was %.2f)", after, before)
	}
	// and the wheel turns it down
	_, _, _, top := trackNamed("lead")
	a.drawText(mouseW, mouseH)
	mpress(a, 65, nameRow, nameCol)
	if _, _, _, now := trackNamed("lead"); now >= top {
		t.Errorf("the wheel down left the level at %.2f", now)
	}
}

// The MIDI device: its keys play, and a fader follows the pointer.
func TestTheMIDIDeviceTakesClicks(t *testing.T) {
	a := mouseApp(t, "lead: saw 55 >> mul 0.3\n")
	a.showSide(sideDevice)
	row, col := pianoKey(t, a, mouseW, mouseH, 'd')
	mpress(a, 0, row, col)
	if a.vd.lastKey != 'd' {
		t.Fatalf("a click on the key d played %q", a.vd.lastKey)
	}
	row, col = screenAt(t, a, "1 ━━")
	mpress(a, 0, row, col+13) // the track's last cell
	if got := a.vd.faders[0]; got != 127 {
		t.Fatalf("a click on fader 1's last cell set it to %d", got)
	}
	moveTo(a, row, col+6) // its fifth cell
	if got := a.vd.faders[0]; got < 50 || got > 70 {
		t.Fatalf("fader 1 followed the pointer to %d", got)
	}
	release(a, row, col+4)
}

// A click that no part of susynth-glicol's drawing takes goes on to Mint,
// and Alt+O gives the mouse back to the terminal.
func TestWhatIsNotTakenGoesToMintAndAltOSwitches(t *testing.T) {
	a := mouseApp(t, "bass: saw 55\n")
	a.drawText(mouseW, mouseH)
	if mpress(a, 0, mouseH, mouseW) {
		t.Error("a click on the footer was taken")
	}
	t.Cleanup(func() { mint.SetMouse(true) })
	a.handleKey(key{kind: kRune, r: 'O', alt: true})
	if !a.cfg.MouseOff {
		t.Fatal("Alt+O did not give the mouse back")
	}
	a.handleKey(key{kind: kRune, r: 'O', alt: true})
	if a.cfg.MouseOff {
		t.Fatal("Alt+O did not take the mouse again")
	}
}

// On the Tracks page a click chooses a track; on a page of lists, Mint
// takes the clicks.
func TestTracksTakeClicksAndListsAreMints(t *testing.T) {
	a := testApp()
	busyDesk(a)
	a.gotoPage(pageTracks)
	var id int
	for _, tr := range a.eng.Snapshot().Tracks {
		if tr.Name == "lead" {
			id = tr.ID
		}
	}
	row, col := screenAt(t, a, fmt.Sprintf("%d lead", id))
	if !mpress(a, 0, row, col) || a.tp.id != id {
		t.Fatalf("a click on lead chose track %d", a.tp.id)
	}
	a.gotoPage(pageSets)
	a.drawText(mouseW, mouseH)
	if mpress(a, 0, 5, 20) {
		t.Error("susynth-glicol took a click on the Sets page's list, which is Mint's")
	}
}

// A drag from a double click keeps the word: past its end it grows from
// its start, before its start from its end, and back inside it is the
// word again. A plain drag back to where it began selects nothing.
func TestADragFromAWordKeepsTheWord(t *testing.T) {
	a := mouseApp(t, "bass: saw 55 >> mul 0.3\n")
	row, col := screenAt(t, a, "saw 55")
	mpress(a, 0, row, col+1)
	mpress(a, 0, row, col+1) // "saw"
	moveTo(a, row, col+6)
	if got := a.ed.SelectedText(); got != "saw 55" {
		t.Fatalf("dragged right: %q", got)
	}
	moveTo(a, row, col-3)
	if got := a.ed.SelectedText(); got != "s: saw" {
		t.Fatalf("dragged left of the word: %q", got)
	}
	moveTo(a, row, col+2)
	if got := a.ed.SelectedText(); got != "saw" {
		t.Fatalf("back inside the word: %q", got)
	}
	release(a, row, col+2)

	a.ms.last.n = 0
	mpress(a, 0, row, col)
	moveTo(a, row, col+4)
	moveTo(a, row, col)
	if got := a.ed.SelectedText(); got != "" {
		t.Fatalf("a drag back to its start still selects %q", got)
	}
	release(a, row, col)
}

// A key ends a drag, and so does leaving the page it began on: the
// pointer moving afterwards changes nothing.
func TestAKeyOrAnotherPageEndsADrag(t *testing.T) {
	a := mouseApp(t, "bass: saw 55 >> mul 0.3\n")
	row, col := screenAt(t, a, "saw 55")
	mpress(a, 0, row, col)
	moveTo(a, row, col+3)
	a.dropDrag() // what Mint's Grab does on a key
	moveTo(a, row, col+6)
	if got := a.ed.SelectedText(); got != "saw" {
		t.Fatalf("after a key the drag went on: %q", got)
	}
	release(a, row, col+6)
	a.ms.last.n = 0
	mpress(a, 0, row, col)
	a.gotoPage(pageTracks)
	moveTo(a, row, col+6)
	if a.ms.drag != nil || a.ed.SelectedText() != "" {
		t.Fatalf("the drag went on over another page: %q", a.ed.SelectedText())
	}
}

// With nothing playing, the Tracks have no menu to offer.
func TestNoMenuForTracksWithNothingPlaying(t *testing.T) {
	a := mouseApp(t, "bass: saw 55\n")
	a.eng = engine.New()
	if m := a.toolMenu(sideTracks); m != nil {
		t.Fatalf("offered %d items", len(m))
	}
}
