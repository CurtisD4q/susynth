package modules

import (
	"fmt"
	"slices"
	"strings"
)

// Known is a module susynth knows of without having it: what it is
// called, what it brings, and where it is. It is for telling a person
// what to add when a set asks for something that is not here; nothing is
// fetched by it.
type Known struct {
	Name       string
	Kind       string
	Effects    []string // the effects it brings, sorted
	Samples    []string // the samples it brings, sorted
	Extensions []string // the file endings of the language it brings
	Source     string
}

// known are the modules made beside susynth.
var known = []Known{
	{
		Name: "glicol", Kind: KindLanguage, Extensions: []string{".glicol"},
		Samples: []string{"808bd", "808ch", "808clap", "808ht", "808lt", "808oh", "808sd", "bass3", "bin", "blip", "boip", "bong", "bpblart", "can", "casiohigh", "casiolow", "casionoise", "cb", "closedhh", "clubkick", "crash", "echo", "fat808sub", "giveit", "glass", "guitar", "hit1", "hit2", "hit3", "industrial", "junglesine", "kick1", "kick2", "latibro", "moog", "openhh", "pad", "perc1", "perc2", "pluck", "ride", "rm", "sax", "sid", "snare1", "snare2", "stab", "talk1", "talk2", "tink", "tok", "ufo", "whoosh", "wind"},
		Source:  "https://github.com/CurtisD4q/susynth-glicol-module",
	},
	{
		Name: "sonicpi", Kind: KindEffects,
		Effects: []string{"autotuner", "band_eq", "bitcrusher", "bpf", "compressor", "distortion", "echo", "eq", "filter", "flanger", "gverb", "hpf", "ixi_techno", "krush", "level", "lpf", "mono", "nbpf", "nhpf", "nlpf", "normaliser", "nrbpf", "nrhpf", "nrlpf", "octaver", "pan", "panslicer", "ping_pong", "pitch_shift", "rbpf", "reverb", "rhpf", "ring_mod", "rlpf", "slicer", "tanh", "tremolo", "vowel", "whammy", "wobble"},
		Source:  "https://github.com/CurtisD4q/susynth-sonicpi-module",
	},
}

// BringsEffect is the known module that brings the effect called name.
func BringsEffect(name string) (Known, bool) {
	for _, k := range known {
		if slices.Contains(k.Effects, name) {
			return k, true
		}
	}
	return Known{}, false
}

// BringsSample is the known module that brings the sample called name.
func BringsSample(name string) (Known, bool) {
	for _, k := range known {
		if slices.Contains(k.Samples, name) {
			return k, true
		}
	}
	return Known{}, false
}

// EffectNames are have, the effects that are here, and those the known
// modules bring: the names a misspelt effect may have been meant for,
// whether or not its module has been added.
func EffectNames(have []string) []string {
	out := slices.Clone(have)
	for _, k := range known {
		out = append(out, k.Effects...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// KnownModules are the modules made beside susynth, by name: what a
// person with none added is told of.
func KnownModules() []Known { return slices.Clone(known) }

// Brings is what a known module brings, in a few words.
func (k Known) Brings() string {
	var what []string
	if len(k.Extensions) > 0 {
		what = append(what, "the language of "+strings.Join(k.Extensions, " ")+" sets")
	}
	if len(k.Samples) > 0 {
		what = append(what, fmt.Sprintf("%d samples", len(k.Samples)))
	}
	if len(k.Effects) > 0 {
		what = append(what, fmt.Sprintf("%d effects", len(k.Effects)))
	}
	return strings.Join(what, " and ")
}
