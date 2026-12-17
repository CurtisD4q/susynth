package glicol

import (
	"regexp"
	"strings"
)

// A set says how Glicol's engine should play it in a comment:
//
//	// glicol: fixed
//
// "fixed" has hpf and lpf filter as Glicol's fix of December 2026 has them.
// Without it they filter as every release up to 0.13.5 does (hpf lets the
// bass through, and louder), which is how code written before then was
// heard.
var engineLine = regexp.MustCompile(`(?m)^[ \t]*//[ \t]*glicol:[ \t]*(.*?)[ \t]*$`)

// FixedFilters reports whether the code asks for Glicol's fixed filters.
func FixedFilters(code string) bool {
	for _, m := range engineLine.FindAllStringSubmatch(code, -1) {
		if strings.EqualFold(m[1], "fixed") {
			return true
		}
	}
	return false
}

// engineMistakes are the "// glicol: ..." lines that ask for what there
// is not.
func engineMistakes(code string) []Mistake {
	var out []Mistake
	for i, l := range strings.Split(code, "\n") {
		if m := engineLine.FindStringSubmatch(l); m != nil && !strings.EqualFold(m[1], "fixed") {
			out = append(out, Mistake{i + 1, "// glicol: " + m[1] + " is not known: // glicol: fixed has hpf and lpf filter as Glicol has fixed them"})
		}
	}
	return out
}
