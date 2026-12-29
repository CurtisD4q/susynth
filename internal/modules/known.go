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
	Title      string // as it is written for a person
	Kind       string
	Effects    []string // the effects it brings, sorted
	Extensions []string // the file endings of the language it brings
	Has        string   // what else a person has with it, in a few words
	Only       string   // where it runs, if not everywhere susynth does
	Source     string
	// Download and Disk are about how much there is to fetch, and how much
	// room it takes when it is added, in MB.
	Download, Disk int
	// Get are the lines that fetch it and add it: what is typed at a terminal,
	// but for one that begins with #, which is words.
	Get []string
}

// known are the modules made beside susynth.
var known = []Known{
	{
		Name: "glicol", Title: "Glicol", Kind: KindLanguage, Extensions: []string{".glicol"},
		Has:      "its synths, and starter songs",
		Source:   "https://github.com/CurtisD4q/susynth-glicol-module",
		Download: 38, Disk: 34,
		Get: []string{"git clone https://github.com/CurtisD4q/susynth-glicol-module", "susynth modules add susynth-glicol-module"},
	},
	{
		Name: "sonicpi", Title: "Sonic Pi", Kind: KindBoth, Extensions: []string{".rb"},
		Has: "its synths and samples", Only: "Linux only",
		Effects:  []string{"autotuner", "band_eq", "bitcrusher", "bpf", "compressor", "distortion", "echo", "eq", "filter", "flanger", "gverb", "hpf", "ixi_techno", "krush", "level", "lpf", "mono", "nbpf", "nhpf", "nlpf", "normaliser", "nrbpf", "nrhpf", "nrlpf", "octaver", "pan", "panslicer", "ping_pong", "pitch_shift", "rbpf", "reverb", "rhpf", "ring_mod", "rlpf", "slicer", "tanh", "tremolo", "vowel", "whammy", "wobble"},
		Source:   "https://github.com/CurtisD4q/susynth-sonicpi-module",
		Download: 63, Disk: 90,
		Get: []string{"# download sonicpi-….tar.gz from https://github.com/CurtisD4q/susynth-sonicpi-module/releases/latest, then where it is:",
			"tar xzf sonicpi-*.tar.gz", "susynth modules add sonicpi"},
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

// IsLanguage is whether it brings a language.
func (k Known) IsLanguage() bool { return len(k.Extensions) > 0 }

// Brings is what a known module brings, in a few words.
func (k Known) Brings() string {
	var what []string
	if k.IsLanguage() {
		what = append(what, "the language of "+strings.Join(k.Extensions, " ")+" sets")
		if k.Has != "" {
			what = append(what, k.Has)
		}
	}
	if len(k.Effects) > 0 {
		what = append(what, fmt.Sprintf("%d effects", len(k.Effects)))
	}
	return strings.Join(what, ", ")
}

// Size is how large it is, for a person who is to fetch it.
func (k Known) Size() string {
	size := fmt.Sprintf("a download of about %d MB, %d MB when it is added", k.Download, k.Disk)
	if k.Only != "" {
		size += "; " + k.Only
	}
	return size
}

// HowTo is Get as lines to show, each with the indent before it.
func (k Known) HowTo(indent string) string {
	return indent + strings.Join(k.Get, "\n"+indent) + "\n"
}

// Line is how to add it in one line, where add is the word for it: add, or add
// -replace for one that takes the place of another.
func (k Known) Line(add string) string {
	var how []string
	for _, l := range k.Get {
		if words, ok := strings.CutPrefix(l, "# "); ok {
			words, _, _ = strings.Cut(words, ", then ")
			l = words
		}
		how = append(how, strings.Replace(l, "susynth modules add ", "susynth modules "+add+" ", 1))
	}
	return "To add it (" + k.Size() + "): " + strings.Join(how, "; ")
}
