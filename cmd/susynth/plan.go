package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"strings"

	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/kit/plan"
)

// planned is what plan -json prints.
type planned struct {
	File     string         `json:"file"`
	Ready    bool           `json:"ready"` // nothing is wrong or missing
	Bars     int            `json:"bars"`
	Seconds  float64        `json:"seconds"`
	Problems []plan.Problem `json:"problems"`
	Plan     *plan.Plan     `json:"plan"`
}

// planCmd reads the plan of a song and says what keeps it from being made;
// it makes nothing. plan format and plan words say how one is written.
func planCmd(args []string) int {
	fs := flag.NewFlagSet("plan", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "say it as JSON, for a program to read")
	fs.Parse(args)
	args = fs.Args()
	if len(args) > 0 && args[0] == "words" {
		fs.Parse(args[1:]) // -json after it is read too
		return planWords(strings.Join(fs.Args(), " "), *asJSON)
	}
	if len(args) == 1 && args[0] == "format" {
		fmt.Fprint(stdout, plan.Format)
		return 0
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: susynth plan [-json] song.plan | plan format | plan words [-json] [WORD]")
		return 2
	}
	text, err := paths.ReadSet(paths.Expand(args[0]))
	if err != nil {
		fmt.Fprintln(stderr, "susynth plan:", err)
		return 1
	}
	p, _, problems := readPlan(string(text))
	failed := plan.Failed(problems)
	code := 0
	if failed {
		code = 1
	}
	if *asJSON {
		if problems == nil {
			problems = []plan.Problem{}
		}
		return printJSON(planned{args[0], !failed, p.Bars(), p.Seconds(), problems, p}, code)
	}
	sayProblems(args[0], problems)
	if failed {
		return code
	}
	sec := int(p.Seconds() + 0.5)
	fmt.Fprintf(stdout, "ready: %s, %s, %d bars, %d:%02d\n", count(len(p.Sections), "section"), count(len(p.Parts), "part"), p.Bars(), sec/60, sec%60)
	if len(p.Guesses) > 0 {
		fmt.Fprintf(stdout, "guessed, not asked for (%d):\n", len(p.Guesses))
	}
	for _, g := range p.Guesses {
		fmt.Fprintf(stdout, "  line %-4d %s   (from: %s)\n", g.Line, g.Said, g.Why)
	}
	return code
}

func sayProblems(file string, problems []plan.Problem) {
	for _, pr := range problems {
		at := file
		if pr.Line > 0 {
			at = fmt.Sprintf("%s:%d", at, pr.Line)
		}
		fmt.Fprintf(stdout, "%s: %s: %s\n", at, pr.Kind, pr)
	}
}

func count(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

func printJSON(v any, code int) int {
	enc := json.NewEncoder(jsonOut)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintln(stderr, "susynth:", err)
		return 1
	}
	return code
}

func planWords(name string, asJSON bool) int {
	words := plan.Words("")
	if name != "" {
		if words = plan.Find(name); len(words) == 0 {
			fmt.Fprintf(stderr, "susynth plan words: %q is not in the dictionary\n", name)
			return 1
		}
	}
	if asJSON {
		return printJSON(map[string]any{"words": words, "settings": plan.Settings}, 0)
	}
	heads := map[string]string{"sound": "SOUNDS (a part has one)", "word": "WORDS for a sound, and exactly what each sets", "mood": "MOODS: what to go by when guessing", "style": "STYLES: what to go by when guessing"}
	last := ""
	for _, w := range words {
		if w.Kind != last && name == "" {
			fmt.Fprintf(stdout, "%s\n", heads[w.Kind])
		}
		last = w.Kind
		fmt.Fprintf(stdout, "  %-12s %s: %s\n", w.Name, w.Means, w.Like)
	}
	if name == "" || strings.HasPrefix(words[0].Means, "drum ") {
		own, others := ownDrums()
		var has []string
		for _, e := range own {
			has = append(has, e.Name+" ("+e.Desc+")")
		}
		fmt.Fprintln(stdout, "DRUMS: a drum word plays a sample of yours that has its name (808 kick: 808_kick.wav), or else")
		if title := language.Describe().Titled(); len(has) > 0 {
			fmt.Fprintf(stdout, "%s's own: %s. Any other word needs the sample\n", title, strings.Join(has, ", "))
		} else {
			fmt.Fprintf(stdout, "the language's own, and %s has none: each needs the sample\n", title)
		}
		if others != "" {
			fmt.Fprintln(stdout, "  community sounds: "+others)
		}
	}
	if name == "" {
		fmt.Fprintln(stdout, "SETTINGS, for any sound, always with their unit")
		for _, s := range plan.Settings {
			fmt.Fprintf(stdout, "  %-12s %s\n", s.Name, s.Does)
		}
	}
	return 0
}
