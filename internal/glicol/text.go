// Package glicol reads Glicol code as text: which chains it has and where
// each one is. It runs nothing; Glicol's own parser, in the engine, decides
// what is right.
package glicol

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// A chain begins on a line that opens with its name and a colon:
// "bass: saw 55" or "~lfo: sin 2".
var chainStart = regexp.MustCompile(`^\s*(~?[a-z][a-z0-9_]*)\s*:`)

// Chain is one chain of the code.
type Chain struct {
	Name        string
	First, Last int // its lines, from 1
}

// Chains lists the chains in the order they are written. A chain runs to
// the line before the next one; blank lines and comments between two chains
// belong to neither.
func Chains(code string) []Chain { return slices.Clone(Parse(code).Chains) }

func (s *Set) readChains() {
	for i, line := range s.Lines {
		if m := chainStart.FindStringSubmatch(stripComment(line)); m != nil {
			s.Chains = append(s.Chains, Chain{Name: m[1], First: i + 1, Last: i + 1})
			continue
		}
		if len(s.Chains) > 0 && strings.TrimSpace(stripComment(line)) != "" {
			s.Chains[len(s.Chains)-1].Last = i + 1
		}
	}
	for _, c := range s.Chains {
		if !strings.HasPrefix(c.Name, "~") {
			s.Heard = append(s.Heard, c.Name)
		}
	}
}

// Heard is the names of the chains that reach the output: those whose
// names do not begin with ~.
func Heard(code string) []string { return slices.Clone(Parse(code).Heard) }

// HeardSet is Heard as a set.
func HeardSet(code string) map[string]bool {
	out := map[string]bool{}
	for _, n := range Parse(code).Heard {
		out[n] = true
	}
	return out
}

// BlockRange is the chain the cursor's line is in: its first and last
// lines, from 1.
func BlockRange(code string, cursorLine int) (first, last int, ok bool) {
	c, ok := Parse(code).ChainAt(cursorLine)
	return c.First, c.Last, ok
}

func stripComment(line string) string {
	if i := strings.Index(line, "//"); i >= 0 {
		return line[:i]
	}
	return line
}

// Glicol's language has no word for the tempo, so a set says it in a
// comment: "// bpm 140".
// timeLine is the time signature of the whole set: // time 3/4.
var timeLine = regexp.MustCompile(`^\s*//\s*time\s+([0-9]+)/([0-9]+)\s*$`)

func (s *Set) readTime() {
	s.Num, s.Den = 4, 4
	for _, c := range s.Said(KindTime) {
		num, _ := strconv.Atoi(c.m[1])
		den, _ := strconv.Atoi(c.m[2])
		if score.GoodTime(num, den) == nil {
			s.Num, s.Den = num, den
		}
	}
	s.Score.Num, s.Score.Den = s.Num, s.Den
	s.Song.Bar = s.Bar()
}

// Bar is how many beats (quarter notes) a bar of the set has.
func (s *Set) Bar() float64 { return score.BarBeats(s.Num, s.Den) }

// TimeOf is the time signature of code.
func TimeOf(code string) (num, den int) { s := Parse(code); return s.Num, s.Den }

// GlicolBPM is the tempo Glicol is given for code to play at bpm. Glicol
// knows bars of four beats alone, and times all it plays by them; in 3/4 it
// is given a tempo that makes its bar three beats long.
func GlicolBPM(code string, bpm float64) float64 { return bpm * 4 / Parse(code).Bar() }

func (s *Set) timeMistakes() []Mistake {
	var out []Mistake
	for i, c := range s.Said(KindTime) {
		num, _ := strconv.Atoi(c.m[1])
		den, _ := strconv.Atoi(c.m[2])
		if err := score.GoodTime(num, den); err != nil {
			out = append(out, Mistake{c.Line, "// " + c.Text + ": " + err.Error()})
		} else if i > 0 {
			out = append(out, Mistake{c.Line, "// " + c.Text + ": the set has its time signature already; the last is the one"})
		}
	}
	return out
}

var bpmLine = regexp.MustCompile(`^\s*//\s*bpm:?\s*([0-9]+(?:\.[0-9]+)?)\s*$`)

// The tempos a set can ask for.
const minBPM, maxBPM = 20, 999

// BPM is the tempo the code asks for in a "// bpm 140" comment, if it
// does.
func BPM(code string) (bpm float64, ok bool) {
	s := Parse(code)
	return s.Tempo, s.Tempo != 0
}

func (s *Set) readTempo() {
	if all := s.Said(KindBPM); len(all) > 0 {
		// the last one, as glicol.org's last setBPM is
		if v, ok := tempo(all[len(all)-1].m[1]); ok {
			s.Tempo = v
		}
	}
	s.FollowsLink = len(s.Said(KindBPMLink)) > 0
	for _, c := range s.Said(KindLinkBPM) {
		if v, ok := tempo(c.m[1]); ok {
			s.LinkTempo = v
			break
		}
	}
}

// tempo reads a tempo a set may ask for.
func tempo(w string) (float64, bool) {
	v, err := Number(w)
	return v, err == nil && v >= minBPM && v <= maxBPM
}

// A sample's name in code: sp \kick.
var sampleName = regexp.MustCompile(`\\([A-Za-z0-9_-]+)`)

// SampleUse is one sample the code names, and the first line it is on.
type SampleUse struct {
	Name string
	Line int
}

// Samples lists the samples the code names, each once, in the order they
// first appear. Comments are passed over.
func Samples(code string) []SampleUse { return slices.Clone(Parse(code).Samples) }

func (s *Set) readSamples() {
	seen := map[string]bool{}
	for i, line := range s.Lines {
		body := stripComment(line)
		for _, m := range sampleName.FindAllStringSubmatch(body, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				s.Samples = append(s.Samples, SampleUse{m[1], i + 1})
			}
		}
		if inputRef.MatchString(body) {
			s.Input = true
		}
	}
}

var inputRef = regexp.MustCompile(`~input\b`)

// UsesInput says whether code plays the audio input (~input), outside
// comments.
func UsesInput(code string) bool { return Parse(code).Input }
