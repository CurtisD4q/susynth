package songmodel

import (
	"fmt"
	"strings"
)

// Targets are the controls the set's moves are on, in the order they are
// first written.
func (s *Set) Targets() []string { return Targets(s.Moves) }

// MovesOn are the moves on one control, in the order of their beats.
func (s *Set) MovesOn(target string) []Move { return MovesOn(s.Moves, target) }

// SetMove writes m in place of the move on line m.Line.
func (s *Set) SetMove(m Move) (*Rewrite, error) {
	if !s.isMove(m.Line) {
		return nil, fmt.Errorf("line %d is not a move", m.Line)
	}
	if err := CheckMove(m, s.In); err != nil {
		return nil, err
	}
	r := s.Rewrite()
	r.SetLine(m.Line, s.In.Mark+" "+m.Says())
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
	if err := CheckMove(m, s.In); err != nil {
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
		r.Append(true, s.In.Mark+" "+m.Says())
	} else {
		r.After(under, s.In.Mark+" "+m.Says())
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

// ReadTarget reads a control as typed: "level drums", "filter bass", "mute
// keys", "mixer volume" or `set "Plug-in" "Control"`. It gives a move on it
// with no beat or value.
func (s *Set) ReadTarget(typed string) (Move, error) { return ReadTarget(typed, s.In) }

// MovesText is the set's move lines alone, to tell when they change.
func (s *Set) MovesText() string {
	var b strings.Builder
	for _, c := range s.Comments {
		if c.Kind != KindMove && c.Kind != KindLevel {
			continue
		}
		b.WriteString(strings.TrimSpace(s.Lines[c.Line-1]))
		b.WriteByte('\n')
	}
	return b.String()
}
