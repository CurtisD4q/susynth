package synth

import (
	"sort"
	"strings"
)

// The sample names glicol.org loads for sp (the Dirt-Samples set) are not in
// Glicol's engine: glicol.org's page supplies them. Code written there says
// sp \808bd, so each name here plays the nearest sample susynth-glicol
// carries. A bank in the samples folder with the same name wins over these.
var glicolOrg = map[string]string{
	"808bd": "bd_808", "808sd": "sn_dolf", "808hh": "drum_cymbal_closed",
	"808oh": "drum_cymbal_open", "808cb": "drum_cowbell",
	"bd": "bd_haus", "sn": "sn_dolf", "hh": "drum_cymbal_closed",
	"oh": "drum_cymbal_open", "cb": "drum_cowbell",
	"blip": "elec_blip",
}

// GlicolOrgAlias is the sample that plays for a glicol.org sample name
// (808bd), if it is one.
func GlicolOrgAlias(name string) (string, bool) {
	to, ok := glicolOrg[strings.ToLower(name)]
	return to, ok
}

// GlicolOrgNames lists the glicol.org sample names that play a sample here,
// with what plays each, sorted by name.
func GlicolOrgNames() [][2]string {
	out := make([][2]string, 0, len(glicolOrg))
	for n, to := range glicolOrg {
		out = append(out, [2]string{n, to})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}
