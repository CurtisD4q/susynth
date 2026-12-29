package live

import (
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/modules"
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

// lack is an effect a set asks for, on a line, that is not here.
type lack struct {
	line   int
	name   string
	module modules.Known // that brings it, where susynth knows of one
	known  bool
	broken bool // that module is added, and its effects are not here
}

// lacks are the effects a set asks for that no added module brings, by their
// lines, and why the effects of each added module that has none are not here.
func lacks(l lang.Reader, code string) (out []lack, broken []string) {
	set := songmodel.For(l, code)
	have := engine.EffectNames()
	if BrokenEffects != nil {
		broken = BrokenEffects()
	}
	add := func(line int, name string) {
		if slices.Contains(have, name) {
			return
		}
		k, known := modules.BringsEffect(name)
		if known && refuses(l, name) {
			return // to add the module would not help: the language says what is wrong
		}
		its := known && slices.ContainsFunc(broken, func(why string) bool { return strings.Contains(why, "the "+k.Name+" module") })
		// an effect that is not known, while an added module's effects are not
		// here: it may be one of that module's, and susynth cannot know
		// (a module's effects are named by its program, which did not start)
		if known || len(broken) > 0 {
			out = append(out, lack{line, name, k, known, its})
		}
	}
	for _, p := range set.Plugs {
		if f := strings.Fields(p.Name); p.Effect && len(f) > 0 {
			add(p.Line, f[0])
		}
	}
	for _, b := range set.Buses {
		if b.FX != "" {
			add(b.Line, b.FX)
		}
	}
	slices.SortStableFunc(out, func(a, b lack) int { return a.line - b.line })
	return out, broken
}

// refuses reports whether the language l does not take the effect called name, though
// the module that brings it be added: it has something of its own for it.
func refuses(l lang.Reader, name string) bool {
	if t, ok := lang.As[lang.EffectTaker](l); ok {
		got := t.TakesEffects([]string{name})
		return len(got) == 1 && !got[0].Taken
	}
	// one that is not asked so is given every effect susynth knows of, and gives
	// back those that it takes
	fx, ok := lang.As[lang.FXNamer](l)
	if !ok || songmodel.EffectNames == nil || !slices.Contains(songmodel.EffectNames(), name) {
		return false
	}
	names := fx.FXNames()
	return len(names) > 0 && !slices.Contains(names, name)
}

// OptionalEffects is the comment line, after the language's comment mark, by
// which a set says that it is to be played without the effects that are not
// here. A set made from a plan has it where one of its effects was not here
// (compose): the plan is made, and heard. Any other set is not played then.
const (
	OptionalEffects = optionalVerb + " " + optionalWord
	optionalVerb    = "effects:"
	optionalWord    = "optional"
)

func optional(l lang.Reader, code string) bool {
	mark := l.Describe().CommentMark
	for line := range strings.Lines(code) {
		if t, ok := strings.CutPrefix(strings.TrimSpace(line), mark); ok && mark != "" {
			// the space after the colon may be left out
			verb, rest, _ := strings.Cut(strings.TrimSpace(t), ":")
			if verb+":" == optionalVerb {
				if w := strings.Fields(rest); len(w) > 0 && w[0] == optionalWord {
					return true
				}
			}
		}
	}
	return false
}

// AsOptional is piece, a part of the set whole that the language wrote, with
// the line of OptionalEffects at its end where whole has it and piece lost it.
func AsOptional(l lang.Reader, whole, piece string) string {
	if !optional(l, whole) || optional(l, piece) {
		return piece
	}
	return strings.TrimRight(piece, "\n") + "\n" + l.Describe().CommentMark + " " + OptionalEffects + "\n"
}

// Without says which effects that are not here a set is played without, and which
// module has them, in one text: "" where it has them all, or is not to be
// played without them (Missing).
func Without(l lang.Reader, code string) string {
	if !optional(l, code) {
		return ""
	}
	return WouldLack(l, code)
}

// WouldLack is what Without says, whether or not the set may be played so.
func WouldLack(l lang.Reader, code string) string {
	all, _ := lacks(l, code)
	var whys []string
	names := map[string][]string{}
	for _, x := range all {
		why := "which may be effects of a module whose effects are not here"
		switch {
		case x.broken:
			why = "effects the " + x.module.Name + " module brings, and that module's effects are not here (susynth modules check " + x.module.Name + " says why)"
		case x.known:
			why = "effects the " + x.module.Name + " module brings, and that module is not added (susynth modules add; " + x.module.Source + ")"
		}
		if names[why] == nil {
			whys = append(whys, why)
		}
		if !slices.Contains(names[why], x.name) {
			names[why] = append(names[why], x.name)
		}
	}
	for i, why := range whys {
		whys[i] = strings.Join(names[why], ", ") + ": " + why
	}
	if len(whys) == 0 {
		return ""
	}
	return "the set plays without " + strings.Join(whys, "; and without ")
}

// Missing is what a set asks for that is not here: an effect that a module
// brings, where no module that has been added brings it. Each is a
// mistake on its line that says what was not found and what to add. A set
// with one is not played: it would not sound as it was written, unless it says
// itself that it may be (OptionalEffects; Without then says it). (A sample
// there is none of is not among them: a set plays without it, silent where
// it names it, and is told so as it is run.)
func Missing(l lang.Reader, code string) []lang.Mistake {
	if optional(l, code) {
		return nil
	}
	all, broken := lacks(l, code)
	var out []lang.Mistake
	unplaced := 0
	for _, x := range all {
		text := x.name + " is not found: it is an effect the " + x.module.Name + " module brings, and that module"
		switch {
		case x.broken:
			unplaced++
			text += "'s effects are not here (susynth modules check " + x.module.Name + " says why)"
		case x.known:
			text += " is not added (susynth modules add; " + x.module.Source + ")"
		default:
			unplaced++
			text = x.name + " is not found: it may be an effect of a module whose effects are not here"
		}
		out = append(out, lang.Mistake{Line: x.line, Text: text})
	}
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
		out = append([]lang.Mistake{{Text: "this susynth has no modules added, and effects come from modules: add " +
			strings.Join(each, " and ") + " with susynth modules add"}}, out...)
	}
	return out
}
