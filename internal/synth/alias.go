package synth

import (
	"sort"
	"strings"
)

// Names that code asks for and Glicol's own samples do not have, each given
// the sample it most likely means, so the code plays here as the person who
// wrote it expected. Glicol's set has \808ch for the TR-808's closed hat, but
// \808hh is what hand-written and generated code says. A name Glicol does
// have is never an alias, and a bank in the samples folder with the same name
// plays instead.
var aliases = map[string]string{
	"808hh": "808ch",
}

// SampleAlias is the sample that plays for a name Glicol's set does not
// have (808hh), if it is one of those.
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
