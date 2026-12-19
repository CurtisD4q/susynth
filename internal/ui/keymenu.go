package ui

import (
	"fmt"

	mint "github.com/CurtisD4q/min-kit"
)

// A pop-up menu.
//
// Whatever asks a person to choose one of several things lists them in a
// box over the page, in the frame's own style, and not along the bottom
// row, where a long list ran off the edge: a shortcut whose next key
// chooses (Alt+v a window, Alt+r the pane, Alt+K a MIDI device, Alt+u
// Alt+s Alt+k a track), and the questions whose answers are known (which
// section, which mix, what a pad does). It is only how they are shown:
// the key that chose still chooses, and ↑↓ with Enter, or a click, choose
// too. Esc closes it. Nothing waits while it is open: the set plays on
// and the screen keeps moving.

// keyChoice is one line of a menu: the key that chooses it (none for a
// line only the arrows reach), what it is, and whether it is the one in
// use now. do, when set, is what choosing it does; without it the key is
// given to whatever asked (a.awaiting), as if pressed.
type keyChoice struct {
	key   string
	label string
	now   bool
	do    func()
	bare  bool // never given a key: only ↑↓ and Enter, or a click, choose it
}

// menuKinds are what a.awaiting says while a menu is open.
var menuKinds = map[string]bool{"view": true, "side": true, "device": true, "mute": true, "solo": true, "stop": true, "pick": true}

// openKeyMenu shows items in a pop-up for the question a.awaiting names.
// Where there is no screen to show it on (a test, or a message from a
// script), plain says the same along the message row.
func (a *App) openKeyMenu(title, foot string, items []keyChoice, plain string) {
	if a.scr == nil {
		a.say(plain, false)
		return
	}
	a.closeKeyMenu()
	kw := 1
	for _, it := range items {
		kw = max(kw, len([]rune(it.key)))
	}
	rows := make([]mint.Row, 0, len(items))
	wide := len([]rune(title)) + 8
	for i, it := range items {
		label := fmt.Sprintf("%-*s   %s", kw, it.key, it.label)
		wide = max(wide, len([]rune(label))+12)
		rows = append(rows, mint.Action(mint.ActionOpts{
			ID:    fmt.Sprintf("menu:%d", i),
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
				a.chooseItem(it)
			},
		}))
	}
	wide = min(max(wide, len([]rune(foot))+len([]rune(title))+8), 76) // not wider than a small terminal
	pane := &mint.Pane{Title: title, Info: func() string { return foot }, Sections: []mint.Section{{Rows: rows}}}
	a.scr.OpenFloat(pane, wide, len(items)+3)
	a.menu.on, a.menu.scr, a.menu.items, a.menu.moved = true, a.scr, items, false
	a.say("", false)
}

// chooseItem does what a line of the open menu is for.
func (a *App) chooseItem(it keyChoice) {
	if !menuKinds[a.awaiting] {
		return
	}
	if it.do == nil {
		for _, r := range it.key { // its key, as if pressed
			a.trackCommand(runeKey(r))
		}
		return
	}
	a.awaiting, a.awaitBuf = "", ""
	a.closeKeyMenu()
	it.do()
}

// openPick asks which of items, each with what choosing it does, in a
// pop-up. The first nine without a key of their own are numbered. With no
// screen to show it on, typed asks the old way, along the bottom row.
func (a *App) openPick(title, foot string, items []keyChoice, typed func()) {
	if a.scr == nil {
		typed()
		return
	}
	n := 0
	for i := range items {
		if items[i].key == "" && !items[i].bare && n < 9 {
			n++
			items[i].key = fmt.Sprint(n)
		}
	}
	a.awaiting, a.awaitBuf = "pick", ""
	a.openKeyMenu(title, foot, items, "")
}

// pickKey is a key while a pick is open: an item's key chooses it, and
// anything else lets the question go.
func (a *App) pickKey(k key) {
	items := a.menu.items
	a.awaiting, a.awaitBuf = "", ""
	a.closeKeyMenu()
	if k.kind != kRune || k.alt {
		return
	}
	for _, it := range items {
		if it.key == string(k.r) && it.do != nil && !it.bare {
			it.do()
			return
		}
	}
}

// typeIt is the last line of a pick whose answer can also be typed: it
// asks along the bottom row, as before there were menus.
func typeIt(typed func()) keyChoice {
	return keyChoice{key: "t", label: "type it…", do: typed}
}

// closeKeyMenu takes the pop-up down: its question was answered or let go.
func (a *App) closeKeyMenu() {
	if !a.menu.on {
		return
	}
	if a.menu.scr != nil && a.menu.scr.Floating() != nil {
		a.menu.scr.CloseFloat()
	}
	a.menu.on, a.menu.scr, a.menu.items = false, nil, nil
}

// pollKeyMenu closes a menu whose question is no longer being asked
// (something else took the keys, or the page changed).
func (a *App) pollKeyMenu() {
	if !a.menu.on {
		return
	}
	// its page is gone, or a click took the keys from it to something
	// under it: the question goes with it
	gone := a.menu.scr != a.scr || a.menu.scr.Floating() == nil || a.menu.scr.Focused() != -1
	if gone && menuKinds[a.awaiting] {
		a.awaiting, a.awaitBuf = "", ""
	}
	if gone || !menuKinds[a.awaiting] {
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
	case kUp, kDown, kHome, kEnd, kPgUp, kPgDn:
		a.menu.moved = true
		return true
	case kEnter:
		// Enter takes the row the arrows are on. Where it meant something
		// before there were menus it still does, until the arrows move: a
		// number being typed is whole (Alt+u 1 Enter), and Alt+k Enter
		// stops the cursor's chain.
		switch a.awaiting {
		case "mute", "solo", "stop":
			return a.menu.moved && a.awaitBuf == ""
		}
		return true
	}
	return false
}
