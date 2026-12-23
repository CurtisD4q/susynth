package glicol

import (
	"slices"

	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// A comment can have a plug-in's control move by itself, in time with the
// set (songmodel reads the line):
//
//	// lfo "Surge XT" "A Filter 1 Cutoff" sine 4 beats depth 0.3

// LFOShapes are the shapes an lfo line can name.
var LFOShapes = songmodel.LFOShapes

// LFO is one such comment.
type LFO = songmodel.LFO

// LFOs are the controls the code has move by themselves, in the order of
// their lines; of two lines for one control, the later.
func LFOs(code string) []LFO { return slices.Clone(Parse(code).LFOs) }

func (s *Set) readLFOs() { s.LFOs = songmodel.LFOs(s.saidOf(KindLFO)) }

// lfoMistakes say the lfo lines that are not read, and why.
func (s *Set) lfoMistakes() []Mistake {
	var out []Mistake
	for _, m := range songmodel.LFOMistakes(s.saidOf(KindLFO), commentLines(s.words), inGlicol) {
		out = append(out, Mistake{m.Line, m.Text})
	}
	return out
}

// LFOLine is the comment that has plug's control move so.
func LFOLine(l LFO) string { return CommentMark + " " + l.Says() }
