package soundfile

import (
	"fmt"
	"regexp"
	"slices"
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
func setBinds(code, mark string) (binds []bind, lines []int, texts []string) {
	for i, l := range strings.Split(code, "\n") {
		if c, ok := strings.CutPrefix(strings.TrimSpace(l), mark); ok {
			c = strings.Join(strings.Fields(c), " ")
			if b, ok := bindOf(c + " "); ok {
				binds, lines, texts = append(binds, b), append(lines, i+1), append(texts, c)
			}
		}
	}
	return binds, lines, texts
}

// Hidden are the sound file's midi lines that do nothing beside code,
// each with why: the set has a line for the same control or note, or an
// earlier line of the sound file has. Line is the sound file's. A line
// the set says word for word is not among them: it is left out as the
// others are, but nothing is lost by it (convert copies a set's lines so).
func (sf *File) Hidden(code, mark string) []Problem {
	out, same := sf.hidden(code, mark)
	return slices.DeleteFunc(out, func(p Problem) bool { return same[p.Line] })
}

// hidden is Hidden with the lines the set says word for word, and which
// those are, by line.
func (sf *File) hidden(code, mark string) (out []Problem, same map[int]bool) {
	if sf == nil {
		return nil, nil
	}
	same = map[int]bool{}
	own, at, said := setBinds(code, mark)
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
				if said[j] == strings.Join(strings.Fields(l), " ") {
					same[sf.LineNos[i]] = true
				}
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
	return out, same
}

// hides says which of the sound file's lines Hidden names, by index.
func (sf *File) hides(code, mark string) map[int]bool {
	lineAt := map[int]int{}
	for i, n := range sf.LineNos {
		lineAt[n] = i
	}
	out := map[int]bool{}
	all, _ := sf.hidden(code, mark)
	for _, p := range all {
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

// ---- writing ------------------------------------------------------------

// lineOf is a line of a sound file's text as Parse reads it: trimmed, a
// pasted // taken off, its tag cut.
func lineOf(l string) string {
	l = strings.TrimSpace(l)
	l = strings.TrimSpace(strings.TrimPrefix(l, "//"))
	l, _ = cutTag(l)
	return l
}

// edit is text with the lines drop names taken out, and add (if any) put
// where the first of them was, or at the end.
func edit(text, add string, drop func(l string) bool) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	out := make([]string, 0, len(lines)+1)
	placed := add == ""
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") && drop(lineOf(l)) {
			if !placed {
				out, placed = append(out, add), true
			}
			continue
		}
		out = append(out, l)
	}
	if !placed {
		out = append(out, add)
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// MidiLine is a midi line as a sound file has it: the control (cc) or
// note, its channel (0: any), what it does (level drums, next section…,
// as a set's // midi line says it) and its tag ("" for none).
func MidiLine(cc bool, number, channel int, what, tag string) string {
	kind := "note"
	if cc {
		kind = "cc"
	}
	line := "midi " + kind + " " + strconv.Itoa(number)
	if channel != 0 {
		line += " channel " + strconv.Itoa(channel)
	}
	line += " " + strings.TrimSpace(what)
	if tag = strings.TrimSpace(strings.ReplaceAll(tag, "\n", " ")); tag != "" {
		line += "  # " + tag
	}
	return line
}

// PutMidi is text with a control (cc) or note doing what: its line is
// written over every line that could be for the same message, so the
// control does one thing. what "" takes its lines out.
func PutMidi(text string, cc bool, number, channel int, what, tag string) string {
	want := bind{kind: "note", number: number, channel: channel}
	if cc {
		want.kind = "cc"
	}
	add := ""
	if strings.TrimSpace(what) != "" {
		add = MidiLine(cc, number, channel, what, tag)
	}
	return edit(text, add, func(l string) bool {
		b, ok := bindOf(l)
		return ok && b.kind != "play" && b.meets(want)
	})
}

// PutMidiPlay is text with the keys playing chain, and no other: chain ""
// has the file say nothing of what the keys play.
func PutMidiPlay(text, chain string) string {
	add := ""
	if chain != "" {
		add = "midi notes play " + chain
	}
	return edit(text, add, func(l string) bool { return midiPlay.MatchString(l) })
}

// ---- the log of takes ---------------------------------------------------

// Take is a take as the sound file logs it. The take's notes are music,
// and are in the set (a comment above the chain keeps each); the log says
// what the set does not: who played it, and when.
//
//	take lead 3 · 8 notes over 2 bars · MIDI device · 2026-12-20 14:02 · in use
type Take struct {
	Chain  string
	N      int
	Notes  int
	Bars   int
	Device string // what it was played on
	When   string // the day and minute, as written
	InUse  bool   // the chain plays this take
	Line   int
}

var takeLine = regexp.MustCompile(`^take\s+([a-z][a-z0-9_]*)\s+([0-9]+)\s+·\s+([0-9]+) notes? over ([0-9]+) bars?\s+·\s+(.*?)\s+·\s+([0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2})(\s+·\s+in use)?$`)

func takeOf(line string) (Take, bool) {
	m := takeLine.FindStringSubmatch(line)
	if m == nil {
		return Take{}, false
	}
	t := Take{Chain: m[1], Device: m[5], When: m[6], InUse: m[7] != ""}
	t.N, _ = strconv.Atoi(m[2])
	t.Notes, _ = strconv.Atoi(m[3])
	t.Bars, _ = strconv.Atoi(m[4])
	return t, true
}

// String is the take as its line.
func (t Take) String() string {
	plural := func(n int, what string) string {
		if n == 1 {
			return "1 " + what
		}
		return strconv.Itoa(n) + " " + what + "s"
	}
	device := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(t.Device, "·", "-"), "\n", " "))
	if device == "" {
		device = "by hand"
	}
	s := fmt.Sprintf("take %s %d · %s over %s · %s · %s", t.Chain, t.N, plural(t.Notes, "note"), plural(t.Bars, "bar"), device, t.When)
	if t.InUse {
		s += " · in use"
	}
	return s
}

