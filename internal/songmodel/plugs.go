package songmodel

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

// A part is given to a plug-in, or sent through one, in a comment:
//
//	lead plays Surge XT
//	lead plays Surge XT preset Warm Pad
//	lead through Dragonfly Room Reverb
//	keys plays sfz piano
//
// "plays" gives the part's notes to an instrument, in place of the
// language's own sound; "through" puts the part's sound through an effect
// (several, in order of their lines). The name is the plug-in's, as the
// Plug-ins page lists it; a preset is the plug-in's own name for one, or a
// file. "sfz" before the name plays an SFZ instrument on the built-in
// player: one installed by name, or an .sfz file.
var plugLine = regexp.MustCompile(`^(~?[A-Za-z][A-Za-z0-9_]*)\s+(plays|through)\s+(\S.*?)$`)

// PlugFields are the fields of a plays or through line: the part, the
// verb and what follows it; nil when text is not one.
func PlugFields(text string) []string { return plugLine.FindStringSubmatch(text) }

// PlugAt is where a plays or through line's fields are in text.
func PlugAt(text string) []int { return plugLine.FindStringSubmatchIndex(text) }

// PlugUse is one plug-in a set names in such a comment.
type PlugUse struct {
	Part   string
	Effect bool          // through: an effect; plays: an instrument
	Off    bool          // a through line that ends in off: the effect is bypassed
	SFZ    bool          // plays sfz NAME: an SFZ instrument, on the built-in player
	Voice  bool          // plays voice VOWELS…: the built-in singer (an SFZ too, made, not read)
	Tone   bool          // plays tone WAVE…: the built-in tone, the same way
	Slices *score.Slices // plays slices of \NAME (an SFZ too, made, not read)
	Name   string        // the plug-in, or the built-in effect
	Preset string
	Line   int // from 1
	// Builtin is through one of the built-in effects, with its options;
	// Bad is a word of them that is not an option and a number.
	Builtin bool
	Opts    map[string]float64
	Bad     string
	// Key is the part an effect listens to in place of its own input
	// (sidechain PART).
	Key string
}

// prose says whether what follows plays or through reads as a sentence
// and not as a plug-in's name: it has a clause (", " or "; ") or ends as a
// sentence does. A set's description (melody through MaGigaverb; a
// choir-like pad.) is then not taken for a plug-in, which would fail to
// load, or take the plug-in from the line that means it.
func prose(name string) bool {
	if strings.Contains(name, "; ") || strings.Contains(name, ", ") {
		return true
	}
	return strings.HasSuffix(name, ".") || strings.HasSuffix(name, "!") || strings.HasSuffix(name, "?") || strings.HasSuffix(name, ";") || strings.HasSuffix(name, ":")
}

// ProseMistakes say the lines left out as prose, so that a check shows
// them: the line may have been meant.
func ProseMistakes(lines []int, w Words) []lang.Mistake {
	var out []lang.Mistake
	for _, l := range lines {
		out = append(out, lang.Mistake{Line: l, Text: "this line reads as an instruction (plays or through) but ends like a sentence, so no plug-in is loaded for it; give the plug-in's name alone, or reword a description so it does not start with a " + w.Part + "'s name"})
	}
	return out
}

// cutOff takes the word off from the end of a through line's effect: it
// is there, and bypassed.
func cutOff(name string) (string, bool) {
	f := strings.Fields(name)
	if len(f) < 2 || f[len(f)-1] != "off" {
		return name, false
	}
	return strings.TrimSpace(name[:strings.LastIndex(name, "off")]), true
}

