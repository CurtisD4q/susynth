package glicol

import (
	"regexp"
	"strconv"
	"strings"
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
//
// "over" glides there in that many beats, from where the move before it
// on the same control left it.
var moveLine = regexp.MustCompile(`^\s*//\s*move\s+([0-9]*\.?[0-9]+)\s+(level|filter|mute|mixer|set)\s+(.+?)\s*$`)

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
func Moves(code string) []Move {
	var out []Move
	for i, line := range strings.Split(code, "\n") {
		m := moveLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		mv := Move{Kind: m[2], Line: i + 1}
		mv.Beat, _ = strconv.ParseFloat(m[1], 64)
		var value, rest string
		if mv.Kind == "set" {
			a := setArgs.FindStringSubmatch(m[3])
			if a == nil {
				continue
			}
			mv.Name, mv.Control, value, rest = a[1], a[2], a[3], a[4]
		} else {
			f := strings.Fields(m[3])
			if len(f) < 2 {
				continue
			}
			mv.Name, value, rest = f[0], f[1], strings.Join(f[2:], " ")
		}
		switch {
		case mv.Kind == "mute" && (value == "on" || value == "off"):
			if value == "on" {
				mv.Value = 1
			}
		case mv.Kind == "mute":
			continue
		default:
			v, err := strconv.ParseFloat(value, 64)
			if err != nil {
				continue
			}
			mv.Value = v
		}
		if f := strings.Fields(rest); len(f) == 2 && f[0] == "over" && mv.Kind != "mute" {
			mv.Over, _ = strconv.ParseFloat(f[1], 64)
		} else if len(f) > 0 {
			continue
		}
		out = append(out, mv)
	}
	return out
}

// MovesText is the code's move comments alone, to tell when they change.
func MovesText(code string) string {
	var b strings.Builder
	for _, line := range strings.Split(code, "\n") {
		if moveLine.MatchString(line) {
			b.WriteString(strings.TrimSpace(line))
			b.WriteByte('\n')
		}
	}
	return b.String()
}
