package songmodel

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// Moves made live (a fader, a filter, a mute, the master, a plug-in's
// control) can be written into a set as comments that make them again
// when the set runs, timed in beats from the bar it starts on:
//
//	move 1 level drums 0.75
//	move 2.5 filter bass 1200 over 1
//	move 4 mute keys on
//	move 4 mixer volume 0.8 over 2
//	move 6 set "Surge XT" "Cutoff" 0.4 over 1
//	move 16 snapshot chorus          a mix kept by name, all at once
//
// "over" glides there in that many beats, from where the move before it
// on the same control left it. Where a part's fader stands is also said
// plainly, bass level 0.8, which is move 0 level bass 0.8.
var moveLine = regexp.MustCompile(`^move\s+([0-9]*\.?[0-9]+)\s+(level|filter|mute|mixer|set|snapshot)\s+(\S.*?)$`)

// MoveFields are a move line's beat, its kind and the rest of it.
func MoveFields(text string) []string { return moveLine.FindStringSubmatch(text) }

// Move is one such comment.
type Move struct {
	Beat float64
	Kind string // level, filter, mute, mixer, set or snapshot
	// Name is the part's track (level, filter, mute), the master's
	// control (mixer), the plug-in (set) or the kept mix (snapshot);
	// Control is a plug-in's control.
	Name, Control string
	Value         float64 // mute: 1 on, 0 off
	Over          float64 // beats; 0: at once
	Line          int     // from 1
}

var setArgs = regexp.MustCompile(`^"([^"]+)"\s+"([^"]+)"\s+(\S+)(.*)$`)

// ReadMove reads a move line; not ok for one that begins as a move and
// does not go on as one, nor for a comment that is no move line.
func ReadMove(l score.Line) (mv Move, ok bool) {
	m := moveLine.FindStringSubmatch(l.Text)
	if m == nil {
		return Move{Line: l.No}, false
	}
	mv = Move{Kind: m[2], Line: l.No}
	mv.Beat, _ = strconv.ParseFloat(m[1], 64)
	var value, rest string
	if mv.Kind == "snapshot" { // a mix kept by name: nothing more is said
		f := strings.Fields(m[3])
		if len(f) != 1 {
			return mv, false
		}
		mv.Name = f[0]
		return mv, true
	}
	if mv.Kind == "set" {
		a := setArgs.FindStringSubmatch(m[3])
		if a == nil {
			return mv, false
		}
		mv.Name, mv.Control, value, rest = a[1], a[2], a[3], a[4]
	} else {
		f := strings.Fields(m[3])
		if len(f) < 2 {
			return mv, false
		}
		mv.Name, value, rest = f[0], f[1], strings.Join(f[2:], " ")
	}
	switch {
	case mv.Kind == "mute" && (value == "on" || value == "off"):
		if value == "on" {
			mv.Value = 1
		}
	case mv.Kind == "mute":
		return mv, false
	default:
		v, err := Number(value)
		if err != nil {
			return mv, false
		}
		mv.Value = v
	}
	if f := strings.Fields(rest); len(f) == 2 && f[0] == "over" && mv.Kind != "mute" {
		over, err := Number(f[1])
		if err != nil || over < 0 {
			return mv, false
		}
		mv.Over = over
	} else if len(f) > 0 {
		return mv, false
	}
	return mv, true
}

// Moves are the moves the comments write, in the order of their lines: a
// move line that reads as one, and a level line as a move at the start.
// A comment that does not read as either is left out.
func Moves(lines []score.Line) []Move {
	var out []Move
	for _, l := range lines {
		if moveLine.MatchString(l.Text) {
			if mv, ok := ReadMove(l); ok {
				out = append(out, mv)
			}
		} else if name, v, ok := ReadLevel(l); ok {
			out = append(out, Move{Kind: "level", Name: name, Value: v, Line: l.No})
		}
	}
	return out
}

// Target is the control a move is on, as its line says it: "level drums",
// "filter bass", "mute keys", "mixer volume", `set "Surge XT" "Cutoff"`.
func (m Move) Target() string {
	if m.Kind == "set" {
		return `set "` + m.Name + `" "` + m.Control + `"`
	}
	return m.Kind + " " + m.Name
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Says is the move as its comment is written, without the comment's mark.
func (m Move) Says() string {
	value := num(m.Value)
	if m.Kind == "mute" {
		value = "off"
		if m.Value != 0 {
			value = "on"
		}
	}
	if m.Kind == "snapshot" {
		return "move " + num(m.Beat) + " snapshot " + m.Name
	}
	line := "move " + num(m.Beat) + " " + m.Target() + " " + value
	if m.Over > 0 && m.Kind != "mute" {
		line += " over " + num(m.Over)
	}
	return line
}

// Targets are the controls moves are on, in the order they are first
// written.
func Targets(moves []Move) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range moves {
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
func MovesOn(moves []Move, target string) []Move {
	var out []Move
	for _, m := range moves {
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
func ReadTarget(typed string, w Words) (Move, error) {
	part := strings.ToUpper(w.Part)
	how := fmt.Errorf(`a control is level %s, filter %s, mute %s, mixer CONTROL or set "PLUG-IN" "CONTROL"`, part, part, part)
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

// CheckMove says what is wrong with a move's numbers, if anything.
func CheckMove(m Move, w Words) error {
	switch {
	case m.Beat < 0 || m.Beat > 1e6:
		return fmt.Errorf("a move's beat is 0 or more")
	case m.Over < 0 || m.Over > 1e5:
		return fmt.Errorf("a glide is 0 beats or more")
	case m.Kind == "level" && (m.Value < 0 || m.Value > 1.5):
		return fmt.Errorf("a level is from 0 to 1.5 (1 is as the %s is)", w.Part)
	case m.Kind == "filter" && (m.Value < 20 || m.Value > 20000):
		return fmt.Errorf("a filter is from 20 to 20000 Hz")
	}
	return nil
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
