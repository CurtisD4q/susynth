package plughost

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/near"
	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// errNotHere is Resolve's when no plug-in that was found has the name.
var errNotHere = errors.New("it is not installed (susynth plugins lists the ones that are)")

// Unfit says, for the person, why the name a line of a set gives is no
// plug-in it can use: none that was found has it, several do, or the one
// that has it is of the other kind. "" is a name that fits one. fx is a
// line that puts a sound through an effect, and effects are the names of
// the effects that are no plug-ins (the modules'): a name near one of them,
// or near a plug-in's, is offered. bus is what the set's language says of
// effects (Ask). What it says has places for the words of the set's language,
// which internal/words fills.
func Unfit(found []plugin.Info, name string, fx bool, effects []string, bus Buses) string {
	kind := plugin.Instrument
	if fx {
		kind = plugin.Effect
	}
	info, err := resolveKind(found, BaseName(name), kind)
	if err != nil && fx {
		if how := BusHas(name, effects, bus); how != "" {
			return how
		}
	}
	switch {
	case errors.Is(err, errNotHere):
		return notHere(found, name, fx, effects, bus.Takes)
	case err != nil:
		return err.Error()
	case fx && info.Kind != plugin.Effect:
		return "it is an instrument: a {part} plays it ({//} lead plays NAME); through is for effects"
	case !fx && info.Kind != plugin.Instrument:
		return "it is an effect: a {part} goes through it ({//} lead through NAME); plays is for instruments"
	}
	return ""
}

// noEffect is all that is said of an effect's name that the set's language
// does not take.
const noEffect = "no effect or plug-in here has that name"

// Buses is what a language says of the effects of a bus.
type Buses struct {
	// Takes are those it takes by name, nil where it does not say, and
	// empty where no module that is here has any.
	Takes []string
	// Says is what it has to say of one it does not take, "" for nothing
	// but that there is none of that name. nil is nothing of any.
	Says func(name string) string
	// Here are the effects that can be made here, nil where that is not
	// known. A language takes those of a module that is not added too, for the
	// set to be told which module that is.
	Here []string
}

// Ask asks the language in what it says of the effects of a bus. here are the
// effects that can be made here (engine.EffectNames).
func Ask(in lang.Reader, here []string) Buses {
	b := Buses{Here: append([]string{}, here...)}
	fx, ok := lang.As[lang.FXNamer](in)
	if !ok {
		return b
	}
	b.Takes = append([]string{}, fx.FXNames()...)
	if t, ok := lang.As[lang.EffectTaker](in); ok {
		b.Says = func(name string) string {
			if got := t.TakesEffects([]string{name}); len(got) == 1 && !got[0].Taken {
				return got[0].Instead
			}
			return ""
		}
		return b
	}
	// a language from before it could be asked: what it says of a set that names one
	c, ok := in.(lang.Checker)
	if !ok {
		return b
	}
	said := func(name string) string {
		for _, m := range c.Mistakes(in.Describe().CommentMark + " bus asked " + name + "\n") {
			if m.Line == 1 {
				if at, text, ok := strings.Cut(m.Text, ": "); ok && strings.Contains(at, "asked") {
					return text // without the bus's name
				}
				return m.Text
			}
		}
		return ""
	}
	b.Says = func(name string) string {
		// what it says of a word that is nobody's is no help with this one
		const nobodys = "zqxjk"
		text := said(name)
		none, _, _ := strings.Cut(said(nobodys), nobodys)
		if none != "" && strings.HasPrefix(text, none+name) {
			return ""
		}
		return text
	}
	return b
}

// Offered are the effects to offer for a name that is a slip for one: not
// those that the set's language does not take. Where it takes none, the
// module that has them is not added yet, and all are offered.
func Offered(effects, takes []string) []string {
	if len(takes) == 0 {
		return slices.Clone(effects)
	}
	return slices.DeleteFunc(slices.Clone(effects), func(e string) bool { return !slices.Contains(takes, e) })
}

// BusHas says how a bus has the effect called name, where that is one of a
// module's and no plug-in: a chain goes through one without coming here, so
// it was a bus that asked. "" where it is neither.
// Of one the language does not take it says what the language does, or that
// there is no such effect; and where the module that brings it is not here,
// which that is.
func BusHas(name string, effects []string, bus Buses) string {
	first, options, _ := strings.Cut(key(name), " ")
	for _, e := range effects {
		if key(e) == first {
			lacks := func() string {
				if k, ok := modules.BringsEffect(e); ok && bus.Here != nil && !slices.Contains(bus.Here, e) {
					return "it is an effect the " + k.Name + " module brings, and that module's effects are not here (susynth modules add; " + k.Source + ")"
				}
				return ""
			}
			if bus.Takes != nil && !slices.Contains(bus.Takes, e) {
				if bus.Says != nil {
					if own := bus.Says(e); own != "" {
						return own
					}
				}
				if len(bus.Takes) == 0 {
					return cmp.Or(lacks(), noEffect)
				}
				return noEffect
			}
			if why := lacks(); why != "" {
				return why
			}
			return strings.TrimSpace("it is no plug-in, and a bus has it without the word through: {//} bus NAME " + e + " " + options)
		}
	}
	return ""
}

// notHere is what is said of a name that nothing has.
func notHere(found []plugin.Info, name string, fx bool, effects, takes []string) string {
	what, kind := "no instrument plug-in here has that name", plugin.Instrument
	var names []string
	if fx {
		what, kind = noEffect, plugin.Effect
		names = Offered(effects, takes)
	}
	for _, i := range found {
		if i.Kind == kind {
			names = append(names, i.Name)
		}
	}
	asked := BaseName(name)
	if format, rest, ok := strings.Cut(asked, ":"); ok && (key(format) == "clap" || key(format) == "vst3") {
		asked = strings.TrimSpace(rest)
	}
	if meant := near.To(asked, names); meant != "" {
		return fmt.Sprintf("%s (did you mean %s?)", what, meant)
	}
	if fx {
		return what + " (susynth plugins lists the plug-ins, and susynth modules check NAME a module's effects)"
	}
	return what + " (susynth plugins lists the ones there are)"
}
