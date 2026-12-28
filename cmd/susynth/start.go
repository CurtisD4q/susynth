package main

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/hear"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/roll"
	"github.com/CurtisD4q/susynth/kit/plan"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

//go:embed start.txt
var startText string

// startCmd is what an agent needs to begin one song, and no more: how to
// work, how a plan is written, what tends to work in its style, and what
// the idea's own words mean.
func startCmd(args []string) int {
	idea := strings.Join(args, " ")
	if strings.TrimSpace(idea) == "" {
		fmt.Fprintln(stderr, `usage: susynth start "a dark drill song with a glassy lead"`)
		return 2
	}
	fmt.Fprint(stdout, startText, "\n")
	fmt.Fprintln(stdout, agentsPart("2. WHAT IS THE USER'S"))
	format := plan.Format
	if i := strings.Index(format, "THE SONG "); i > 0 { // its rules are those just said
		format = format[i:]
	}
	fmt.Fprintln(stdout, "HOW A PLAN IS WRITTEN\n"+strings.TrimSpace(format)+"\n")
	style := roll.StyleIn(idea)
	if t := styleAdvice(style); t != "" {
		fmt.Fprintln(stdout, "WHERE MOST SONGS OF ITS STYLE ARE. Take what serves the idea, and break one on purpose.")
		fmt.Fprintln(stdout, t)
	} else {
		var all []string
		for _, w := range plan.Words("style") {
			all = append(all, w.Name)
		}
		fmt.Fprintln(stdout, "The idea names no style there is advice for ("+strings.Join(all, ", ")+"): say what its drums do,\nwhat carries the tune and what its listeners wait for, and go by that.")
	}
	var said []string
	low := " " + strings.Join(regexp.MustCompile(`[a-z0-9-]+`).FindAllString(strings.ToLower(idea), -1), " ") + " "
	for _, w := range plan.Words("") {
		if w.Kind != "style" && !strings.HasPrefix(w.Means, "drum ") && strings.Contains(low, " "+w.Name+" ") {
			said = append(said, fmt.Sprintf("  %-10s %s, %s", w.Name, w.Kind, w.Means))
		}
	}
	if len(said) > 0 {
		fmt.Fprintln(stdout, "\nWORDS IN THE IDEA THAT MEAN SOMETHING EXACT HERE\n"+strings.Join(said, "\n"))
	}
	for _, k := range []struct{ kind, head string }{{"sound", "SOUNDS"}, {"word", "WORDS for a sound (words says what each sets)"}} {
		var all []string
		words := plan.Words(k.kind)
		if k.kind == "sound" {
			words = soundWords()
		}
		for _, w := range words {
			all = append(all, w.Name)
		}
		fmt.Fprintln(stdout, "\n"+k.head+": "+strings.Join(all, ", "))
	}
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, agentsPart("4. WHAT TRIPS"))
	fmt.Fprint(stdout, agentsPart("6. WHAT MAKES"))
	return 0
}

// agentsPart is a numbered part of the guide for agents, without its number.
func agentsPart(head string) string {
	i := strings.Index(agentsText, head)
	if i < 0 {
		return ""
	}
	t := agentsText[i+3:]
	if j := regexp.MustCompile(`\n\n\d\. `).FindStringIndex(t); j != nil {
		t = t[:j[0]+1]
	}
	return t
}

// styleAdvice is what the guide says of a style.
func styleAdvice(style string) string {
	if style == "" {
		return ""
	}
	return strings.TrimRight(regexp.MustCompile(`(?m)^  `+regexp.QuoteMeta(style)+` .*\n(?:             .*\n)*`).FindString(agentsText), "\n")
}

