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
		got := Unfit(found, c.name, c.fx, effects, Buses{})
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%q (an effect: %v): %q, want %q", c.name, c.fx, got, c.want)
		}
	}
	// with no plug-ins and no modules there is nothing to offer
	if got := Unfit(nil, "revrb", true, nil, Buses{}); got == "" || strings.Contains(got, "did you mean") {
		t.Errorf("with nothing here: %q", got)
	}
}

// An effect that the set's language does not take is refused on a bus too:
// it is not offered, however near a name is to it. One that it takes is.
func TestAnEffectTheLanguageDoesNotTake(t *testing.T) {
	effects := []string{"ixi_techno", "nbpf", "rbpf", "nrbpf", "reverb"}
	for name, want := range map[string]string{
		"ixi_techno":      noEffect,
		"nbpf":            noEffect,
		"rbpf":            noEffect,
		"nrbpf res 0.5":   noEffect,
		"reverb room 0.5": "it is no plug-in, and a bus has it without the word through: {//} bus NAME reverb room 0.5",
		"revrb":           noEffect + " (did you mean reverb?)",
	} {
		if got := Unfit(nil, name, true, effects, Buses{Takes: []string{"reverb"}}); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got := Unfit(nil, "ixi_tecno", true, effects, Buses{Takes: []string{"reverb"}}); strings.Contains(got, "ixi_techno") {
		t.Errorf("a slip for one: %q", got)
	}
	// what the language has to say of one comes first
	says := Buses{Takes: []string{"reverb"}, Says: func(name string) string { return map[string]string{"nbpf": "take a filter"}[name] }}
	if got := Unfit(nil, "nbpf", true, effects, says); got != "take a filter" {
		t.Errorf("the language's own words: %q", got)
	}
	if got := Unfit(nil, "rbpf", true, effects, says); got != noEffect {
		t.Errorf("where it has none: %q", got)
	}
	// with the module that has them not added, the language takes none
	// or it takes them all the same, for the set to be told of the module
	for _, takes := range [][]string{{}, {"reverb"}, nil} {
		if got := Unfit(nil, "reverb", true, effects, Buses{Takes: takes, Here: []string{}}); !strings.HasPrefix(got, "it is an effect the sonicpi module brings, and that module's effects are not here (susynth modules add; https://") {
			t.Errorf("with no module, and %q taken: %q", takes, got)
		}
	}
	if got := Unfit(nil, "reverb", true, effects, Buses{Takes: []string{"reverb"}, Here: []string{"reverb"}}); !strings.HasPrefix(got, "it is no plug-in, and a bus has it") {
		t.Errorf("with the module: %q", got)
	}
}
