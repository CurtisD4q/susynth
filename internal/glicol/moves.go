package glicol

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Moves made live (a fader, a filter, a mute, the master, a plug-in's
// control) can be written into a set with Alt+w, as comments that make
// them again when the set runs, timed in beats from the bar it starts on:
//
//	// move 1 level drums 0.75
//	// move 2.5 filter bass 1200 over 1
//	// move 4 mute keys on
//	// move 4 mixer volume 0.8 over 2
//	// move 6 set "Surge XT" "Cutoff" 0.4 over 1
//	// move 16 snapshot chorus          a mix kept by name (the Mixer's k), all at once
//
// "over" glides there in that many beats, from where the move before it
// on the same control left it.
var moveLine = regexp.MustCompile(`^\s*//\s*move\s+([0-9]*\.?[0-9]+)\s+(level|filter|mute|mixer|set|snapshot)\s+(\S.*?)\s*$`)

// Move is one such comment.
type Move struct {
	Beat float64
	Kind string // level, filter, mute, mixer or set
	// Name is the track (level, filter, mute), the master's control
	// (mixer) or the plug-in (set); Control is a plug-in's control.
	Name, Control string
	Value         float64 // mute: 1 on, 0 off
	Over          float64 // beats; 0: at once
	Line          int     // from 1
}

var setArgs = regexp.MustCompile(`^"([^"]+)"\s+"([^"]+)"\s+(\S+)(.*)$`)

// Moves are the moves the code writes, in the order of their lines. A
// comment that does not read as one is left out.
func Moves(code string) []Move { return slices.Clone(Parse(code).Moves) }

func (s *Set) readMoves() {
	for _, c := range s.Comments {
		switch c.Kind {
		case KindMove:
			if mv, ok := readMove(c); ok {
				s.Moves = append(s.Moves, mv)
			}
		case KindLevel: // where a track's fader stands: a move at the start
			name, v, _ := songmodel.ReadLevel(score.Line{No: c.Line, Text: c.Text})
			s.Moves = append(s.Moves, Move{Kind: "level", Name: name, Value: v, Line: c.Line})
		}
	}
}

// A level line is where a track's fader stands, said plainly: // bass
// level 0.8 is // move 0 level bass 0.8. internal/songmodel reads it.

// readMove reads a move's comment; not ok for one that begins as a move
// and does not go on as one.
func readMove(c Comment) (mv Move, ok bool) {
	m := c.m
	mv = Move{Kind: m[2], Line: c.Line}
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
