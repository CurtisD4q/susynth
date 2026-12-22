package ui

import (
	"fmt"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/music"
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
	r := a.rewriting()
	set := r.Set()
	if row := a.ed.row; a.page == pagePlay && r.TypeNotes(row+1, a.ed.col, notes) {
		was := len(a.ed.lines[row])
		a.rewrite("", r)
		a.ed.col += len(a.ed.lines[row]) - was // after what was typed
		a.ed.want = a.ed.col
		a.say(label+": its notes are in the seq, one after another (away from a seq, Alt+y writes chains of its own)", false)
		return
	}
	var name string
	if what.Scale != nil {
		name = set.FreeName("scale")
		r.Append(true, glicol.ScaleCode(name, label, notes))
	} else {
		name = set.FreeName("chords")
		r.Append(true, glicol.ChordsCode(name, label, chords))
	}
	a.rewrite("", r)
	a.gotoPage(pagePlay)
	a.say(fmt.Sprintf("%s is at the end of the set, as the chain %s — Alt+Enter plays it, Alt+e that chain alone", label, name), false)
}

// transpose (Alt+U, Alt+D) moves the notes of the selected lines' chains,
// or of the cursor's chain, by semitones, and runs the code if it plays.
func (a *App) transpose(by int) {
	ed := a.ed
	r := a.rewriting()
	set := r.Set()
	first, last := ed.row+1, ed.row+1
	what := "the selection"
	if from, to, ok := ed.Selection(); ok {
		first, last = from.row+1, to.row+1
		if to.col == 0 && to.row > from.row {
			last-- // the selection ends before this line's first letter
		}
	} else if c, ok := set.ChainAt(first); ok {
		first, last, what = c.First, c.Last, c.Name
	}
	r, n, err := set.Transpose(first, last, by)
	if err != nil {
		a.say(err.Error(), true)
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
	r := a.rewriting()
	said, ok := r.SlideNotes(row+1, from, to)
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
