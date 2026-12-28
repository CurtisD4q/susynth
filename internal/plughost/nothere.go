package plughost

import (
	"errors"
	"fmt"
	"slices"
	"strings"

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
// or near a plug-in's, is offered. takes are those that the set's language
// takes by name (Takes), nil where it does not say. What it says has places for the words of the
// set's language, which internal/words fills.
func Unfit(found []plugin.Info, name string, fx bool, effects, takes []string) string {
	kind := plugin.Instrument
	if fx {
		kind = plugin.Effect
	}
	info, err := resolveKind(found, BaseName(name), kind)
	if err != nil && fx {
		if how := BusHas(name, effects, takes); how != "" {
			return how
		}
	}
	switch {
	case errors.Is(err, errNotHere):
		return notHere(found, name, fx, effects, takes)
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

// Takes are the effects that a set in the language in may name, nil where
// the language does not say.
func Takes(in lang.Reader) []string {
	fx, ok := lang.As[lang.FXNamer](in)
	if !ok {
		return nil
	}
	return append([]string{}, fx.FXNames()...)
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
// One the language does not take is refused there too: there is no such effect.
func BusHas(name string, effects, takes []string) string {
	first, options, _ := strings.Cut(key(name), " ")
	for _, e := range effects {
		if key(e) == first {
			if takes != nil && !slices.Contains(takes, e) {
				return noEffect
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
