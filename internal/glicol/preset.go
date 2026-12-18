package glicol

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// aboutChain is a comment that says something of a chain: its first word
// is the chain's name (// lead plays…, // lead vel…, // lead sends…).
var aboutChain = regexp.MustCompile(`^(\s*//\s*)(~?[A-Za-z][A-Za-z0-9_]*)(\s.*)$`)

// Lift is the chain called name as code of its own, to keep as a preset:
// its lines and those of the chains it uses, in the order of the set, each
// under the comments directly above it that are about it (what plays it,
// its levels and lengths). It is not ok when the set has no such chain.
func Lift(code, name string) (string, bool) {
	s := Parse(code)
	if !s.has(name) {
		return "", false
	}
	want := append(s.Uses(name), name)
	var out []string
	for _, c := range s.Chains {
		if !slices.Contains(want, c.Name) {
			continue
		}
		for _, n := range s.ChainComments(c.Name) {
			if m := aboutChain.FindStringSubmatch(s.Lines[n-1]); m != nil && m[2] == c.Name {
				out = append(out, strings.TrimSpace(s.Lines[n-1]))
			}
		}
		for _, l := range s.Lines[c.First-1 : c.Last] {
			if strings.TrimSpace(l) != "" {
				out = append(out, strings.TrimRight(l, " \t"))
			}
		}
	}
	return strings.Join(out, "\n"), true
}

// FitIn is a preset's code as it goes into the set into: a chain of the
// preset whose name the set has already is given a free one (FreeName),
// in its own line, in every ~reference to it and in the comments about it,
// so that neither takes the other's place. A chain of one letter, which a
// seq may name, is given another letter.
func FitIn(preset, into string) string {
	set, p := Parse(into), Parse(preset)
	taken := map[string]bool{}
	for _, c := range set.Chains {
		taken[strings.TrimPrefix(c.Name, "~")] = true
	}
	mine := map[string]bool{}
	for _, c := range p.Chains {
		mine[strings.TrimPrefix(c.Name, "~")] = true
	}
	to := map[string]string{} // a name without its ~: the name it is given
	free := func(n string) bool {
		if taken[n] || mine[n] {
			return false
		}
		for _, t := range to {
			if t == n {
				return false
			}
		}
		return true
	}
	for _, c := range p.Chains {
		n := strings.TrimPrefix(c.Name, "~")
		if !taken[n] {
			continue
		}
		if _, done := to[n]; done {
			continue
		}
		if len(n) == 1 {
			for l := 'a'; l <= 'z'; l++ {
				if free(string(l)) {
					to[n] = string(l)
					break
				}
			}
			continue
		}
		for i := 2; ; i++ {
			if cand := n + "_" + strconv.Itoa(i); free(cand) {
				to[n] = cand
				break
			}
		}
	}
	if len(to) == 0 {
		return preset
	}
	rename := func(name string) string {
		n, ref := strings.CutPrefix(name, "~")
		t, ok := to[n]
		if !ok {
			return name
		}
		if ref {
			return "~" + t
		}
		return t
	}
	lines := strings.Split(preset, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			if m := aboutChain.FindStringSubmatch(line); m != nil {
				line = m[1] + rename(m[2]) + m[3]
			}
			lines[i] = renameKey(line, to2bool(to), rename)
			continue
		}
		body, comment := line, ""
		if j := strings.Index(line, "//"); j >= 0 {
			body, comment = line[:j], line[j:]
		}
		if m := chainStart.FindStringSubmatchIndex(body); m != nil {
			body = body[:m[2]] + rename(body[m[2]:m[3]]) + body[m[3]:]
		}
		lines[i] = refName.ReplaceAllStringFunc(body, rename) + comment
	}
	return strings.Join(lines, "\n")
}

func to2bool(m map[string]string) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}
