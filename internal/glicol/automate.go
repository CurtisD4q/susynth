package glicol

import (
	"strconv"

	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Automation is a control's moves (// move …) as points in time: the
// editor lists a control's points and writes a change to one into its
// line.

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// moveText is the move as its line is written in a Glicol set.
func moveText(m Move) string { return CommentMark + " " + m.Says() }

// ReadTarget reads a control as typed: "level drums", "filter bass", "mute
// keys", "mixer volume" or `set "Plug-in" "Control"`. It gives a move on it
// with no beat or value.
func ReadTarget(typed string) (Move, error) { return songmodel.ReadTarget(typed, inGlicol) }

// SetMove writes m in place of the move on line m.Line.
func (s *Set) SetMove(m Move) (*Rewrite, error) { return s.rewritten(s.Set.SetMove(m)) }

// AddMove writes a new move: under the last move on the same control, or
// under the last move of all, or at the end of a set that has none.
func (s *Set) AddMove(m Move) (*Rewrite, error) { return s.rewritten(s.Set.AddMove(m)) }

// DeleteMove takes the move on that line out.
func (s *Set) DeleteMove(line int) (*Rewrite, error) { return s.rewritten(s.Set.DeleteMove(line)) }

// ValueAt is where a control's moves have it at a beat: the last move's
// value, or part-way along a glide. Not ok before the first move.
func ValueAt(moves []Move, beat float64) (float64, bool) { return songmodel.ValueAt(moves, beat) }
