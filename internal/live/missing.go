package live

import (
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Missing is what a set asks for that is not here: an effect or a sample
// that a module brings, where no module that has been added brings it. Each is a
// mistake on its line that says what was not found and what to add. A set
// with one is not played: it would not sound as it was written.
func Missing(code string) []lang.Mistake {
	set := songOf(code)
	have := engine.EffectNames()
	var out []lang.Mistake
	lack := func(line int, name string) {
		k, known := modules.BringsEffect(name)
		if !known || slices.Contains(have, name) {
			return
		}
		out = append(out, lang.Mistake{Line: line, Text: name + " is not found: it is an effect the " + k.Name +
			" module brings, and that module is not added (susynth modules add; " + k.Source + ")"})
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
	return out
}
