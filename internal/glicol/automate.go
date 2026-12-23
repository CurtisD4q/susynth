package glicol

import (
	"fmt"
	"strconv"

	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Automation is a control's moves (// move …) as points in time: the
// editor lists a control's points and writes a change to one into its
// line.

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// moveText is the move as its line is written in a Glicol set.
func moveText(m Move) string { return CommentMark + " " + m.Says() }

// Targets are the controls the set's moves are on, in the order they are
// first written.
func (s *Set) Targets() []string { return songmodel.Targets(s.Moves) }

// MovesOn are the moves on one control, in the order of their beats.
func (s *Set) MovesOn(target string) []Move { return songmodel.MovesOn(s.Moves, target) }

// ReadTarget reads a control as typed: "level drums", "filter bass", "mute
// keys", "mixer volume" or `set "Plug-in" "Control"`. It gives a move on it
// with no beat or value.
func ReadTarget(typed string) (Move, error) { return songmodel.ReadTarget(typed, inGlicol) }

// checkMove says what is wrong with a move's numbers, if anything.
func checkMove(m Move) error { return songmodel.CheckMove(m, inGlicol) }

// SetMove writes m in place of the move on line m.Line.
func (s *Set) SetMove(m Move) (*Rewrite, error) {
	if !s.isMove(m.Line) {
		return nil, fmt.Errorf("line %d is not a move", m.Line)
	}
	if err := checkMove(m); err != nil {
		return nil, err
	}
	r := s.Rewrite()
	r.SetLine(m.Line, moveText(m))
	return r, nil
}

func (s *Set) isMove(line int) bool {
	for _, m := range s.Moves {
		if m.Line == line {
			return true
		}
	}
	return false
}

// AddMove writes a new move: under the last move on the same control, or
// under the last move of all, or at the end of a set that has none.
func (s *Set) AddMove(m Move) (*Rewrite, error) {
	if err := checkMove(m); err != nil {
		return nil, err
	}
	r := s.Rewrite()
	under := 0
	for _, o := range s.Moves {
		if o.Target() == m.Target() {
			under = max(under, o.Line)
		}
	}
	if under == 0 {
		for _, o := range s.Moves {
			under = max(under, o.Line)
		}
	}
	if under == 0 {
		r.Append(true, moveText(m))
	} else {
		r.after(under, moveText(m))
	}
	return r, nil
}

// DeleteMove takes the move on that line out.
func (s *Set) DeleteMove(line int) (*Rewrite, error) {
	if !s.isMove(line) {
		return nil, fmt.Errorf("line %d is not a move", line)
	}
	r := s.Rewrite()
	r.Delete(line)
	return r, nil
}

// ValueAt is where a control's moves have it at a beat: the last move's
// value, or part-way along a glide. Not ok before the first move.
func ValueAt(moves []Move, beat float64) (float64, bool) { return songmodel.ValueAt(moves, beat) }
