package plughost

import (
	"errors"
	"fmt"
	"strings"

	"github.com/CurtisD4q/susynth/internal/near"
	"github.com/CurtisD4q/susynth/internal/plugin"
)

// errNotHere is Resolve's when no plug-in that was found has the name.
var errNotHere = errors.New("it is not installed (susynth plugins lists the ones that are)")

// Unfit says, for the person, why the name a line of a set gives is no
// plug-in it can use: none that was found has it, several do, or the one
// that has it is of the other kind. "" is a name that fits one. fx is a
// line that puts a sound through an effect, and effects are the names of
// the effects that are no plug-ins (the modules'): a name near one of them,
// or near a plug-in's, is offered. What it says has places for the words of the
// set's language, which internal/words fills.
func Unfit(found []plugin.Info, name string, fx bool, effects []string) string {
	kind := plugin.Instrument
	if fx {
		kind = plugin.Effect
	}
	info, err := resolveKind(found, BaseName(name), kind)
	if err != nil && fx {
		if how := busHas(name, effects); how != "" {
			return how
		}
	}
	switch {
	case errors.Is(err, errNotHere):
		return notHere(found, name, fx, effects)
	case err != nil:
		return err.Error()
	case fx && info.Kind != plugin.Effect:
		return "it is an instrument: a {part} plays it ({//} lead plays NAME); through is for effects"
	case !fx && info.Kind != plugin.Instrument:
		return "it is an effect: a {part} goes through it ({//} lead through NAME); plays is for instruments"
	}
	return ""
}

// busHas says how a bus has the effect called name, where that is one of a
// module's and no plug-in: a chain goes through one without coming here, so
// it was a bus that asked. "" where it is neither.
func busHas(name string, effects []string) string {
	first, options, _ := strings.Cut(key(name), " ")
	for _, e := range effects {
		if key(e) == first {
			return strings.TrimSpace("it is no plug-in, and a bus has it without the word through: {//} bus NAME " + e + " " + options)
		}
	}
	return ""
}

// notHere is what is said of a name that nothing has.
func notHere(found []plugin.Info, name string, fx bool, effects []string) string {
	what, kind := "no instrument plug-in here has that name", plugin.Instrument
	var names []string
	if fx {
		what, kind = "no effect or plug-in here has that name", plugin.Effect
		names = append(names, effects...)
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
