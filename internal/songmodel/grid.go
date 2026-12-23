package songmodel

import (
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// A part's grid is its notes as steps to edit, in a language that writes
// them so (Glicol's seq): a cell for each word, a note or a rest. A change to a cell is a change to that word of
// the code. What a cell cannot say (a word of several notes, a ~chain) is
// shown and left to the code, and so is a whole chain whose notes are not
// its own seq's: a pattern's, a drummer's, the chords'.

// GridCell is one step.
type GridCell struct {
	Text   string
	Note   int  // 0: a rest, or not a single note
	Locked bool // more than one note, or a ~chain: changed in the code
	// Index is which of the chain's notes it is, from 0 (-1: a rest):
	// what its vel, len and slide lines count by.
	Index        int
	Level, Beats float64 // as the set's vel and len lines say; 0: they do not
	Slides       bool
	// Line, From and To are where the cell is written: its line, from 1,
	// and its characters, in runes from 0.
	Line     int
	From, To int
}

// Grid is a part's steps.
type Grid struct {
	Part  string
	Cells []GridCell
	Speed float64 // times round in a bar
	Drum  bool    // its notes are hits: one is as good as another
	// Why says why the steps cannot be changed here ("": they can).
	Why string
}

// SetCell writes a cell of the grid: a note, or "_" for a rest.
func (r *Rewrite) SetCell(g Grid, i int, text string) bool {
	if i < 0 || i >= len(g.Cells) || g.Why != "" || g.Cells[i].Locked {
		return false
	}
	c := g.Cells[i]
	return r.SetSpan(c.Line, c.From, c.To, text)
}

// SetCells writes the whole grid anew: as many steps as there are words.
func (r *Rewrite) SetCells(g Grid, words []string) bool {
	if len(g.Cells) == 0 || len(words) == 0 || g.Why != "" {
		return false
	}
	first, last := g.Cells[0], g.Cells[len(g.Cells)-1]
	return r.SetSpan(first.Line, first.From, last.To, strings.Join(words, " "))
}

// Words are the grid's steps as the code has them.
func (g Grid) Words() []string {
	out := make([]string, len(g.Cells))
	for i, c := range g.Cells {
		out[i] = c.Text
	}
	return out
}

// CellAt is where cell i is written: its line, and its first column.
func (g Grid) CellAt(i int) (line, col int) { return g.Cells[i].Line, g.Cells[i].From }

// NoteMoved keeps what the set says of each of a chain's notes with its
// note when one is put in or taken out as note k (from 0) of the n the
// chain had: its vel and len lines, where they have a word for each note,
// and the notes its slide line names. A vel or len of fewer words is a
// pattern that goes round, and is left.
func (r *Rewrite) NoteMoved(chain string, k, n int, added bool) {
	s := r.set
	for _, kind := range []Kind{KindVel, KindLen} {
		for _, c := range s.SaidOf(kind) {
			words := strings.Fields(c.Fields[2])
			if c.Fields[1] != chain || len(words) != n || k > len(words) {
				continue
			}
			if added {
				words = slices.Insert(words, k, "-")
			} else if k < len(words) {
				words = slices.Delete(words, k, k+1)
			}
			said := false
			for _, w := range words {
				said = said || w != "-"
			}
			if !said {
				r.Delete(c.Line)
				continue
			}
			r.SetLine(c.Line, s.In.Mark+" "+chain+" "+string(kind)+" "+strings.Join(words, " "))
		}
	}
	for _, x := range s.Score.Rules {
		if x.Kind != score.KindSlide || x.Err != "" || len(x.Notes) == 0 || !slices.Equal(x.Names, []string{chain}) {
			continue
		}
		var notes []string
		for _, note := range x.Notes { // counted from 1
			switch {
			case added && note > k:
				note++
			case !added && note == k+1:
				continue
			case !added && note > k+1:
				note--
			}
			notes = append(notes, strconv.Itoa(note))
		}
		head, _, _ := strings.Cut(x.Text, " notes ")
		if len(notes) == 0 {
			r.Delete(x.Line)
			continue
		}
		rest := ""
		if _, after, ok := strings.Cut(x.Text, " bars "); ok {
			rest = " bars " + after
		} else if _, after, ok := strings.Cut(x.Text, " in "); ok {
			rest = " in " + after
		}
		r.SetLine(x.Line, s.In.Mark+" "+head+" notes "+strings.Join(notes, " ")+rest)
	}
}