// PutTake is text with take logged, in place of a line for the same
// chain's take of that number. If it is in use, no other of the chain is.
func PutTake(text string, take Take) string {
	if take.InUse {
		text = UseTake(text, take.Chain, -1)
	}
	return edit(text, take.String(), func(l string) bool {
		t, ok := takeOf(l)
		return ok && t.Chain == take.Chain && t.N == take.N
	})
}

// UseTake is text with take n of chain marked as the one in use, and the
// chain's others not: n that is no logged take (0, the notes the chain
// had before its takes, or -1) leaves none marked.
func UseTake(text, chain string, n int) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if t, ok := takeOf(lineOf(l)); ok && t.Chain == chain && t.InUse != (t.N == n) {
			t.InUse = t.N == n
			lines[i] = t.String()
		}
	}
	return strings.Join(lines, "\n")
}

// DropMidiDoing is text without its midi lines that do what (level drums,
// master…): a thing is moved by one control.
func DropMidiDoing(text, what string) string {
	what = strings.TrimSpace(what)
	return edit(text, "", func(l string) bool {
		loc := midiBind.FindStringIndex(l)
		return loc != nil && strings.TrimSpace(l[loc[1]:]) == what
	})
}

// AddWiring is text with each of lines (midi lines, as a sound file has
// them) added at its end, but for those whose control or note, or whose
// say of which chain the keys play, text has a line for already. added is
// how many went in.
func AddWiring(text string, lines []string) (out string, added int) {
	var have []bind
	for _, l := range strings.Split(text, "\n") {
		if b, ok := bindOf(lineOf(l) + " "); ok {
			have = append(have, b)
		}
	}
	out = strings.TrimRight(text, "\n")
	for _, l := range lines {
		rest, _ := cutTag(strings.TrimSpace(l))
		b, ok := bindOf(rest + " ")
		if !ok || slices.ContainsFunc(have, b.meets) {
			continue
		}
		if out != "" {
			out += "\n"
		}
		out += strings.TrimSpace(l)
		have = append(have, b)
		added++
	}
	if out != "" {
		out += "\n"
	}
	return out, added
}

// KeepTakes is text with the log's lines for takes that has says the set
// does not have taken out (a take recorded and then taken back, or never
// saved), and the rest as they were. dropped is how many went.
func KeepTakes(text string, has func(chain string, n int) bool) (out string, dropped int) {
	out = edit(text, "", func(l string) bool {
		t, ok := takeOf(l)
		if ok && !has(t.Chain, t.N) {
			dropped++
			return true
		}
		return false
	})
	return out, dropped
}
