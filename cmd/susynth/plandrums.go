package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/plan"
)

// ownDrums are the drums the sets' language has of its own for the words of
// a plan, and where it says others are; none in a language that has none.
func ownDrums() ([]lang.Entry, string) {
	if d, ok := lang.As[lang.PlanDrummer](language); ok {
		return d.PlanDrums()
	}
	return nil, ""
}

// drumSample is the sample here that has a drum word for its name, "" for none.
func drumSample(word string) string {
	for _, name := range plan.SampleNames(word) {
		if files, builtin := synth.SampleFiles(name); len(files) > 0 || builtin {
			return name
		}
	}
	return ""
}

// readPlan is plan.Read, and what the plan's drums come to here: made is the
// text to make a set from, with each drum word there is a sample for said as
// that sample, and problems has the words there is nothing for.
func readPlan(text string) (p *plan.Plan, made string, problems []plan.Problem) {
	p, problems = plan.Read(text)
	made = text
	uses := p.DrumsUsed()
	if len(uses) == 0 {
		return p, made, problems
	}
	loadSamples()
	own, others := ownDrums()
	for _, u := range uses {
		if s := drumSample(u.Word); s != "" {
			made = plan.WithSample(made, u, s)
			problems = append(problems, plan.Problem{Line: u.Line, Kind: "note", What: fmt.Sprintf("part %s plays your sample %s, which has the word's name", u.Part, s), Part: u.Part})
			continue
		}
		if slices.ContainsFunc(own, func(e lang.Entry) bool { return e.Name == u.Word }) {
			continue
		}
		problems = append(problems, noDrum(u, own, others))
	}
	return p, made, problems
}

func noDrum(u plan.DrumUse, own []lang.Entry, others string) plan.Problem {
	title := language.Describe().Titled()
	fix := ""
	if len(own) > 0 {
		var has []string
		for _, e := range own {
			has = append(has, e.Name)
		}
		fix = "say one of " + title + "'s own (" + strings.Join(has, ", ") + "); or "
	}
	fix += fmt.Sprintf("put a sound of yours in the samples folder, and say sample and its name, or name the file %s.wav and leave this line as it is", plan.SampleNames(u.Word)[0])
	if others != "" {
		fix += "; or add the community sounds: " + others
	}
	return plan.Problem{Line: u.Line, Kind: "error", Part: u.Part, Fix: fix,
		What: fmt.Sprintf("part %s sounds %s, and %s has no %s of its own, and no sample here has that name", u.Part, u.Word, title, u.Word)}
}

// soundWords are the plan's words for a sound that make one here.
func soundWords() []plan.Word {
	loadSamples()
	own, _ := ownDrums()
	return slices.DeleteFunc(plan.Words("sound"), func(w plan.Word) bool {
		word, isDrum := strings.CutPrefix(w.Means, "drum ")
		return isDrum && drumSample(word) == "" && !slices.ContainsFunc(own, func(e lang.Entry) bool { return e.Name == word })
	})
}
