package glicol

import (
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Moves made live (a fader, a filter, a mute, the master, a plug-in's
// control) can be written into a set with Alt+w, as comments that make
// them again when the set runs (// move 1 level drums 0.75, // bass level
// 0.8). internal/songmodel reads them, the same for every language; this
// file hands Glicol's comments over, and keeps the names the program
// still asks this package for.

// Move is one such comment.
type Move = songmodel.Move

// Moves are the moves the code writes, in the order of their lines. A
// comment that does not read as one is left out.
func Moves(code string) []Move { return slices.Clone(Parse(code).Moves) }

func (s *Set) readMoves() {
	s.Moves = songmodel.Moves(s.saidOf(KindMove, KindLevel))
}

// readMove reads a move's comment; not ok for one that begins as a move
// and does not go on as one.
func readMove(c Comment) (mv Move, ok bool) {
	return songmodel.ReadMove(score.Line{No: c.Line, Text: c.Text})
}

// MovesText is the code's move comments alone, to tell when they change.
func MovesText(code string) string {
	var b strings.Builder
	s := Parse(code)
	for _, c := range s.Comments {
		if c.Kind != KindMove && c.Kind != KindLevel {
			continue
		}
		b.WriteString(strings.TrimSpace(s.Lines[c.Line-1]))
		b.WriteByte('\n')
	}
	return b.String()
}
