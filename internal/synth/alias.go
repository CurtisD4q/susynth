package synth

import (
	"sort"
	"strings"
)

// aliases are names that play another sample. There are none: no sound
// stands in for another under its name. A name there is no sample for is
// said to be missing, and is silent.
var aliases = map[string]string{}

// SampleAlias is the sample that plays for a name that is another's, if
// it is one of those. None is.
func SampleAlias(name string) (string, bool) {
	to, ok := aliases[strings.ToLower(name)]
	return to, ok
}

// SampleAliases lists the aliases, with what plays for each, sorted by name.
func SampleAliases() [][2]string {
	out := make([][2]string, 0, len(aliases))
	for n, to := range aliases {
		out = append(out, [2]string{n, to})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}
