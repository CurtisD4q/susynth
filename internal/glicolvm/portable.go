package glicolvm

import (
	"regexp"
	"strconv"
	"strings"
)

// Glicol 0.13.5 fails outright on pan with a number (pan 0.5) and takes it
// from a chain (pan ~p, with ~p: sig 0.5). The number is how code on
// glicol.org writes it, so it is turned into the chain Glicol takes.
var panNumber = regexp.MustCompile(`\bpan(\s+)([-+]?(?:[0-9]+\.?[0-9]*|\.[0-9]+))`)

// Portable gives code as the engine is to have it: pan with a number
// becomes pan with a chain of its own, put after the last line, so every
// line stays where it was and so do the chains that are heard. Code with no
// such pan comes back as it is.
func Portable(code string) string {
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
			name, ok := made[sub[2]]
			if !ok {
				name = freeName(code, len(refs)+1)
				made[sub[2]] = name
				refs = append(refs, sub[2])
			}
			return "pan" + sub[1] + "~" + name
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
