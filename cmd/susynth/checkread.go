package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/paths"
)

// checkRead checks a set in a language that susynth reads and does not
// play: what its reader says is wrong in it, and no more. The set's
// language is in hand (speak); why is why it could not be.
func checkRead(set string, why error) checkedSet {
	c := checkedSet{File: set, Problems: []checkProblem{}}
	var b []byte
	if why == nil {
		b, why = paths.ReadSet(paths.Expand(set))
	}
	if why != nil {
		c.Problems = append(c.Problems, checkProblem{0, "error", notNamed(set, why)})
		return c
	}
	code := string(b)
	add := func(line int, kind, text string) {
		c.Problems = append(c.Problems, checkProblem{line, kind, text})
	}
	for _, m := range mistakesOf(code) {
		add(m.Line, "error", m.Text)
	}
	for _, m := range hintsOf(code) {
		add(m.Line, "note", m.Text)
	}
	for _, m := range aimlessOf(code) {
		add(m.Line, "warning", m.Text)
	}
	c.OK = !slices.ContainsFunc(c.Problems, func(p checkProblem) bool { return p.Kind == "error" })
	if c.OK {
		c.Chains = songOf(code).HeardParts()
	}
	return c
}

// notNamed is why a set is not read, for who is told of which set it is said already.
func notNamed(set string, why error) string {
	name, text := filepath.Base(set), why.Error()
	if rest, ok := strings.CutPrefix(text, name+": "); ok {
		return rest
	}
	if rest, ok := strings.CutPrefix(text, name+" is a "); ok {
		return "it is a " + rest
	}
	return text
}

// sayRead says what checkRead found; many: other sets are checked too.
func sayRead(c checkedSet, many bool) {
	for _, p := range c.Problems {
		at, kind := c.File, p.Kind+": "
		if p.Line > 0 {
			at = fmt.Sprintf("%s:%d", c.File, p.Line)
		}
		if p.Kind == "error" {
			kind = ""
		}
		fmt.Fprintf(stderr, "%s: %s%s\n", at, kind, p.Text)
	}
	if !c.OK {
		return
	}
	said := fmt.Sprintf(inWords("%d {part}(s) read in {Lang}, which this susynth does not play\n"), len(c.Chains))
	if many {
		fmt.Fprintf(stdout, "%s: ok, %s", c.File, said)
	} else {
		fmt.Fprintf(stdout, "ok: %s", said)
	}
}
