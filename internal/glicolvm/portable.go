package glicolvm

import (
	"regexp"
	"strconv"
	"strings"
)

// Glicol 0.13.5 fails outright on pan with a number (pan 0.5) and takes it
// from a chain (pan ~p, with ~p: sig 0.5). The number is how code on
// glicol.org writes it, so it is turned into the chain Glicol takes.
//
// pan must be the node (at the start, or after a space, a colon or >>, so
// not ~pan or \pan), and the number must be whole: followed by a space, >>
// or the end, so pan 1e3 is left for Glicol to refuse as it is.
var panNumber = regexp.MustCompile(`(^|[\s:>])pan(\s+)([-+]?(?:[0-9]+\.?[0-9]*|\.[0-9]+))(\s|>|$)`)

// portable gives code as the engine is to have it: pan with a number
// becomes pan with a chain of its own, put after the last line, so every
// line stays where it was and so do the chains that are heard. Code with no
// such pan comes back as it is.
func portable(code string) string {
	if !strings.Contains(code, "pan") {
		return code
	}
	lines := strings.Split(code, "\n")
	var refs []string // the number of each chain made, in order
	made := map[string]string{}
	for i, line := range lines {
		body, comment := line, ""
		if at := strings.Index(line, "//"); at >= 0 {
			body, comment = line[:at], line[at:]
		}
		body = panNumber.ReplaceAllStringFunc(body, func(m string) string {
			sub := panNumber.FindStringSubmatch(m)
			name, ok := made[sub[3]]
			if !ok {
				name = freeName(code, len(refs)+1)
				made[sub[3]] = name
				refs = append(refs, sub[3])
			}
			return sub[1] + "pan" + sub[2] + "~" + name + sub[4]
		})
		lines[i] = body + comment
	}
	if len(refs) == 0 {
		return code
	}
	var b strings.Builder
	b.WriteString(strings.Join(lines, "\n"))
	if !strings.HasSuffix(code, "\n") {
		b.WriteByte('\n')
	}
	for _, v := range refs {
		b.WriteString("~" + made[v] + ": sig " + v + "\n")
	}
	return b.String()
}

// freeName is a chain name for the nth made chain that the code does not
// already use.
func freeName(code string, n int) string {
	for k := 0; ; k++ {
		name := "zpan" + strconv.Itoa(n)
		if k > 0 {
			name += "x" + strconv.Itoa(k)
		}
		if !strings.Contains(code, name) {
			return name
		}
	}
}
