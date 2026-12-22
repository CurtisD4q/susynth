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

// markSetOnDisk notes the set's file as it is now: what the editor has.
func (a *App) markSetOnDisk() {
	a.setAt, _ = stampOf(a.setFile)
	a.setSeen = time.Now()
}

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
	a.setAt = stamp // asked about once
	text, err := readSetFile(a.setFile)
	if err != nil || sameSet(text, a.ed.Text()) {
		return
	}
	if !a.dirty {
		a.takeSetFromDisk(text)
		return
	}
	a.diskText = text
	typed := func() {
		a.startPrompt("diskset", "the set changed on disk: take it in, over your unsaved edits? (y/n): ", "")
	}
	if a.awaiting != "" || a.menu.on {
		typed()
		return
	}
	a.openPick(a.setName+" changed on disk", "a script or another editor wrote it · ↓ Enter: take it in · Esc: keep mine", []keyChoice{
		{label: "Keep what I have here (^S writes it over the file)", bare: true, do: func() { a.finishPrompt("diskset", "n") }},
		{label: "Take in the file (^Z brings mine back)", bare: true, do: func() { a.finishPrompt("diskset", "y") }},
	}, typed)
}

// sameSet reports whether two texts are one set: as the editor keeps it.
func sameSet(a, b string) bool {
	norm := func(s string) string { return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n") }
	return norm(a) == norm(b)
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
