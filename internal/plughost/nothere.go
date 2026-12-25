package plughost

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/plugin"
)

// errNotHere is Resolve's when no plug-in that was found has the name.
var errNotHere = errors.New("it is not installed (susynth plugins lists the ones that are)")

// Unfit says, for the person, why the name a line of a set gives is no
// plug-in it can use: none that was found has it, several do, or the one
// that has it is of the other kind. "" is a name that fits one. fx is a
// line that puts a sound through an effect, and effects are the names of
// the effects that are no plug-ins (the modules'): a name near one of them,
// or near a plug-in's, is offered.
func Unfit(found []plugin.Info, name string, fx bool, effects []string) string {
	kind := plugin.Instrument
	if fx {
		kind = plugin.Effect
	}
	info, err := resolveKind(found, BaseName(name), kind)
	switch {
	case errors.Is(err, errNotHere):
		return notHere(found, name, fx, effects)
	case err != nil:
		return err.Error()
	case fx && info.Kind != plugin.Effect:
		return "it is an instrument: a chain plays it (// lead plays NAME); through is for effects"
	case !fx && info.Kind != plugin.Instrument:
		return "it is an effect: a chain goes through it (// lead through NAME); plays is for instruments"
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
	if near := Nearest(asked, names); near != "" {
		return fmt.Sprintf("%s (did you mean %s?)", what, near)
	}
	if fx {
		return what + " (susynth plugins lists the plug-ins, and susynth modules check NAME a module's effects)"
	}
	return what + " (susynth plugins lists the ones there are)"
}

// Nearest is the one of names that name is most likely a slip for: at most
// a letter in three wrong, left out, put in or changed with the one beside
// it. "" when none is that near.
func Nearest(name string, names []string) string {
	w := []rune(key(name))
	names = slices.Clone(names)
	slices.Sort(names)
	best, least := "", len(w)/3+1
	if len(w) < 3 {
		return ""
	}
	for _, n := range names {
		if d := slips(w, []rune(strings.ToLower(n))); d < least {
			best, least = n, d
		}
	}
	return best
}

// slips is how many letters are wrong between a and b: one put in, left out
// or changed is one, and so are two that have changed places.
func slips(a, b []rune) int {
	row := func() []int { return make([]int, len(b)+1) }
	before, prev, cur := row(), row(), row()
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], before[j-2]+1)
			}
		}
		before, prev, cur = prev, cur, before
	}
	return prev[len(b)]
}
