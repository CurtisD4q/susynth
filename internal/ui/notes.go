package ui

import (
	"fmt"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/music"
)

// askChord (Alt+y) asks for a chord, chords or a scale to write.
func (a *App) askChord() {
	a.startPrompt("chord", "chord, chords or scale (Cm7 · Am F C G · D dorian · @2 for the octave): ", "")
}

// writeChord writes what text names (music.Parse) into the set as plain
// Glicol. With the cursor among a seq's notes, its notes are typed there,
// one after another: an arpeggio, or a run up the scale. Anywhere else it
// is added at the end of the set: chords as chains that sound together, a
// bar each, and a scale as a chain that runs up it.
func (a *App) writeChord(text string) {
	what, err := music.Parse(text)
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	var notes []int
	var chords [][]int
	var label string
	if what.Scale != nil {
		notes = what.Scale.Notes
		label = what.Scale.Name + ": " + strings.Join(what.Scale.Letters, " ")
	} else {
		var names []string
		for _, c := range what.Chords {
			notes = append(notes, c.Notes...)
			chords = append(chords, c.Notes)
			names = append(names, c.Name)
		}
		label = strings.Join(names, "  ")
	}
	writer, has := a.noteWriter()
	if !has {
		a.cannot("write notes into the code")
		return
	}
	r := a.rewriting()
	set := r.Before()
	typed, ok := []lang.Edit(nil), false
	if a.page == pagePlay {
		typed, ok = writer.TypeNotes(set.Text(), a.ed.row+1, a.ed.col, notes)
	}
	if row := a.ed.row; ok && r.Edit(typed) == nil {
		was := len(a.ed.lines[row])
		a.rewrite("", r)
		a.ed.col += len(a.ed.lines[row]) - was // after what was typed
		a.ed.want = a.ed.col
		a.say(label+a.w(": its notes are in [[the {notes}, one after another (away from a {notes}, Alt+y writes {parts} of its own)||the {part}, one after another (elsewhere, Alt+y writes {parts} of its own)]]"), false)
		return
	}
	var name string
	if what.Scale != nil {
		name = writer.FreeName(set.Text(), "scale")
		r.Append(true, writer.ScaleCode(name, label, notes))
	} else {
		name = writer.FreeName(set.Text(), "chords")
		r.Append(true, writer.ChordsCode(name, label, chords))
	}
	a.rewrite("", r)
	a.gotoPage(pagePlay)
	alone := ""
	if _, ok := a.partMover(); ok {
		alone = a.w(", Alt+e that {part} alone")
	}
	a.say(fmt.Sprintf(a.w("%s is at the end of the set, as the {part} %s — Alt+Enter plays it"), label, name)+alone, false)
}

// transpose (Alt+U, Alt+D) moves the notes of the selected lines' chains,
// or of the cursor's chain, by semitones, and runs the code if it plays.
func (a *App) transpose(by int) {
	ed := a.ed
	writer, has := a.noteWriter()
	if !has {
		a.cannot("move the notes in the code")
		return
	}
	set := a.rewriting().Before()
	first, last := ed.row+1, ed.row+1
	what := "the selection"
	if from, to, ok := ed.Selection(); ok {
		first, last = from.row+1, to.row+1
		if to.col == 0 && to.row > from.row {
			last-- // the selection ends before this line's first letter
		}
	} else if c, ok := set.PartAt(first); ok {
		first, last, what = c.First, c.Last, c.Name
	}
	edits, n, err := writer.Transpose(set.Text(), first, last, by)
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	r, ok := a.editsOf(set, edits)
	if !ok {
		return
	}
	anchor, selecting := ed.anchor, ed.selecting
	a.rewrite("transpose", r)
	if selecting { // the selection stays, to go on from
		anchor.col = min(anchor.col, len(ed.lines[anchor.row]))
		ed.anchor, ed.selecting = anchor, true
	}
	way := "up"
	if by < 0 {
		way = "down"
	}
	msg := fmt.Sprintf("%s: %d notes %s a semitone", what, n, way)
	if n == 1 {
		msg = fmt.Sprintf("%s: its note %s a semitone", what, way)
	}
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		msg += " · " + a.heardWhen()
	}
	a.say(msg, false)
}

// slideNotes (Alt+G) has the notes selected, or the one under the cursor,
// slide from the ones before them, or stops them; away from a note, the
// whole chain.
func (a *App) slideNotes() {
	row, from, to := a.ed.row, a.ed.col, a.ed.col
	if p, q, ok := a.ed.Selection(); ok {
		if p.row != q.row {
			a.say("select notes on one line for them to slide", true)
			return
		}
		row, from, to = p.row, p.col, q.col
	}
	writer, has := a.noteWriter()
	if !has {
		a.cannot("slide the notes in the code")
		return
	}
	r := a.rewriting()
	edits, said, ok := writer.SlideNotes(r.Before().Text(), row+1, from, to)
	if ok && r.Edit(edits) != nil {
		said, ok = a.language().Describe().Titled()+" gave a change that does not fit the set", false
	}
	if !ok {
		a.say(said, true)
		return
	}
	a.rewrite("", r)
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		said += " · " + a.heardWhen()
	}
	a.say(said, false)
}
