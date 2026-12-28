package plughost

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/plugin"
)

// A name that nothing here has is said to have no one, with the nearest
// name that something has; one that fits is said nothing of.
func TestUnfit(t *testing.T) {
	found := []plugin.Info{
		{Name: "Surge XT", Kind: plugin.Instrument, Format: "clap"},
		{Name: "Dexed", Kind: plugin.Instrument, Format: "vst3"},
		{Name: "MVerb", Kind: plugin.Effect, Format: "clap"},
		{Name: "3 Band EQ", Kind: plugin.Effect, Format: "clap"},
		{Name: "3 Band Splitter", Kind: plugin.Effect, Format: "clap"},
	}
	effects := []string{"reverb", "echo", "eq", "pitch_shift"}
	for _, c := range []struct {
		name string
		fx   bool
		want string // in what is said; "": nothing is said
	}{
		{"MVerb", true, ""},
		{"mverb", true, ""},
		{"Surge XT#2", false, ""},
		{"surge", false, ""},
		{"vst3:Dexed", false, ""},
		{"reverb", true, "a bus has it without the word through: {//} bus NAME reverb"},
		{"Echo phase 0.25", true, "{//} bus NAME echo phase 0.25"},
		{"revrb", true, "no effect or plug-in here has that name (did you mean reverb?)"},
		{"reverbe", true, "did you mean reverb?"},
		{"rever", true, "did you mean reverb?"},
		{"erverb", true, "did you mean reverb?"},
		{"Pitch_shfit", true, "did you mean pitch_shift?"},
		{"MVreb", true, "did you mean MVerb?"},
		{"surg xt", false, "no instrument plug-in here has that name (did you mean Surge XT?)"},
		{"clap:Dexd", false, "did you mean Dexed?"},
		{"Valhalla Room", true, "susynth plugins lists the plug-ins"},
		{"zz", true, "no effect or plug-in here has that name (susynth"},
		{"revrb", false, "no instrument plug-in here has that name (susynth plugins"},
		{"3 band", true, "the name fits 3 Band EQ, 3 Band Splitter"},
		{"MVerb", false, "it is an effect"},
		{"Dexed", true, "it is an instrument"},
	} {
		got := Unfit(found, c.name, c.fx, effects)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%q (an effect: %v): %q, want %q", c.name, c.fx, got, c.want)
		}
	}
	// with no plug-ins and no modules there is nothing to offer
	if got := Unfit(nil, "revrb", true, nil); got == "" || strings.Contains(got, "did you mean") {
		t.Errorf("with nothing here: %q", got)
	}
}
