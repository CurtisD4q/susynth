package glicol

import (
	"strings"

	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// A chain's gain (// lead gain +6 dB) is read by internal/songmodel, the
// same for every language. On a chain of Glicol's own it is the same as a
// mul at its end; a mul cannot reach the sound of a plug-in or SFZ
// instrument the chain plays, which is what a gain is for. This file is
// Glicol's side: it hands over the comments, and keeps the names the rest
// of the program still asks this package for.

// GainLimit is the most a gain line can raise or lower a chain, in dB.
const GainLimit = songmodel.GainLimit

const howGain = "a gain reads // CHAIN gain DB, from -24 to +24 (// lead gain +6 dB): the chain's sound, an instrument's too, made louder or quieter"

// Gain is what a gain line says: its Part is the chain.
type Gain = songmodel.Gain

// inGlicol is how a mistake in a Glicol set is said.
var inGlicol = songmodel.Words{Mark: CommentMark, Part: "chain"}

// Gains are the gain lines of the code, the last for a chain holding,
// held within GainLimit.
func Gains(code string) []Gain {
	return Parse(code).Gains()
}

// Gains are the set's gain lines, the last for a chain holding.
func (s *Set) Gains() []Gain {
	return songmodel.Gains(commentLines(s.Said(KindGain)))
}

// gainMistakes are what is wrong with the gain lines: one for a chain the
// set does not have (a ~chain may be made by the program, and is let be),
// and one past the limit (it plays at the limit).
func (s *Set) gainMistakes() []Mistake {
	has := func(name string) bool { return s.has(name) || strings.HasPrefix(name, "~") }
	var out []Mistake
	for _, m := range songmodel.GainMistakes(commentLines(s.Said(KindGain)), inGlicol, has) {
		out = append(out, Mistake{m.Line, m.Text})
	}
	return out
}
