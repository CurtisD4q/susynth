package ui

import (
	"fmt"

	mint "github.com/CurtisD4q/min-kit"
)

// A pop-up menu of keys.
//
// A shortcut whose next key chooses among many things (Alt+v a window,
// Alt+r the pane, Alt+K a MIDI device) lists them in a box over the page
// and not along the bottom row, where a long list ran off the edge. It is
// only how they are shown: the same key chooses as before, and now ↑↓
// and Enter or a click choose too. Esc closes it.

// keyChoice is one line of a key menu: the key that chooses it, what it
// is, and whether it is the one in use now.
type keyChoice struct {
	key   rune
	label string
	now   bool
}

// menuKinds are what a.awaiting says while a key menu is open.
var menuKinds = map[string]bool{"view": true, "side": true, "device": true}

// openKeyMenu shows items in a pop-up for the question a.awaiting names.
// Where there is no screen to show it on (a test), plain says the same
// along the message row.
func (a *App) openKeyMenu(title, foot string, items []keyChoice, plain string) {
	if a.scr == nil {
		a.say(plain, false)
		return
	}
	rows := make([]mint.Row, 0, len(items))
	wide := len([]rune(title)) + 8
	for _, it := range items {
		label := fmt.Sprintf("%c   %s", it.key, it.label)
		wide = max(wide, len([]rune(label))+12)
		rows = append(rows, mint.Action(mint.ActionOpts{
			ID:    "menu:" + string(it.key),
			Label: label,
			Get: func() string {
				if it.now {
					return "● now"
				}
				return " " // nothing: not Mint's "open"
			},
			Does: func() string { return it.label },
			OnActivate: func(c *mint.Ctx) {
				a.ctx = c
				defer func() { a.ctx = nil }()
				if menuKinds[a.awaiting] {
					a.trackCommand(runeKey(it.key))
				}
			},
		}))
	}
	wide = max(wide, len([]rune(foot))+6)
	pane := &mint.Pane{Title: title, Info: func() string { return foot }, Sections: []mint.Section{{Rows: rows}}}
	a.scr.OpenFloat(pane, wide, len(items)+3)
	a.menu.on, a.menu.scr = true, a.scr
	a.say("", false)
}

// closeKeyMenu takes the pop-up down: its question was answered or let go.
func (a *App) closeKeyMenu() {
	if !a.menu.on {
		return
	}
	if a.menu.scr != nil && a.menu.scr.Floating() != nil {
		a.menu.scr.CloseFloat()
	}
	a.menu.on, a.menu.scr = false, nil
}

// pollKeyMenu closes a menu whose question is no longer being asked
// (something else took the keys, or the page changed).
func (a *App) pollKeyMenu() {
	if a.menu.on && (!menuKinds[a.awaiting] || a.menu.scr != a.scr) {
		if a.menu.scr != a.scr && menuKinds[a.awaiting] {
			a.awaiting, a.awaitBuf = "", "" // its page is gone, and the question with it
		}
		a.closeKeyMenu()
	}
}

// menuMoves reports whether k moves about an open menu or takes its row,
// which Mint does: the keys that choose are susynth-glicol's.
func (a *App) menuMoves(k key) bool {
	if !a.menu.on {
		return false
	}
	switch k.kind {
	case kUp, kDown, kEnter, kHome, kEnd, kPgUp, kPgDn:
		return true
	}
	return false
}
