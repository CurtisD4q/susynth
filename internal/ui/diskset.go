package ui

import (
	"strings"
	"time"
)

// A set changed on disk while it is open (a script rewrote it, or another
// editor) is taken in, as its sound file is: at once when the editor has
// nothing unsaved, and after a yes when it has. Taken in, it is one edit
// that ^Z takes back; if the set is playing it is run, and heard as any
// change is.

// markSetOnDisk notes the set's file as it is now, holding text: what the
// editor has.
func (a *App) markSetOnDisk(text string) {
	a.setAt, _ = stampOf(a.setFile)
	a.setNext, a.setHeld, a.setSeen = a.setAt, text, time.Now()
}

// setSettle is how soon a file seen to have changed is looked at again: it
// is taken in once it has stopped changing, not half written.
const setSettle = soundEvery / 5

// pollSet looks, each second, whether the set's file has changed.
func (a *App) pollSet(now time.Time) {
	if a.setFile == "" || now.Sub(a.setSeen) < soundEvery {
		return
	}
	a.setSeen = now
	stamp, ok := stampOf(a.setFile)
	if !ok || stamp == a.setAt {
		return
	}
	if stamp != a.setNext { // changed just now: look again shortly
		a.setNext, a.setSeen = stamp, now.Add(setSettle-soundEvery)
		return
	}
	if a.dirty && (a.prompt != nil || a.awaiting != "" || a.menu.on) {
		return // something is being asked or typed: this waits its turn
	}
	text, err := readSetFile(a.setFile)
	if err != nil {
		return // tried again in a second
	}
	a.setAt = stamp // asked about once
	was := a.setHeld
	a.setHeld = text
	switch {
	case sameSet(text, was), sameSet(text, a.ed.Text()):
		return // only its time changed, or it is what is here
	case !a.dirty:
		a.takeSetFromDisk(text)
		return
	}
	a.askSetOnDisk(text)
}

// askSetOnDisk asks whether the file's text goes over unsaved edits.
func (a *App) askSetOnDisk(text string) {
	a.diskText = text
	a.openPick(a.setName+" changed on disk", "a script or another editor wrote it · ↓ Enter: take it in · Esc: keep mine", []keyChoice{
		{label: "Keep what I have here (^S writes it over the file)", bare: true, do: func() { a.finishPrompt("diskset", "n") }},
		{label: "Take in the file (^Z brings mine back)", bare: true, do: func() { a.finishPrompt("diskset", "y") }},
	}, func() {
		a.startPrompt("diskset", "the set changed on disk: take it in, over your unsaved edits? (y/n): ", "")
	})
}

// changedUnseen reports whether the set's file has been written since the
// editor last looked, with something else than either has: saving over it
// would lose that, so it is asked about first.
func (a *App) changedUnseen(p string) bool {
	if p != a.setFile {
		return false
	}
	stamp, ok := stampOf(p)
	if !ok || stamp == a.setAt {
		return false
	}
	text, err := readSetFile(p)
	if err != nil || sameSet(text, a.setHeld) || sameSet(text, a.ed.Text()) {
		return false
	}
	a.setAt, a.setNext, a.setHeld = stamp, stamp, text
	a.askSetOnDisk(text)
	return true
}

// sameSet reports whether two texts are one set: as the editor keeps it.
func sameSet(a, b string) bool {
	return setText(a) == setText(b)
}

// setText is a set's text as the editor keeps it.
func setText(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// takeSetFromDisk puts the file's text in the editor, as one edit.
func (a *App) takeSetFromDisk(text string) {
	ed := a.ed
	text = strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	row := min(ed.row, strings.Count(text, "\n"))
	ed.Checkpoint("")
	ed.Replace(text, row, 0)
	a.edited()
	a.dirty = false
	said := "the set changed on disk: taken in (^Z takes it back)"
	if a.playing() {
		a.eval(true)
		said += " · " + a.heardWhen()
	}
	a.say(said, false)
}