// statusCmd is where a song is: for an agent that has lost its place, or
// one that takes over.
func statusCmd(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: susynth status song.plan")
		return 2
	}
	in := args[0]
	stem := strings.TrimSuffix(in, filepath.Ext(in))
	in = stem + ".plan"
	text, err := paths.ReadSet(paths.Expand(in))
	if err != nil {
		fmt.Fprintln(stderr, "susynth status:", err)
		return 1
	}
	p, _, problems := readPlan(string(text))
	if p.Idea != "" {
		fmt.Fprintln(stdout, "idea:", p.Idea)
	}
	at := []string{fmt.Sprintf("%g bpm", p.BPM), p.Key}
	if p.Style != "" {
		at = append([]string{p.Style}, at...)
	}
	if p.Song > 0 {
		at = append(at, fmt.Sprintf("rolled as song %d", p.Song))
	} else {
		at = append(at, "not rolled")
	}
	sec := int(p.Seconds() + .5)
	fmt.Fprintf(stdout, "%s, %d:%02d\n", strings.Join(at, ", "), sec/60, sec%60)

	code := ""
	if b, err := paths.ReadSet(paths.Expand(stem + ending())); err == nil {
		loadSamples()
		code = string(b)
	}
	set := songOf(code)
	has := func(part, section string) bool {
		return slices.ContainsFunc(set.HeardParts(), func(c string) bool { return c == part || section != "" && c == part+"_"+section })
	}
	order := p.Order
	if len(order) == 0 {
		for _, s := range p.Sections {
			order = append(order, s.Name)
		}
	}
	fmt.Fprintln(stdout, "order:", strings.Join(order, " "))
	waits := map[string]bool{}
	for _, s := range p.Sections {
		var who []string
		for _, n := range s.Parts {
			if !has(n, s.Name) {
				n = "(" + n + ")"
				waits[strings.Trim(n, "()")] = true
			}
			who = append(who, n)
		}
		fmt.Fprintf(stdout, "  %-10s %3d bars  %-22s %s\n", s.Name, s.Bars, strings.Join(s.Chords, " "), strings.Join(who, " "))
	}
	var left []string
	for _, o := range p.Parts {
		if waits[o.Name] {
			left = append(left, o.Name)
		}
	}
	if len(left) > 0 {
		fmt.Fprintln(stdout, "not in the set yet, in brackets:", strings.Join(left, " "))
	} else {
		fmt.Fprintln(stdout, "every part is in the set")
	}
	n := 0
	for _, x := range problems { // of the parts that are written, and of the song
		if x.Kind == "error" && !waits[x.Part] {
			if n++; n <= 5 {
				fmt.Fprintf(stdout, "%s:%d: %s\n", in, x.Line, x)
			}
		}
	}
	for i, m := range mistakesOf(code) {
		if i < 5 && code != "" {
			fmt.Fprintf(stdout, inWords("%s{.ext}:%d: %s\n"), stem, m.Line, m.Text)
		}
	}
	if code == "" {
		return 0
	}
	was := lastHeard(memoryOf(stem+ending(), ""))
	switch {
	case was == nil:
		fmt.Fprintln(stdout, "it has not been heard yet")
	default:
		if changed := changedSince(was, set); len(changed) > 0 {
			fmt.Fprintln(stdout, "changed since it was heard:", strings.Join(changed, " "))
		}
		if len(was.Said) == 0 {
			fmt.Fprintln(stdout, "when last heard there was nothing to know")
		} else {
			fmt.Fprintln(stdout, "when last heard:")
		}
		for i, t := range was.Said {
			if i == 5 {
				fmt.Fprintf(stdout, "  and %d more\n", len(was.Said)-5)
				break
			}
			fmt.Fprintln(stdout, "  "+t)
		}
	}
	return 0
}

// changedSince are the parts that are not as they were when last heard.
func changedSince(was *hear.Memory, set *songmodel.Set) []string {
	var out []string
	for _, n := range set.HeardParts() {
		if t, ok := was.Parts[n]; !ok || t != aboutChain(set, n) {
			out = append(out, n)
		}
	}
	return out
}
