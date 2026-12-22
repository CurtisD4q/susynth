package glicol

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// Glicol's language has no word for a plug-in, so a set says it in a
// comment, as it says its tempo:
//
//	// lead plays Surge XT
//	// lead plays Surge XT preset Warm Pad
//	// lead through Dragonfly Room Reverb
//	// keys plays sfz piano
//
// "plays" gives the chain's notes to an instrument, in place of Glicol's
// synth; "through" puts the chain's sound through an effect (several, in
// order of their lines). The name is the plug-in's, as the Plug-ins page
// lists it; a preset is the plug-in's own name for one, or a file. "sfz"
// before the name plays an SFZ instrument on the built-in player: one
// installed by name (susynth-glicol instruments), or an .sfz file.
var plugLine = regexp.MustCompile(`^\s*//\s*(~?[A-Za-z][A-Za-z0-9_]*)\s+(plays|through)\s+(\S.*?)\s*$`)

// PlugUse is one plug-in a set names in such a comment.
type PlugUse struct {
	Chain  string
	Effect bool          // through: an effect; plays: an instrument
	Off    bool          // a through line that ends in off: the effect is bypassed
	SFZ    bool          // plays sfz NAME: an SFZ instrument, on the built-in player
	Voice  bool          // plays voice VOWELS…: the built-in singer (an SFZ too, made, not read)
	Tone   bool          // plays tone WAVE…: the built-in tone, the same way
	Slices *score.Slices // plays slices of \NAME (an SFZ too, made, not read)
	Name   string        // the plug-in, or the built-in effect
	Preset string
	Line   int // from 1
	// Builtin is through one of the built-in effects (IsFX), with its
	// options; Bad is a word of them that is not an option and a number.
	Builtin bool
	Opts    map[string]float64
	Bad     string
	// Key is the chain an effect listens to in place of its own input
	// (sidechain CHAIN).
	Key string
}

// prose says whether what follows plays or through reads as a sentence
// and not as a plug-in's name: it has a clause (", " or "; ") or ends as a
// sentence does. A set's description (// melody through MaGigaverb; a
// choir-like pad.) is then not taken for a plug-in, which would fail to
// load, or take the plug-in from the line that means it.
func prose(name string) bool {
	if strings.Contains(name, "; ") || strings.Contains(name, ", ") {
		return true
	}
	return strings.HasSuffix(name, ".") || strings.HasSuffix(name, "!") || strings.HasSuffix(name, "?") || strings.HasSuffix(name, ";") || strings.HasSuffix(name, ":")
}

// proseMistakes say the lines left out as prose, so that check shows them:
// the line may have been meant.
func (s *Set) proseMistakes() []Mistake {
	var out []Mistake
	for _, l := range s.prose {
		out = append(out, Mistake{l, "this line reads as an instruction (plays or through) but ends like a sentence, so no plug-in is loaded for it; give the plug-in's name alone, or reword a description so it does not start with a chain's name"})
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

// Plugs are the plug-ins the code names, in the order of their lines.
func Plugs(code string) []PlugUse { return slices.Clone(Parse(code).Plugs) }

func (s *Set) readPlugs() {
	out := s.Plugs
	defer func() { s.Plugs = out }()
	for _, c := range s.Said(KindPlug) {
		m := c.m
		u := PlugUse{Chain: m[1], Effect: m[2] == "through", Name: m[3], Line: c.Line}
		if name, ok := cutOff(u.Name); ok && u.Effect { // bypassed: the sound goes by it
			u.Name, u.Off = name, true
		}
		if f := strings.Fields(u.Name); u.Effect && IsFX(f[0]) {
			u.Builtin, u.Name = true, f[0]
			u.Opts, u.Key, u.Bad = FXOpts(strings.Join(f[1:], " "))
			out = append(out, u)
			continue
		}
		if named, _, _ := strings.Cut(u.Name, " preset "); prose(named) { // a sentence about the song, not a line for a plug-in
			s.prose = append(s.prose, c.Line)
			continue
		}
		if u.Effect {
			u.Name, u.Key = splitKey(u.Name)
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
	// the copies a group line made (Kars#2, Kars#3 beside Kars), by the
	// plug-in's name lowered: a set line or move that names the plug-in
	// sets them all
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
			if s.copies == nil {
				s.copies = map[string][]string{}
			}
			s.copies[base] = append(s.copies[base], u.Name)
		}
	}
	for _, c := range s.Said(KindPlugSet) {
		v, err := strconv.ParseFloat(c.m[3], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		s.PlugSets = append(s.PlugSets, PlugSet{Plug: c.m[1], Control: c.m[2], Value: v, Line: c.Line})
	}
}

// PlugLine is the comment that says chain plays (or goes through) a
// plug-in.
func PlugLine(chain, name string, effect bool, preset string) string {
	verb := "plays"
	if effect {
		verb = "through"
	}
	s := "// " + chain + " " + verb + " " + name
	if preset != "" {
		s += " preset " + preset
	}
	return s
}

// A comment can also set a plug-in's control as the set runs:
//
//	// set "Surge XT" "Filter 1 Cutoff" 0.42
//
// The plug-in and the control are quoted, as their names have spaces.
var plugSetLine = regexp.MustCompile(`^\s*//\s*set\s+"([^"]+)"\s+"([^"]+)"\s+([-+]?[0-9]*\.?[0-9]+(?:[eE][-+]?[0-9]+)?)\s*$`)

// PlugSet is one control the code sets in such a comment.
type PlugSet struct {
	Plug, Control string
	Value         float64
	Line          int // from 1
}

// PlugCopies are the copies of a plug-in that group lines make, by the
// plug-in's name lowered: // c1 c2 c3 plays Kars has Kars#2 and Kars#3
// beside Kars, and a line that sets Kars sets them too.
func PlugCopies(code string) map[string][]string { return Parse(code).copies }

// PlugSets are the controls the code sets, in the order of their lines.
func PlugSets(code string) []PlugSet { return slices.Clone(Parse(code).PlugSets) }

// PlugSetLine is the comment that sets plug's control to v.
func PlugSetLine(plug, control string, v float64) string {
	return fmt.Sprintf("// set %q %q %s", plug, control, strconv.FormatFloat(v, 'g', 5, 64))
}
