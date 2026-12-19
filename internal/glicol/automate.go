package glicol

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Automation is a control's moves (// move …) as points in time: the
// editor lists a control's points and writes a change to one into its
// line.

// Target is the control a move is on, as its line says it: "level drums",
// "filter bass", "mute keys", "mixer volume", `set "Surge XT" "Cutoff"`.
func (m Move) Target() string {
	if m.Kind == "set" {
		return `set "` + m.Name + `" "` + m.Control + `"`
	}
	return m.Kind + " " + m.Name
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Text is the move as its line is written.
func (m Move) Text() string {
	value := num(m.Value)
	if m.Kind == "mute" {
		value = "off"
		if m.Value != 0 {
			value = "on"
		}
	}
	if m.Kind == "snapshot" {
		return "// move " + num(m.Beat) + " snapshot " + m.Name
	}
	line := "// move " + num(m.Beat) + " " + m.Target() + " " + value
	if m.Over > 0 && m.Kind != "mute" {
		line += " over " + num(m.Over)
	}
	return line
}

// Targets are the controls the set's moves are on, in the order they are
// first written.
func (s *Set) Targets() []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range s.Moves {
		if m.Kind == "snapshot" {
			continue // a whole mix, with no value to edit as a point
		}
		if t := m.Target(); !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// MovesOn are the moves on one control, in the order of their beats.
func (s *Set) MovesOn(target string) []Move {
	var out []Move
	for _, m := range s.Moves {
		if m.Target() == target {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Beat < out[j].Beat })
	return out
}

// ReadTarget reads a control as typed: "level drums", "filter bass", "mute
// keys", "mixer volume" or `set "Plug-in" "Control"`. It gives a move on it
// with no beat or value.
func ReadTarget(typed string) (Move, error) {
	how := fmt.Errorf(`a control is level CHAIN, filter CHAIN, mute CHAIN, mixer CONTROL or set "PLUG-IN" "CONTROL"`)
	typed = strings.TrimSpace(typed)
	kind, rest, _ := strings.Cut(typed, " ")
	rest = strings.TrimSpace(rest)
	switch kind {
	case "level", "filter", "mute", "mixer":
		if rest == "" || strings.ContainsAny(rest, " \t") {
			return Move{}, how
		}
		return Move{Kind: kind, Name: rest}, nil
	case "set":
		a := setArgs.FindStringSubmatch(rest + " 0")
		if a == nil || strings.TrimSpace(a[4]) != "" {
			return Move{}, how
		}
		return Move{Kind: kind, Name: a[1], Control: a[2]}, nil
	}
	return Move{}, how
}

// checkMove says what is wrong with a move's numbers, if anything.
func checkMove(m Move) error {
	switch {
	case m.Beat < 0 || m.Beat > 1e6:
		return fmt.Errorf("a move's beat is 0 or more")
	case m.Over < 0 || m.Over > 1e5:
		return fmt.Errorf("a glide is 0 beats or more")
	case m.Kind == "level" && (m.Value < 0 || m.Value > 1.5):
		return fmt.Errorf("a level is from 0 to 1.5 (1 is as the chain is)")
	case m.Kind == "filter" && (m.Value < 20 || m.Value > 20000):
		return fmt.Errorf("a filter is from 20 to 20000 Hz")
	}
	return nil
}

// SetMove writes m in place of the move on line m.Line.
func (s *Set) SetMove(m Move) (*Rewrite, error) {
	if !s.isMove(m.Line) {
		return nil, fmt.Errorf("line %d is not a move", m.Line)
	}
	if err := checkMove(m); err != nil {
		return nil, err
	}
	r := s.Rewrite()
	r.SetLine(m.Line, m.Text())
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
		r.Append(true, m.Text())
	} else {
		r.after(under, m.Text())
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
func ValueAt(moves []Move, beat float64) (float64, bool) {
	v, known := 0.0, false
	for _, m := range moves { // in the order of their beats (MovesOn)
		if m.Beat > beat {
			break
		}
		if m.Over > 0 && known && beat < m.Beat+m.Over {
			return v + (m.Value-v)*(beat-m.Beat)/m.Over, true
		}
		v, known = m.Value, true
	}
	return v, known
}
