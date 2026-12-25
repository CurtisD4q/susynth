package ui

import (
	"fmt"
	"strings"

	txt "github.com/CurtisD4q/min-base/text"

	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// The questions whose answers are known, asked as menus (keymenu.go).
// Each can still be typed: the last line of its menu asks along the
// bottom row, as all of them once did, and so does a screen-less run.

// trackMenu lists the tracks playing for Alt+u, Alt+s and Alt+k, which
// take a track's number. The number is typed as before; the menu shows
// which is which.
func (a *App) trackMenu(title, foot, plain string) {
	tracks := a.eng.Snapshot().Tracks
	if len(tracks) == 0 {
		a.say(plain, false) // nothing to list: the row says what the key waits for
		return
	}
	mode := a.awaiting
	items := make([]keyChoice, 0, len(tracks))
	for _, t := range tracks {
		label := t.Name
		switch {
		case t.Mute:
			label += " · muted"
		case t.Solo:
			label += " · solo"
		}
		// its row does it outright; its number is typed as it always was
		items = append(items, keyChoice{key: fmt.Sprint(t.ID), label: label, do: func() { a.finishTrack(mode, t.ID) }})
	}
	a.openKeyMenu(title, foot+" · Esc cancels", items, plain)
}

// chainNames are the chains of set that are heard: not the ~ ones.
func chainNames(set *songmodel.Set) []string {
	var names []string
	for _, c := range set.Parts {
		if !strings.HasPrefix(c.Name, "~") {
			names = append(names, c.Name)
		}
	}
	return names
}

// askSection is Alt+g: which section to go to, when this one ends.
func (a *App) askSection() {
	secs := a.seq.Song().Sections
	typed := func() {
		a.startPrompt("section", "go to section ("+strings.Join(secs, ", ")+"): ", "")
	}
	items := make([]keyChoice, 0, len(secs)+1)
	for _, s := range secs {
		items = append(items, keyChoice{label: s, do: func() { a.gotoSection(s, false) }})
	}
	a.openPick("Go to a section", "its number goes there when this one ends · Esc cancels", append(items, typeIt(typed)), typed)
}

// askFetch asks whether sets may fetch samples from host: a set asked to.
// The question comes up by itself, perhaps while code is being typed, so
// no one key says yes: No is the row Enter is on, and Yes is reached with
// ↓ and Enter, or a click. Any other key lets the question go unanswered
// (it is asked again when a set next wants that host). While something
// else is being asked it waits its turn along the bottom row, where yes
// is y and Enter.
func (a *App) askFetch(host string, count int) {
	typed := func() { a.startPrompt("fetch", "let sets fetch samples from "+host+"? (y/n): ", "") }
	if a.awaiting != "" || a.menu.on {
		typed()
		return
	}
	a.openPick("Fetch samples from "+host+"?", "a set asks to download "+txt.Count(count, "sample")+" from it · ↓ Enter: yes · Esc: not now", []keyChoice{
		{label: "No: fetch nothing from it", bare: true, do: func() { a.finishPrompt("fetch", "n") }},
		{label: "Yes: sets may fetch samples from " + host, bare: true, do: func() { a.finishPrompt("fetch", "y") }},
	}, typed)
}

// askMap (Enter on the MIDI device) asks what the pad or fader chosen
// does: fader is its number from 0, or -1 for a pad.
func (a *App) askMap(set *songmodel.Set, fader int, was string) {
	v := &a.vd
	var title, hint string
	var items []keyChoice
	is := func(text string) keyChoice {
		return keyChoice{label: text, now: text == was, do: func() { a.deviceTyped("vdmap", text) }}
	}
	if fader >= 0 {
		title = fmt.Sprintf("Fader %d moves", fader+1)
		hint = "level CHAIN · filter CHAIN · sets ~chain FROM TO · nothing"
		for _, c := range chainNames(set) {
			items = append(items, is("level "+c))
		}
		for _, c := range chainNames(set) {
			items = append(items, is("filter "+c))
		}
	} else {
		title = fmt.Sprintf("Pad %d does", v.sel+1)
		hint = a.w("next section · section NAME · hold · toggles {PART} · nothing")
		items = append(items, is("next section"), is("hold"))
		for _, s := range set.Song.Sections {
			items = append(items, is("section "+s.Name))
		}
		for _, c := range chainNames(set) {
			items = append(items, is("toggles "+c))
		}
	}
	typed := func() {
		a.startPrompt("vdmap", fmt.Sprintf("%s (%s): ", strings.ToLower(title[:1])+title[1:], hint), was)
	}
	items = append(items, keyChoice{key: "0", label: "nothing", now: was == "", do: func() { a.deviceTyped("vdmap", "nothing") }},
		typeIt(typed))
	a.openPick(title, "its key chooses · Esc cancels", items, typed)
}

// askPlays (m on the MIDI device) asks which chain the keys play.
func (a *App) askPlays(set *songmodel.Set, was string) {
	typed := func() { a.startPrompt("vdplay", a.w("the keys play the {part} (nothing: none): "), was) }
	var items []keyChoice
	for _, c := range chainNames(set) {
		if set.Hears(c) {
			items = append(items, keyChoice{label: c, now: c == was, do: func() { a.deviceTyped("vdplay", c) }})
		}
	}
	items = append(items, keyChoice{key: "0", label: "nothing", do: func() { a.deviceTyped("vdplay", "nothing") }}, typeIt(typed))
	a.openPick("The keys play", a.w("its key chooses the {part} · Esc cancels"), items, typed)
}

// askAutoAdd (a on automation) asks which control to automate.
func (a *App) askAutoAdd(set *songmodel.Set) {
	part := strings.ToUpper(a.partWord())
	typed := func() {
		a.startPrompt("autoadd", "a control to automate (level "+part+" · filter "+part+" · mute "+part+" · mixer volume): ", "level ")
	}
	var items []keyChoice
	for _, kind := range []string{"level", "filter", "mute"} {
		for _, c := range set.HeardParts() {
			text := kind + " " + c
			items = append(items, keyChoice{label: text, do: func() { a.autoTyped("autoadd", text) }})
		}
	}
	items = append(items, keyChoice{label: "mixer volume", do: func() { a.autoTyped("autoadd", "mixer volume") }}, typeIt(typed))
	a.openPick("Automate a control", "its key chooses · ↑↓ and Enter for the rest · Esc cancels", items, typed)
}
