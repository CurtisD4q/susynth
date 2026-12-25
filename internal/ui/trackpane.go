package ui

import (
	"fmt"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// The Tracks pane can take the keys (Alt+c), as the Mixer's strips do: ↑↓
// choose a track, and the Mixer's keys change it. Esc gives the keys back to
// the editor. The moves are the same as the Mixer's and Alt+u's, so Alt+w
// writes them as code.

type trackPane struct {
	focus bool  // the pane has the keys
	id    int   // the chosen track's number
	idx   int   // and its place, for when that number stops
	at    place // the pane beside the code: its scroll
	// steps: the chosen track's steps have the keys (steps.go); step is
	// the one the cursor is on, and clip the steps last copied
	steps bool
	step  int
	clip  []string
	page  place // and the Tracks page's
}

// sidePlace is the pane beside the code, as a place Tracks is drawn.
func (a *App) sidePlace() *place {
	a.tp.at.keys, a.tp.at.spread = a.tp.focus, false
	return &a.tp.at
}

// pagePlace is the Tracks page: it always has the keys, and the width.
func (a *App) pagePlace() *place {
	a.tp.page.keys, a.tp.page.spread = true, true
	return &a.tp.page
}

const tracksHints = "↑↓ choose  ⏎ steps  ←→ level  u mute  s solo  , . filter  e code  p panel"

// chooseTracks (Alt+c) gives the keys to the pane beside the code, or back
// to the editor. The piano roll and the log take none: Tracks comes back.
func (a *App) chooseTracks() {
	if a.tp.focus {
		a.tp.focus = false
		a.say("keys back to the editor", false)
		return
	}
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	if a.cfg.CodeOnly {
		a.say("the Play page shows the code only: Alt+r 1 brings Tracks back, and the Tracks page has these keys", false)
		return
	}
	if _, t := toolOf(a.side); t.keys && a.side != sideTracks {
		a.focusSide()
		return
	}
	a.side = sideTracks
	v := a.eng.Snapshot()
	if len(v.Tracks) == 0 {
		a.say("nothing playing to choose: Alt+Enter runs the set", false)
		return
	}
	// start on the loop the cursor is in, else where we were
	if id, _, ok := a.trackOnCursor(); ok {
		a.tp.id = id
	}
	a.chosen(v)
	a.tp.focus, a.tp.steps = true, false
	a.say("tracks: ↑↓ choose, the Mixer's keys change it, Esc goes back to the editor", false)
}

// chosen is the chosen track's place in v, keeping the choice when tracks
// come and go: by number, else the same place.
func (a *App) chosen(v engine.View) int {
	n := len(v.Tracks)
	if n == 0 {
		return -1
	}
	for i, t := range v.Tracks {
		if t.ID == a.tp.id {
			a.tp.idx = i
			return i
		}
	}
	i := max(0, min(n-1, a.tp.idx))
	a.tp.id, a.tp.idx = v.Tracks[i].ID, i
	return i
}

// tracksKey is a key while the Tracks pane has the keys.
func (a *App) tracksKey(k key) { a.tracksKeyOn(k, false) }

// tracksKeyOn is a key for the tracks: in the pane beside the code or a
// window, or (page) on the Tracks page, which always has the keys and
// whose Esc is the page's own.
func (a *App) tracksKeyOn(k key, page bool) {
	v := a.eng.Snapshot()
	i := a.chosen(v)
	isRune := func(rs ...rune) bool {
		for _, r := range rs {
			if k.kind == kRune && k.r == r {
				return true
			}
		}
		return false
	}
	switch {
	case k.kind == kEsc && a.tp.steps:
		a.tp.steps = false
		a.say("tracks: ↑↓ choose · Enter its steps", false)
		return
	case k.kind == kEsc && !page:
		a.tp.focus = false
		a.say("keys back to the editor", false)
		return
	case k.kind == kCtrl:
		a.ctrlKey(k.r) // run, stop, play, record, save, quit…
		return
	}
	if i < 0 {
		if page {
			a.say("nothing playing to choose: ^P plays the set", false)
			return
		}
		a.tp.focus = false
		a.say("nothing playing: keys back to the editor", false)
		return
	}
	if a.tp.steps {
		a.stepKey(k, v.Tracks[i], page)
		return
	}
	move := func(to int) {
		to = max(0, min(len(v.Tracks)-1, to))
		a.tp.id, a.tp.idx = v.Tracks[to].ID, to
	}
	t := v.Tracks[i]
	name := strings.TrimPrefix(t.Name, engine.OldPrefix)
	switch {
	case k.kind == kUp:
		move(i - 1)
	case k.kind == kDown:
		move(i + 1)
	case k.kind == kHome:
		move(0)
	case k.kind == kEnd:
		move(len(v.Tracks) - 1)
	case k.kind == kRight || isRune('=', '+'):
		if l, ok := a.eng.AdjustLevel(t.ID, 0.05); ok {
			a.say(fmt.Sprintf(":%s level %d%%", name, int(l*100+0.5)), false)
		}
	case k.kind == kLeft || isRune('-', '_'):
		if l, ok := a.eng.AdjustLevel(t.ID, -0.05); ok {
			a.say(fmt.Sprintf(":%s level %d%%", name, int(l*100+0.5)), false)
		}
	case isRune('0'):
		a.eng.AdjustLevel(t.ID, 1-t.Level)
		a.say(":"+name+" level 100%", false)
	case isRune('u'):
		a.finishTrack("mute", t.ID)
	case isRune('s'):
		if t.Solo {
			a.eng.SetSolo(0)
			a.say("solo cleared", false)
		} else {
			a.eng.SetSolo(t.ID)
			a.say(":"+name+" solo", false)
		}
	case isRune('k'):
		a.stopID(t.ID)
	case isRune(',', '<', '.', '>'):
		d := map[rune]int{',': -1, '<': -4, '.': 1, '>': 4}[k.r]
		if hz, ok := a.eng.AdjustFilter(t.ID, d); ok {
			a.say(fmt.Sprintf(":%s filter %s", name, hzLabel(hz)), false)
		}
	case isRune('l'):
		a.learn("track:" + t.Name)
	case isRune('L'):
		a.forget("track:" + t.Name)
	case k.kind == kEnter || k.kind == kTab:
		a.tp.steps, a.tp.step = true, 0
		a.say(name+": its steps have the keys · "+stepHints, false)
	case isRune('e'):
		a.tracksCode(t, page)
	case isRune('p'):
		a.cp.chain, a.cp.row = name, 0
		if page {
			a.gotoPage(pagePlay)
		}
		a.setCodeOnly(false)
		a.side, a.tp.focus = sideChain, true
		a.say(a.w("the {part} panel has the keys: ")+name+" · Esc gives them back", false)
	default:
		if !page {
			a.say("tracks have the keys: Esc goes back to the editor", false)
		}
	}
}

// gotoLoop puts the editor's cursor on the chain called name.
func (a *App) gotoLoop(name string) bool {
	for i := range a.ed.lines {
		if m := loopRe.FindStringSubmatch(a.ed.Line(i)); m != nil && m[1] == name {
			a.ed.Unmark()
			a.ed.row, a.ed.col = i, 0
			a.ed.clamp()
			a.ed.BreakRun()
			return true
		}
	}
	return false
}

// loopOnCursor is the heard chain the editor's cursor is in, by name ("" in
// a chain that is not heard, such as ~lfo, or in none).
func (a *App) loopOnCursor() string { return a.heardAtCursor(a.song) }

// heardAtCursor is loopOnCursor in the set that set gives.
func (a *App) heardAtCursor(set func() *songmodel.Set) string {
	if a.ed == nil {
		return ""
	}
	line := min(a.ed.row, len(a.ed.lines)-1) + 1
	if p, ok := set().PartAt(line); ok && p.Heard {
		return p.Name
	}
	return ""
}
