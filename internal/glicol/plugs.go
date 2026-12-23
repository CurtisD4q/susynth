package glicol

import (
	"slices"

	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Glicol's language has no word for a plug-in, so a set says it in a
// comment, as it says its tempo (songmodel reads the lines):
//
//	// lead plays Surge XT
//	// lead through Dragonfly Room Reverb
//	// set "Surge XT" "Filter 1 Cutoff" 0.42

// PlugUse is one plug-in a set names in such a comment.
type PlugUse = songmodel.PlugUse

// PlugSet is one control the code sets in a comment.
type PlugSet = songmodel.PlugSet

// proseMistakes say the lines left out as prose, so that check shows them:
// the line may have been meant.
func (s *Set) proseMistakes() []Mistake {
	var out []Mistake
	for _, m := range songmodel.ProseMistakes(s.prose, inGlicol) {
		out = append(out, Mistake{m.Line, m.Text})
	}
	return out
}

// Plugs are the plug-ins the code names, in the order of their lines.
func Plugs(code string) []PlugUse { return slices.Clone(Parse(code).Plugs) }

func (s *Set) readPlugs() {
	s.Plugs, s.prose, s.copies = songmodel.Plugs(s.saidOf(KindPlug), IsFX)
	s.PlugSets = songmodel.PlugSets(s.saidOf(KindPlugSet))
}

// PlugLine is the comment that says chain plays (or goes through) a
// plug-in.
func PlugLine(chain, name string, effect bool, preset string) string {
	return CommentMark + " " + songmodel.PlugSays(chain, name, effect, preset)
}

// PlugCopies are the copies of a plug-in that group lines make, by the
// plug-in's name lowered: // c1 c2 c3 plays Kars has Kars#2 and Kars#3
// beside Kars, and a line that sets Kars sets them too.
func PlugCopies(code string) map[string][]string { return Parse(code).copies }

// PlugSets are the controls the code sets, in the order of their lines.
func PlugSets(code string) []PlugSet { return slices.Clone(Parse(code).PlugSets) }

// PlugSetLine is the comment that sets plug's control to v.
func PlugSetLine(plug, control string, v float64) string {
	return CommentMark + " " + songmodel.PlugSetSays(plug, control, v)
}