// Plugs reads the plays and through lines among lines, in their order.
// isFX says which names are built-in effects. prose are the lines left
// out because they read as a sentence about the song; copies are the
// copies a line for several parts made of a plug-in (Kars#2, Kars#3 beside
// Kars), by the plug-in's name lowered: a line that sets the plug-in sets
// them all.
func Plugs(lines []score.Line, isFX func(name string) bool) (out []PlugUse, prosed []int, copies map[string][]string) {
	for _, l := range lines {
		m := PlugFields(l.Text)
		if m == nil {
			continue
		}
		u := PlugUse{Part: m[1], Effect: m[2] == "through", Name: m[3], Line: l.No}
		if name, ok := cutOff(u.Name); ok && u.Effect { // bypassed: the sound goes by it
			u.Name, u.Off = name, true
		}
		if f := strings.Fields(u.Name); u.Effect && isFX(f[0]) {
			u.Builtin, u.Name = true, f[0]
			u.Opts, u.Key, u.Bad = FXOpts(strings.Join(f[1:], " "))
			out = append(out, u)
			continue
		}
		if named, _, _ := strings.Cut(u.Name, " preset "); prose(named) { // a sentence about the song, not a line for a plug-in
			prosed = append(prosed, l.No)
			continue
		}
		if u.Effect {
			u.Name, u.Key = SplitKey(u.Name)
		}
		if f := strings.Fields(u.Name); !u.Effect && len(f) > 0 && strings.EqualFold(f[0], "voice") {
			u.SFZ, u.Voice = true, true // its name is its words: voice ah oo ee
		} else if len(f) > 1 && !u.Effect && strings.EqualFold(f[0], "tone") {
			u.SFZ, u.Tone = true, true // and so is a tone's: tone bell decay 900
		} else if cut, ok := score.ReadSlices(u.Name); ok && !u.Effect {
			u.SFZ, u.Slices = true, &cut
		} else if rest, ok := strings.CutPrefix(u.Name, "sfz "); ok && !u.Effect {
			u.SFZ, u.Name = true, strings.TrimSpace(rest)
		} else if name, preset, ok := strings.Cut(u.Name, " preset "); ok {
			u.Name, u.Preset = strings.TrimSpace(name), strings.TrimSpace(preset)
		}
		out = append(out, u)
	}
	byLine := map[int]map[string]string{}
	for _, u := range out {
		if byLine[u.Line] == nil {
			byLine[u.Line] = map[string]string{}
		}
		byLine[u.Line][strings.ToLower(u.Name)] = u.Name
	}
	for _, u := range out {
		i := strings.LastIndex(u.Name, "#")
		if i <= 0 {
			continue
		}
		if _, err := strconv.Atoi(u.Name[i+1:]); err != nil {
			continue
		}
		base := strings.ToLower(u.Name[:i])
		if _, ok := byLine[u.Line][base]; ok {
			if copies == nil {
				copies = map[string][]string{}
			}
			copies[base] = append(copies[base], u.Name)
		}
	}
	return out, prosed, copies
}

// PlugSays is the line that has part play (or go through) a plug-in, without
// the comment's mark.
func PlugSays(part, name string, effect bool, preset string) string {
	verb := "plays"
	if effect {
		verb = "through"
	}
	s := part + " " + verb + " " + name
	if preset != "" {
		s += " preset " + preset
	}
	return s
}

// A comment can also set a plug-in's control as the set runs:
//
//	set "Surge XT" "Filter 1 Cutoff" 0.42
//
// The plug-in and the control are quoted, as their names have spaces.
var plugSetLine = regexp.MustCompile(`^set\s+"([^"]+)"\s+"([^"]+)"\s+([-+]?[0-9]*\.?[0-9]+(?:[eE][-+]?[0-9]+)?)$`)

// PlugSetFields are the fields of a set line: the plug-in, the control
// and the value; nil when text is not one.
func PlugSetFields(text string) []string { return plugSetLine.FindStringSubmatch(text) }

// PlugSet is one control a set sets in such a comment.
type PlugSet struct {
	Plug, Control string
	Value         float64
	Line          int // from 1
}

