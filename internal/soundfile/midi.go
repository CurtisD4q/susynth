package soundfile

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MIDI lines in a sound file (midi cc 21 filter bass, midi notes play
// lead) are the song's wiring to a controller. They are a set's // midi
// lines without the mark, and Merge gives them to the code as it does the
// rest. Two things are theirs alone:
//
//   - A knob moves one thing. A control or note the set has a line for is
//     the set's: the sound file's line for the same one is left out, and
//     Hidden says so. So is a second line for it in the sound file itself:
//     the first is kept. A set that says which chain the keys play
//     (midi notes play) says it for the song.
//   - A line may end in a tag, after a #, that says where the control is
//     on the controller it was learnt from (# knob 1, Launchkey Mini). It
//     is for reading: the numbers before it are what act.

var midiBind = regexp.MustCompile(`^midi\s+(cc|note)\s+([0-9]+)(?:\s+channel\s+([0-9]+))?\s`)
var midiPlay = regexp.MustCompile(`^midi\s+notes\s+play\s`)

// bind is the control or note a midi line is for.
type bind struct {
	kind    string // "cc", "note", or "play" for midi notes play
	number  int
	channel int // 0: any
}

func bindOf(line string) (bind, bool) {
	if midiPlay.MatchString(line) {
		return bind{kind: "play"}, true
	}
	m := midiBind.FindStringSubmatch(line)
	if m == nil {
		return bind{}, false
	}
	b := bind{kind: m[1]}
	b.number, _ = strconv.Atoi(m[2])
	b.channel, _ = strconv.Atoi(m[3])
	return b, true
}

// meets reports whether one message could be both binds'.
func (b bind) meets(o bind) bool {
	if b.kind != o.kind {
		return false
	}
	if b.kind == "play" {
		return true
	}
	return b.number == o.number && (b.channel == 0 || o.channel == 0 || b.channel == o.channel)
}

func (b bind) String() string {
	if b.kind == "play" {
		return "which chain the keys play"
	}
	s := b.kind + " " + strconv.Itoa(b.number)
	if b.channel != 0 {
		s += " on channel " + strconv.Itoa(b.channel)
	}
	return s
}

// cutTag takes the tag off a midi line: what follows a # after a space.
func cutTag(line string) (rest, tag string) {
	if !strings.HasPrefix(line, "midi ") {
		return line, ""
	}
	if i := strings.Index(line, " #"); i >= 0 {
		return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+2:])
	}
	return line, ""
}

// setBinds are the binds of the code's own // midi lines, and the line
// each is on (from 1).
func setBinds(code, mark string) (binds []bind, lines []int) {
	for i, l := range strings.Split(code, "\n") {
		if c, ok := strings.CutPrefix(strings.TrimSpace(l), mark); ok {
			if b, ok := bindOf(strings.TrimSpace(c)); ok {
				binds, lines = append(binds, b), append(lines, i+1)
			}
		}
	}
	return binds, lines
}

// Hidden are the sound file's midi lines that do nothing beside code,
// each with why: the set has a line for the same control or note, or an
// earlier line of the sound file has. Line is the sound file's.
func (sf *File) Hidden(code, mark string) []Problem {
	if sf == nil {
		return nil
	}
	var out []Problem
	own, at := setBinds(code, mark)
	var kept []bind
	var keptAt []int
	for i, l := range sf.Lines {
		b, ok := bindOf(l)
		if !ok {
			continue
		}
		why := ""
		for j, o := range own {
			if b.meets(o) {
				why = fmt.Sprintf("the set says %s itself (line %d), and the set wins", b, at[j])
				break
			}
		}
		if why == "" && b.kind != "play" {
			for j, o := range kept {
				if b.meets(o) {
					why = fmt.Sprintf("line %d has %s already: a knob moves one thing", keptAt[j], b)
					break
				}
			}
		}
		if why != "" {
			out = append(out, Problem{sf.LineNos[i], l + " is not used: " + why})
			continue
		}
		kept, keptAt = append(kept, b), append(keptAt, sf.LineNos[i])
	}
	return out
}

// hides says which of the sound file's lines Hidden names, by index.
func (sf *File) hides(code, mark string) map[int]bool {
	lineAt := map[int]int{}
	for i, n := range sf.LineNos {
		lineAt[n] = i
	}
	out := map[int]bool{}
	for _, p := range sf.Hidden(code, mark) {
		out[lineAt[p.Line]] = true
	}
	return out
}

// Where says where line of merged code (from 1; code as Merge gave it,
// set as it was given to Merge) came from: 0 for a line of the set, or
// the sound file's own line number.
func (sf *File) Where(set, mark string, line int) int {
	if sf == nil || line <= 0 {
		return 0
	}
	first := strings.Count(strings.TrimRight(set, "\n"), "\n") + 2
	if line < first {
		return 0
	}
	nos := sf.merged(set, mark)
	if i := line - first; i < len(nos) {
		return nos[i]
	}
	return 0
}

// Tag is the tag of the sound file's midi line for a control or note
// ("" for none): where it is on the controller it came from.
func (sf *File) Tag(cc bool, number, channel int) string {
	if sf == nil {
		return ""
	}
	want := bind{kind: "note", number: number, channel: channel}
	if cc {
		want.kind = "cc"
	}
	for i, l := range sf.Lines {
		if b, ok := bindOf(l); ok && b.kind != "play" && b.meets(want) {
			return sf.Tags[i]
		}
	}
	return ""
}
