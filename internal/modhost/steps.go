package modhost

import (
	"errors"
	"fmt"
	"slices"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// The abilities that are asked about a set's parts and notes, and that
// change them: lang.Stepper, lang.NoteWriter, lang.TakeKeeper,
// lang.PartMover and lang.Soloist. A set crosses as its text, and a
// change comes back as line edits, which are held to the set here.

// count is the i-th number of an answer, from 0 to maxCount (low: what
// it may be at the least); 0 where the reader gave none.
func count(a modwire.Answer, i, low int) int {
	if i >= len(a.Counts) {
		return max(low, 0)
	}
	return max(low, min(a.Counts[i], maxCount))
}

// names are names a reader gives (of parts, of a grid's words): each
// plain and not empty, and no more than are read.
func names(ns []string) []string {
	var out []string
	for _, n := range ns {
		if n != "" && plainText(n) == n && len(out) < maxEntries {
			out = append(out, n)
		}
	}
	return out
}

// fits are a reader's edits of code, as the taker's own; an error where
// they do not fit it: that is the reader's error, found here and not
// where they are made.
func (r *Reader) fits(code string, edits []lang.Edit) ([]lang.Edit, error) {
	if _, err := lang.Apply(code, edits); err != nil {
		return nil, fmt.Errorf("the %s module's reader gave a change that does not fit the set: %v", r.name, err)
	}
	out := make([]lang.Edit, len(edits))
	for i, e := range edits {
		out[i] = lang.Edit{First: e.First, Last: e.Last, Lines: slices.Clone(e.Lines)}
	}
	return out, nil
}

// stepper is a Reader that answers lang.Stepper.
type stepper struct{ *Reader }

// noGrid is the grid of a part whose steps cannot be had, and why.
func noGrid(part, why string) lang.Grid { return lang.Grid{Part: part, Speed: 1, Why: why} }

func (s stepper) Grid(code, part string) lang.Grid {
	a, err := s.again(modwire.Question{Ask: modwire.AskGrid, Code: code, Part: part})
	if err != nil || a.Grid == nil {
		if err == nil {
			err = errors.New("it gave no steps")
		}
		return noGrid(part, s.stopped(err).Text)
	}
	g := lang.Grid{Part: part, Speed: a.Grid.Speed, Drum: a.Grid.Drum, Why: plainText(a.Grid.Why)}
	if !(g.Speed > 0 && g.Speed <= 100000) {
		g.Speed = 1
	}
	n := lines(code)
	for _, c := range a.Grid.Cells {
		// a step that is not written in the set cannot be changed there
		if len(g.Cells) == maxEntries || c.Line < 1 || c.Line > n || c.From < 0 || c.To < c.From || c.Index < -1 || plainText(c.Text) != c.Text {
			return noGrid(part, "the "+s.name+" module's reader gave steps that are not in the set")
		}
		g.Cells = append(g.Cells, c)
	}
	return g
}

func (s stepper) GridDoubled(g lang.Grid) []string {
	a, err := s.again(modwire.Question{Ask: modwire.AskGridDoubled, Grid: &g})
	if err != nil {
		return nil
	}
	return names(a.Names)
}

func (s stepper) GridHalved(g lang.Grid) ([]string, bool) {
	a, err := s.again(modwire.Question{Ask: modwire.AskGridHalved, Grid: &g})
	if err != nil || !a.Yes {
		return nil, false
	}
	return names(a.Names), true
}

func (s stepper) GridNotesBefore(g lang.Grid, i int) (before, all int) {
	a, err := s.again(modwire.Question{Ask: modwire.AskGridNotesBefore, Grid: &g, N: i})
	if err != nil {
		return 0, 0
	}
	return count(a, 0, 0), count(a, 1, 0)
}

// noteWriter is a Reader that answers lang.NoteWriter.
type noteWriter struct{ *Reader }

func (w noteWriter) TypeNotes(code string, line, col int, notes []int) ([]lang.Edit, bool) {
	a, err := w.again(modwire.Question{Ask: modwire.AskTypeNotes, Code: code, Line: line, Col: col, Ints: notes})
	if err != nil || !a.Yes {
		return nil, false
	}
	edits, err := w.fits(code, a.Edits)
	return edits, err == nil
}

func (w noteWriter) SlideNotes(code string, line, from, to int) ([]lang.Edit, string, bool) {
	a, err := w.again(modwire.Question{Ask: modwire.AskSlideNotes, Code: code, Line: line, From: from, To: to})
	if err != nil {
		return nil, w.stopped(err).Text, false
	}
	if !a.Yes {
		return nil, plainText(a.Text), false
	}
	edits, err := w.fits(code, a.Edits)
	if err != nil {
		return nil, err.Error(), false
	}
	return edits, plainText(a.Text), true
}

func (w noteWriter) Transpose(code string, first, last, semitones int) ([]lang.Edit, int, error) {
	a, err := w.again(modwire.Question{Ask: modwire.AskTranspose, Code: code, First: first, Last: last, N: semitones})
	if err != nil {
		return nil, 0, err
	}
	edits, err := w.fits(code, a.Edits)
	if err != nil {
		return nil, 0, err
	}
	return edits, count(a, 0, 0), nil
}

func (w noteWriter) NoteAt(code string, line, col int) ([]string, int, string, bool) {
	a, err := w.again(modwire.Question{Ask: modwire.AskNoteAt, Code: code, Line: line, Col: col})
	if err != nil || !a.Yes {
		return nil, 0, "", false
	}
	return names(a.Names), count(a, 0, 0), plainText(a.Text), true
}

func (w noteWriter) NoteCount(code, part string) int {
	a, err := w.again(modwire.Question{Ask: modwire.AskNoteCount, Code: code, Part: part})
	if err != nil {
		return 0
	}
	return count(a, 0, 0)
}

// FreeName with no answer, or one that is no name, is the base: the
// program then says the name is taken, where it is.
func (w noteWriter) FreeName(code, base string) string {
	a, err := w.again(modwire.Question{Ask: modwire.AskFreeName, Code: code, Name: base})
	if err != nil || a.Text == "" || plainText(a.Text) != a.Text {
		return base
	}
	return a.Text
}

func (w noteWriter) ScaleCode(name, label string, notes []int) string {
	a, err := w.again(modwire.Question{Ask: modwire.AskScaleCode, Name: name, Label: label, Ints: notes})
	if err != nil {
		return ""
	}
	return codeText(a.Text)
}

func (w noteWriter) ChordsCode(name, label string, chords [][]int) string {
	a, err := w.again(modwire.Question{Ask: modwire.AskChordsCode, Name: name, Label: label, Chords: chords})
	if err != nil {
		return ""
	}
	return codeText(a.Text)
}

// takeKeeper is a Reader that answers lang.TakeKeeper.
type takeKeeper struct{ *Reader }

func (k takeKeeper) TakeLimits() (steps, maxBars, voices int) {
	a, err := k.once(modwire.Question{Ask: modwire.AskTakeLimits})
	if err != nil {
		return 0, 0, 0
	}
	return count(a, 0, 0), count(a, 1, 0), count(a, 2, 0)
}

func (k takeKeeper) TakeBars(beats, bar float64) int {
	a, err := k.again(modwire.Question{Ask: modwire.AskTakeBars, Beats: beats, Bar: bar})
	if err != nil {
		return 0
	}
	return count(a, 0, 0)
}

func (k takeKeeper) TakeCode(notes []lang.HandNote, bars int, bar float64) (string, []int, int) {
	a, err := k.again(modwire.Question{Ask: modwire.AskTakeCode, Hand: notes, N: bars, Bar: bar})
	if err != nil {
		return "", nil, len(notes)
	}
	return codeText(a.Text), slices.Clone(a.Ints), count(a, 0, 0)
}

func (k takeKeeper) TakeNotes(code string) int {
	a, err := k.again(modwire.Question{Ask: modwire.AskTakeNotes, Code: code})
	if err != nil {
		return 0
	}
	return count(a, 0, 0)
}

func (k takeKeeper) KeptTakes(code, part string) ([]lang.KeptTake, int) {
	a, err := k.again(modwire.Question{Ask: modwire.AskKeptTakes, Code: code, Part: part})
	if err != nil {
		return nil, -1
	}
	n := lines(code)
	var out []lang.KeptTake
	for _, t := range a.Takes {
		if len(out) == maxEntries || t.N < 0 || t.N > maxCount || min(t.Line, t.VelLine, t.LenLine) < 0 || max(t.Line, t.VelLine, t.LenLine) > n {
			continue
		}
		t.Notes, t.Vel, t.Len = codeText(t.Notes), codeText(t.Vel), codeText(t.Len)
		out = append(out, t)
	}
	return out, count(a, 0, -1)
}

func (k takeKeeper) AddTake(code, part, take string, vel []int, lenSteps float64) ([]lang.Edit, int, error) {
	a, err := k.again(modwire.Question{Ask: modwire.AskAddTake, Code: code, Part: part, Take: take, Ints: vel, Len: lenSteps})
	if err != nil {
		return nil, 0, err
	}
	edits, err := k.fits(code, a.Edits)
	if err != nil {
		return nil, 0, err
	}
	return edits, count(a, 0, 0), nil
}

func (k takeKeeper) UseTake(code, part string, n int) ([]lang.Edit, error) {
	a, err := k.again(modwire.Question{Ask: modwire.AskUseTake, Code: code, Part: part, N: n})
	if err != nil {
		return nil, err
	}
	return k.fits(code, a.Edits)
}

// partMover is a Reader that answers lang.PartMover. The code it gives
// is made of the person's own, and is given as it is.
type partMover struct{ *Reader }

func (m partMover) Lift(code, part string) (string, bool) {
	a, err := m.again(modwire.Question{Ask: modwire.AskLift, Code: code, Part: part})
	if err != nil || !a.Yes {
		return "", false
	}
	return a.Text, true
}

// FitIn with no answer is the preset as it was.
func (m partMover) FitIn(preset, into string) string {
	a, err := m.again(modwire.Question{Ask: modwire.AskFitIn, Code: preset, Into: into})
	if err != nil {
		return preset
	}
	return a.Text
}

func (m partMover) Uses(code, part string) []string {
	a, err := m.again(modwire.Question{Ask: modwire.AskUses, Code: code, Part: part})
	if err != nil {
		return nil
	}
	return names(a.Names)
}

func (m partMover) Alone(now, before, part string) (string, []string, bool) {
	a, err := m.again(modwire.Question{Ask: modwire.AskAlone, Code: now, Before: before, Part: part})
	if err != nil || !a.Yes {
		return "", nil, false
	}
	return a.Text, names(a.Names), true
}

func (m partMover) PlugExample(name string, effect bool, plug, preset string) string {
	a, err := m.again(modwire.Question{Ask: modwire.AskPlugExample, Name: name, Effect: effect, Plug: plug, Preset: preset})
	if err != nil {
		return ""
	}
	return codeText(a.Text)
}

// soloist is a Reader that answers lang.Soloist.
type soloist struct{ *Reader }

func (s soloist) Apart(code string) bool {
	a, err := s.again(modwire.Question{Ask: modwire.AskApart, Code: code})
	return err == nil && a.Yes
}

// Only with no answer is the set whole.
func (s soloist) Only(code string, i int) string {
	a, err := s.again(modwire.Question{Ask: modwire.AskOnly, Code: code, N: i})
	if err != nil {
		return code
	}
	return a.Text
}

func (s soloist) OnlyOf(code string, i int, mine []string) (string, bool) {
	a, err := s.again(modwire.Question{Ask: modwire.AskOnlyOf, Code: code, N: i, Names: mine})
	if err != nil || !a.Yes {
		return "", false
	}
	return a.Text, true
}
