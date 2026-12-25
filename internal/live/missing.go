package live

import (
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// NoModules, where the program sets it, reports whether no module at all
// has been added: a set that lacks something is then told so first.
var NoModules func() bool

// EffectNotes, where the program sets it, gives what has been said of the
// modules it plays with since it was last asked: a helper that stopped, one
// that was started again, a module that was replaced while it is used. The sequencer passes each on as a warning.
var EffectNotes func() []string

// BrokenEffects, where the program sets it, gives why each added effects
// module whose effects are not here has none (its program would not
// start, or is not the one it names).
var BrokenEffects func() []string

// Missing is what a set asks for that is not here: an effect or a sample
// that a module brings, where no module that has been added brings it. Each is a
// mistake on its line that says what was not found and what to add. A set
// with one is not played: it would not sound as it was written.
func Missing(l lang.Reader, code string) []lang.Mistake {
	set := songmodel.For(l, code)
	have := engine.EffectNames()
	var out []lang.Mistake
	var broken []string
	if BrokenEffects != nil {
		broken = BrokenEffects()
	}
	// an effect that is not here, while an added module's effects are not
	// here either: it may be one of that module's, and susynth cannot know
	// (a module's effects are named by its program, which did not start)
	unplaced := 0
	lack := func(line int, name string) {
		if slices.Contains(have, name) {
			return
		}
		k, known := modules.BringsEffect(name)
		switch {
		case known && slices.ContainsFunc(broken, func(why string) bool { return strings.Contains(why, "the "+k.Name+" module") }):
			unplaced++
			out = append(out, lang.Mistake{Line: line, Text: name + " is not found: it is an effect the " + k.Name +
				" module brings, and that module's effects are not here (susynth modules check " + k.Name + " says why)"})
		case known:
			out = append(out, lang.Mistake{Line: line, Text: name + " is not found: it is an effect the " + k.Name +
				" module brings, and that module is not added (susynth modules add; " + k.Source + ")"})
		case len(broken) > 0:
			unplaced++
			out = append(out, lang.Mistake{Line: line, Text: name + " is not found: it may be an effect of a module whose effects are not here"})
		}
	}
	for _, p := range set.Plugs {
		if f := strings.Fields(p.Name); p.Effect && len(f) > 0 {
			lack(p.Line, f[0])
		}
	}
	for _, b := range set.Buses {
		if b.FX != "" {
			lack(b.Line, b.FX)
		}
	}
	// a sample a module brings, where neither it nor a bank of the
	// person's own of that name is here
	for _, name := range set.SampleNames {
		k, known := modules.BringsSample(name)
		if !known || synth.IsBuiltinSample(name) {
			continue
		}
		if _, has := synth.SampleSeconds(name); has { // a bank of their own by that name
			continue
		}
		out = append(out, lang.Mistake{Text: `\` + name + " is not found: it is a sample the " + k.Name +
			" module brings, and that module is not added (susynth modules add; " + k.Source + ")"})
	}
	slices.SortStableFunc(out, func(a, b lang.Mistake) int { return a.Line - b.Line })
	// why those modules' effects are not here is said once, before the lines
	if unplaced > 0 {
		var first []lang.Mistake
		for _, why := range broken {
			first = append(first, lang.Mistake{Text: why + ". Mend that module, or take it away with susynth modules remove"})
		}
		out = append(first, out...)
	}
	// with no module added at all, that is said once, before the lines:
	// it is the whole of what is wrong
	if len(out) > 0 && NoModules != nil && NoModules() {
		var each []string
		for _, k := range modules.KnownModules() {
			each = append(each, k.Name+" ("+k.Brings()+": "+k.Source+")")
		}
		out = append([]lang.Mistake{{Text: "this susynth has no modules added, and effects and samples come from modules: add " +
			strings.Join(each, " and ") + " with susynth modules add"}}, out...)
	}
	return out
}
