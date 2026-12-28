package ui

import (
	"strings"

	"github.com/CurtisD4q/susynth/internal/live"
)

// evalAlone (Alt+e) runs the chain the cursor is in alone: it, and the
// chains it uses, as the editor has them now, while every other chain
// plays on as it was last run (songmodel.PartMover). With nothing playing, it is
// all that plays.
func (a *App) evalAlone() {
	now := a.ed.Text()
	c, ok := a.songOf(now).PartAt(min(a.ed.row, len(a.ed.lines)-1) + 1)
	if !ok {
		a.say(a.w("put the cursor in a {part} to run it alone (Alt+Enter runs them all)"), true)
		return
	}
	before := ""
	if a.seq.Running() && a.sameTongue() {
		before = a.lastRunText
	}
	mover, has := a.partMover()
	if !has {
		a.cannot("run one " + a.partWord() + " alone")
		return
	}
	code, with, ok := mover.Alone(now, before, c.Name)
	if !ok {
		a.say(c.Name+" cannot be run alone: with a ; between chains, or a ` that runs over lines, one chain's lines cannot be told from the next's — Alt+Enter runs them all", true)
		return
	}
	code = live.AsOptional(a.language(), now, code)
	a.give(code, a.ed.row+1, false)
	msg := c.Name
	if len(with) > 0 {
		msg += " (with " + strings.Join(with, ", ") + ")"
	}
	if before == "" {
		msg += a.w(" runs alone — Alt+Enter runs every {part}")
	} else {
		msg += a.w(" runs as it is now; the other {parts} play on as they were — Alt+Enter runs every {part}")
	}
	a.say(msg, false)
}

// soloCursor (Alt+S) solos the chain the cursor is in, alone; again, it
// clears the solo.
func (a *App) soloCursor() {
	id, name, ok := a.trackOnCursor()
	if name == "" {
		a.say(a.w("put the cursor in a {part} to solo it"), true)
		return
	}
	if !ok {
		a.say(name+" is not playing — ^E runs it", true)
		return
	}
	only := false // it is soloed, and nothing else is
	for _, t := range a.eng.Snapshot().Tracks {
		if t.Solo && t.ID != id {
			only = false
			break
		}
		if t.Solo {
			only = true
		}
	}
	a.eng.SetSolo(0)
	if only {
		a.say("solo cleared", false)
		return
	}
	a.eng.SetSolo(id)
	a.say(name+" solo — Alt+S again clears it", false)
}
