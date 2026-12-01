package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/susynth/susynth/internal/engine"
)

// The Tracks pane can take the keys (Esc c), as the Mixer's strips do: ↑↓
// choose a track, and the Mixer's keys change it. Esc gives the keys back to
// the editor. The moves are the same as the Mixer's and Esc u's, so Esc w
// writes them as code.

type trackPane struct {
	focus  bool      // the pane has the keys
	id     int       // the chosen track's number
	idx    int       // and its place, for when that number stops
	top    int       // the first track shown, when they don't all fit
	leftAt time.Time // when Esc gave the keys back (so Esc c doesn't take them again)
}

const tracksHints = "↑↓ choose   ←→ level   u mute   s solo   , . filter   0 100%   k stop   ⏎ code   l learn   Esc editor"

// chooseTracks gives the keys to the Tracks pane, or back to the editor.
func (a *App) chooseTracks() {
	switch {
	case a.tp.focus:
		a.tp.focus = false
		a.say("keys back to the editor", false)
		return
	case time.Since(a.tp.leftAt) < escWindow:
		// this Esc c's own Esc has just given the keys back: leave it there
		a.tp.leftAt = time.Time{}
		return
	}
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	a.side = sideTracks
	v := a.eng.Snapshot()
	if len(v.Tracks) == 0 {
		a.say("nothing playing to choose: ^E runs the loop under the cursor", false)
		return
	}
	// start on the loop the cursor is in, else where we were
	if id, _, ok := a.trackOnCursor(); ok {
		a.tp.id = id
	}
	a.chosen(v)
	a.tp.focus = true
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
func (a *App) tracksKey(k key) {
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
	case k.kind == kEsc:
		a.tp.focus, a.tp.leftAt = false, time.Now()
		a.say("keys back to the editor", false)
		return
	case k.kind == kCtrl:
		a.ctrlKey(k.r) // run, stop, play, record, save, quit…
		return
	}
	if i < 0 {
		a.tp.focus = false
		a.say("nothing playing: keys back to the editor", false)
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
	case k.kind == kEnter:
		if a.gotoLoop(t.Name) {
			a.tp.focus = false
			a.say(":"+name+" in the code", false)
		} else {
			a.say(":"+name+" is not in the code", true)
		}
	default:
		a.say("tracks have the keys: Esc goes back to the editor", false)
	}
}

// gotoLoop puts the editor's cursor on the live_loop called name.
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

// loopOnCursor is the live_loop the editor's cursor is in, by name.
func (a *App) loopOnCursor() string {
	if a.ed == nil {
		return ""
	}
	for i := min(a.ed.row, len(a.ed.lines)-1); i >= 0; i-- {
		if m := loopRe.FindStringSubmatch(a.ed.Line(i)); m != nil {
			return m[1]
		}
	}
	return ""
}
