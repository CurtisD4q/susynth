package ui

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// Whatever a command writes into the set is one edit: ^Z takes all of it
// back and nothing else, and ^Y makes it again.
func TestWhatACommandWritesIsOneEditToUndo(t *testing.T) {
	for name, write := range map[string]func(a *App){
		"an example":  func(a *App) { a.insertExample(soundItem{example: "lead: sin 440\n  >> mul 0.1"}) },
		"a plug-in":   func(a *App) { a.putInLoop("bass", plugin.Info{Name: "Odin2", Kind: plugin.Instrument}, "") },
		"a new chain": func(a *App) { a.newPlugLoop(plugin.Info{Name: "Odin2", Kind: plugin.Instrument}, "") },
		"a nudge":     func(a *App) { a.ed.row, a.ed.col = 2, 9; a.nudge(1, false) },
	} {
		a := testApp()
		a.ed.row, a.ed.col = 5, 3
		a.ed.Checkpoint("type")
		a.ed.Insert('x') // typed just before: not to be undone with it
		a.edited()
		before := a.ed.Text()
		write(a)
		after := a.ed.Text()
		if after == before {
			t.Errorf("%s: nothing was written", name)
			continue
		}
		if !a.dirty {
			t.Errorf("%s: the set does not know it has changed", name)
		}
		if !a.ed.Undo() || a.ed.Text() != before {
			t.Errorf("%s: undone, the set is\n%s\nand was\n%s", name, a.ed.Text(), before)
		}
		if !a.ed.Redo() || a.ed.Text() != after {
			t.Errorf("%s: made again, the set is\n%s", name, a.ed.Text())
		}
	}
}

// A line put above the cursor's leaves the cursor on its line; what is
// added at the end takes the cursor to the end of it.
func TestTheCursorFollowsItsLine(t *testing.T) {
	a := testApp()
	a.ed.row, a.ed.col = 4, 5 // in "  >> mul 0.3"
	a.putInLoop("bass", plugin.Info{Name: "Some Reverb", Kind: plugin.Effect}, "")
	if got := a.ed.Line(1); got != "// bass through Some Reverb" {
		t.Fatalf("line 2 is %q", got)
	}
	if a.ed.row != 5 || a.ed.col != 5 || a.ed.Line(a.ed.row) != "  >> mul 0.3" {
		t.Errorf("the cursor is at %d:%d, on %q", a.ed.row, a.ed.col, a.ed.Line(a.ed.row))
	}
	a.insertExample(soundItem{example: "lead: sin 440\n  >> mul 0.1\n"})
	if a.ed.row != len(a.ed.lines)-1 || a.ed.Line(a.ed.row) != "  >> mul 0.1" || a.ed.col != len("  >> mul 0.1") {
		t.Errorf("the cursor is at %d:%d of %d lines", a.ed.row, a.ed.col, len(a.ed.lines))
	}
	if !strings.HasSuffix(a.ed.Text(), "// the end\n\nlead: sin 440\n  >> mul 0.1\n") {
		t.Errorf("the set ends\n%s", a.ed.Text())
	}
}

// A set that is empty gets what is added with no blank lines before it.
func TestAnExampleIsTheFirstLineOfAnEmptySet(t *testing.T) {
	a := testApp()
	a.ed.SetText("")
	a.lineSnap = a.ed.Lines()
	a.insertExample(soundItem{example: "lead: sin 440"})
	if got := a.ed.Text(); got != "lead: sin 440\n" {
		t.Errorf("%q", got)
	}
}
