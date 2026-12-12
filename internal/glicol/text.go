// Package glicol reads Glicol code as text: which chains it has and where
// each one is. It runs nothing; Glicol's own parser, in the engine, decides
// what is right.
package glicol

import (
	"regexp"
	"strconv"
	"strings"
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
func Chains(code string) []Chain {
	var out []Chain
	lines := strings.Split(code, "\n")
	for i, line := range lines {
		if m := chainStart.FindStringSubmatch(stripComment(line)); m != nil {
			out = append(out, Chain{Name: m[1], First: i + 1, Last: i + 1})
			continue
		}
		if len(out) > 0 && strings.TrimSpace(stripComment(line)) != "" {
			out[len(out)-1].Last = i + 1
		}
	}
	return out
}

// Heard is the names of the chains that reach the output: those whose
// names do not begin with ~.
func Heard(code string) []string {
	var out []string
	for _, c := range Chains(code) {
		if !strings.HasPrefix(c.Name, "~") {
			out = append(out, c.Name)
		}
	}
	return out
}

// HeardSet is Heard as a set.
func HeardSet(code string) map[string]bool {
	out := map[string]bool{}
	for _, n := range Heard(code) {
		out[n] = true
	}
	return out
}

// BlockRange is the chain the cursor's line is in: its first and last
// lines, from 1.
func BlockRange(code string, cursorLine int) (first, last int, ok bool) {
	for _, c := range Chains(code) {
		if cursorLine >= c.First && cursorLine <= c.Last {
			return c.First, c.Last, true
		}
	}
	return 0, 0, false
}

func stripComment(line string) string {
	if i := strings.Index(line, "//"); i >= 0 {
		return line[:i]
	}
	return line
}

// Glicol's language has no word for the tempo, so a set says it in a
// comment: "// bpm 140".
var bpmLine = regexp.MustCompile(`(?m)^\s*//\s*bpm:?\s*([0-9]+(?:\.[0-9]+)?)\s*$`)

// BPM is the tempo the code asks for in a "// bpm 140" comment, if it
// does.
func BPM(code string) (bpm float64, ok bool) {
	m := bpmLine.FindStringSubmatch(code)
	if m == nil {
		return 0, false
	}
	bpm, err := strconv.ParseFloat(m[1], 64)
	if err != nil || bpm < 20 || bpm > 999 {
		return 0, false
	}
	return bpm, true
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
func Samples(code string) []SampleUse {
	var out []SampleUse
	seen := map[string]bool{}
	for i, line := range strings.Split(code, "\n") {
		for _, m := range sampleName.FindAllStringSubmatch(stripComment(line), -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, SampleUse{m[1], i + 1})
			}
		}
	}
	return out
}

var speedNode = regexp.MustCompile(`(^|>>|:)\s*speed\s`)

// TempoClash says that code sets a tempo other than glicol.org's 120 and
// also has a speed node: a speed worked out for 120 would then be applied
// twice over.
func TempoClash(code string, bpm float64) bool {
	if bpm == 120 {
		return false
	}
	for _, line := range strings.Split(code, "\n") {
		if speedNode.MatchString(stripComment(line)) {
			return true
		}
	}
	return false
}
