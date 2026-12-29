package soundfile

import (
	"slices"
	"strings"
	"testing"
)

// What is given to others of a sound file speaks only of what the set has.
func TestASoundFileToShare(t *testing.T) {
	const text = `# my lead
# the oldpad, from before
lead plays Surge XT
oldpad plays Old Plug
lead oldpad through MVerb mix 0.3
mix master volume 0.8
mix lead level 0.7
mix oldpad level 0.4
take lead 1 · 8 notes over 2 bars · keys · 2026-12-20 14:02
take oldpad 1 · 8 notes over 2 bars · keys · 2026-12-20 14:03
set "Surge XT" "oldpad" 0.4
set "Old Plug" "Cutoff" 0.4
state "Old Plug" states/old.state
preset "Surge XT" lib:presets/deep.fxp
file presets/deep.fxp 9f2c9f2c
file states/old.state 9f2c9f2d
midi cc 74 level lead
midi cc 75 level oldpad
midi notes play oldpad
move 16 level oldpad 0.5
~oldenv sends space 0.3
// kick gain +2 dB`
	const want = `# my lead
lead plays Surge XT
lead through MVerb mix 0.3
mix master volume 0.8
mix lead level 0.7
take lead 1 · 8 notes over 2 bars · keys · 2026-12-20 14:02
set "Surge XT" "oldpad" 0.4
preset "Surge XT" lib:presets/deep.fxp
file presets/deep.fxp 9f2c9f2c
midi cc 74 level lead
// kick gain +2 dB`
	in := func(names ...string) func(string) bool {
		return func(n string) bool { return slices.Contains(names, n) }
	}
	if got := Share(text, nil, in("lead", "kick"), in("Surge XT", "MVerb")); got != want {
		t.Errorf("shared:\n%s\nwant:\n%s", got, want)
	}
	// one that cannot be read is given as it is
	if odd := "mix gone level 0.2\n" + strings.Repeat("x", 2<<20); Share(odd, nil, in(), in()) != odd {
		t.Error("a sound file that cannot be read was changed")
	}
	// a chain that only the song's past tells of
	if got := Share("# like bygone\nlead ducks bygone 0.5\nmix lead level 1", []string{"bygone"}, in("lead"), in()); strings.Contains(got, "bygone") || !strings.Contains(got, "mix lead") {
		t.Errorf("a chain that is gone: %q", got)
	}
}