// PlugSets reads the set lines among lines, in their order.
func PlugSets(lines []score.Line) []PlugSet {
	var out []PlugSet
	for _, l := range lines {
		m := PlugSetFields(l.Text)
		if m == nil {
			continue
		}
		v, err := strconv.ParseFloat(m[3], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out = append(out, PlugSet{Plug: m[1], Control: m[2], Value: v, Line: l.No})
	}
	return out
}

// PlugSetSays is the line that sets plug's control to v, without the
// comment's mark.
func PlugSetSays(plug, control string, v float64) string {
	return fmt.Sprintf("set %q %q %s", plug, control, strconv.FormatFloat(v, 'g', 5, 64))
}

// A comment can have a plug-in's control move by itself, in time with the
// set:
//
//	lfo "Surge XT" "A Filter 1 Cutoff" sine 4 beats depth 0.3
//
// The shape is sine, triangle, saw, square or random; N beats is one
// cycle; depth is how far the control swings in all, as a part of its
// range (0.3: three tenths of it), half above and half below the value the
// control is set to.
var lfoLine = regexp.MustCompile(`^lfo\s+("\S.*?)$`)

// LFOFields are the fields of an lfo line: what follows the word; nil
// when text is not one.
func LFOFields(text string) []string { return lfoLine.FindStringSubmatch(text) }

// nearLFO is a comment that begins as an lfo line and has one of its words,
// but not the quotes its names go in.
var nearLFO = regexp.MustCompile(`^lfo\s+[^"\s].*\b(beats?|depth)\b`)

var lfoArgs = regexp.MustCompile(`^"([^"]+)"\s+"([^"]+)"\s+(\S+)\s+(\S+)\s+beats?\s+depth\s+(\S+)$`)

// LFOShapes are the shapes an lfo line can name.
var LFOShapes = []string{"sine", "triangle", "saw", "square", "random"}

func howLFO(w Words) string {
	return `a control moves by itself with ` + w.Mark + ` lfo "PLUG-IN" "CONTROL" SHAPE N beats depth D: SHAPE is sine, triangle, saw, square or random, N beats is one cycle (more than 0), and D is from 0 to 1, the part of the control's range it swings over`
}

// LFO is one such comment.
type LFO struct {
	Plug, Control string
	Shape         string
	Beats         float64 // one cycle
	Depth         float64 // 0 to 1: the part of the control's range it swings over in all
	Line          int     // from 1
}

// readLFO reads an lfo line; why says what is wrong with one that begins
// as an lfo and does not go on as one ("how": it is not shaped as one).
func readLFO(l score.Line) (o LFO, why string) {
	m := LFOFields(l.Text)
	if m == nil {
		return o, "how"
	}
	a := lfoArgs.FindStringSubmatch(m[1])
	if a == nil {
		return o, "how"
	}
	o = LFO{Plug: a[1], Control: a[2], Shape: strings.ToLower(a[3]), Line: l.No}
	if !slices.Contains(LFOShapes, o.Shape) {
		return o, fmt.Sprintf("%s is not a shape an lfo has: sine, triangle, saw, square or random", a[3])
	}
	var err error
	if o.Beats, err = Number(a[4]); err != nil || o.Beats <= 0 {
		return o, fmt.Sprintf("%s beats is not how long a cycle can be: a number of beats above 0", a[4])
	}
	if o.Depth, err = Number(a[5]); err != nil || o.Depth < 0 || o.Depth > 1 {
		return o, fmt.Sprintf("depth %s is not a depth: 0 to 1, the part of the control's range it swings over", a[5])
	}
	return o, ""
}

// LFOs reads the lfo lines among lines, in their order; of two lines for
// one control, the later. A line that is not read is left to LFOMistakes.
func LFOs(lines []score.Line) []LFO {
	var out []LFO
	at := map[string]int{} // by plug-in and control: where it is in out
	for _, l := range lines {
		if LFOFields(l.Text) == nil {
			continue
		}
		o, why := readLFO(l)
		if why != "" {
			continue
		}
		k := strings.ToLower(o.Plug) + "\x00" + strings.ToLower(o.Control)
		if i, ok := at[k]; ok {
			out[i] = o
			continue
		}
		at[k] = len(out)
		out = append(out, o)
	}
	return out
}

// LFOMistakes say the lfo lines that are not read, and why. lines are
// the set's lfo lines; words are its comments that say nothing, where one
// written without its quotes is.
func LFOMistakes(lines, words []score.Line, w Words) []lang.Mistake {
	var out []lang.Mistake
	for _, l := range lines {
		if LFOFields(l.Text) == nil {
			continue
		}
		if _, why := readLFO(l); why != "" {
			if why == "how" {
				why = howLFO(w)
			}
			out = append(out, lang.Mistake{Line: l.No, Text: w.Mark + " " + l.Text + " is not read: " + why})
		}
	}
	for _, l := range words {
		if nearLFO.MatchString(l.Text) {
			out = append(out, lang.Mistake{Line: l.No, Text: w.Mark + " " + l.Text + " is not read: " + howLFO(w)})
		}
	}
	return out
}

// Says is the line that has a control move so, without the comment's
// mark.
func (l LFO) Says() string {
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	return fmt.Sprintf("lfo %q %q %s %s beats depth %s", l.Plug, l.Control, l.Shape, num(l.Beats), num(l.Depth))
}
