package glicol

import (
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Samples can come from the room and be fitted to the tempo, by comments
// (// record \take 4 beats, // fit \guitar 4 beats). internal/songmodel
// reads them, the same for every language; this file hands Glicol's
// comments over, keeps the names the program still asks this package for,
// and has what is Glicol's own: a sample renamed in the code Glicol is
// given, and what is wrong with a chain's slices.

// Take is a recording a set asks for: its From is the chain bounced.
type Take = songmodel.Take

// Fit is a sample a set fits to a number of beats, or to a grid.
type Fit = score.Fit

// Takes are the recordings code asks for.
func Takes(code string) []Take { return slices.Clone(Parse(code).Takes) }

func (s *Set) readTakes() {
	s.Takes = songmodel.Takes(s.saidOf(KindRecord))
	s.Fits, s.badFits = songmodel.Fits(s.saidOf(KindFit))
}

// Fits are the samples code fits to the tempo.
func Fits(code string) []Fit { return slices.Clone(Parse(code).Fits) }

// RenameSamples gives code with each sample of names (\take) called as
// names says (\take__r2), for Glicol: a sample changed under the same
// name would not reach the sp already playing it.
func RenameSamples(code string, names map[string]string) string {
	if len(names) == 0 {
		return code
	}
	lines := strings.Split(code, "\n")
	for i, line := range lines {
		body, comment := line, ""
		if j := strings.Index(line, "//"); j >= 0 {
			body, comment = line[:j], line[j:]
		}
		body = sampleName.ReplaceAllStringFunc(body, func(w string) string {
			if to, ok := names[w[1:]]; ok {
				return `\` + to
			}
			return w
		})
		lines[i] = body + comment
	}
	return strings.Join(lines, "\n")
}

func (s *Set) takeMistakes() []Mistake {
	var out []Mistake
	missing := func(chain string) string {
		if s.Hears(chain) {
			return ""
		}
		return chainMissing(chain)
	}
	for _, m := range songmodel.TakeMistakes(s.Takes, s.Fits, s.badFits, inGlicol, missing) {
		out = append(out, Mistake{m.Line, m.Text})
	}
	for _, u := range s.Plugs {
		if u.Slices != nil && (u.Slices.N > score.MaxSlices || u.Slices.N == 0 && u.Name[0] == '0') {
			out = append(out, Mistake{u.Line, u.Chain + " plays " + u.Name + ": up to " + strconv.Itoa(score.MaxSlices) + " slices, or slices of \\" + u.Slices.Of + " for one at each hit"})
		}
	}
	return out
}
