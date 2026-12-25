package live

import (
	"slices"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/glicolrun"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// run is the language that plays the sequencer's sets, as a sequencer
// runs one (internal/runner): its engines, the road from a set as written
// to the code they play, and where its notes are written. This is the one
// place the sequencer learns which language that is: the one chosen
// (internal/chosen), which is the Glicol compiled in unless the switch
// there says the added Glicol module.
var run runner.Runner = chosen.Runner()

// engineOf is that language's engine from files that are not the
// program's own: a module's engine file, given by the version it plays.
var engineOf = glicolrun.EngineFrom

// builtIn is that language's reader. What a set says that the song model
// knows (its song, its plug-ins, its moves, its takes) is asked of the
// song model for the set in this language.
var builtIn = run.Reader()

// songOf is the set code makes, as the song model knows it.
func songOf(code string) *songmodel.Set { return songmodel.For(builtIn, code) }

// heardOf are the names of the parts of code that reach the output.
func heardOf(code string) []string { return songOf(code).HeardParts() }

// heardSetOf is heardOf as a set.
func heardSetOf(code string) map[string]bool {
	out := map[string]bool{}
	for _, n := range heardOf(code) {
		out[n] = true
	}
	return out
}

// tempoOf is the tempo code asks for in a comment, if it does.
func tempoOf(code string) (bpm float64, ok bool) {
	s := songOf(code)
	return s.Tempo, s.Tempo != 0
}

// mistakesOf are what code says that cannot be done, and hintsOf what is
// done but not as it may seem, as the language checks them.
func mistakesOf(code string) []lang.Mistake {
	if c, ok := builtIn.(lang.Checker); ok {
		return c.Mistakes(code)
	}
	return builtIn.Read(code).Mistakes
}

func hintsOf(code string) []lang.Mistake {
	if c, ok := builtIn.(lang.Checker); ok {
		return c.Hints(code)
	}
	return nil
}

// songIn is the song code makes: the caller's own.
func songIn(code string) songmodel.Song {
	s := songOf(code).Song
	s.Sections = slices.Clone(s.Sections)
	return s
}

// Starters are the sets the sequencer's language comes with, each its
// file's name and its code; none in a language that comes with none.
func Starters() []lang.Entry {
	if st, ok := lang.As[lang.Starter](builtIn); ok {
		_, sets := st.Starters()
		return sets
	}
	return nil
}

// sampleCalled is the sound a name in a set's code means; nil, nil when
// there is none. Samples are the program's to find, whatever the set's
// language: the ones a module brings, and the banks in the samples
// folder. A language only names them (its reading's Samples).
func sampleCalled(name string) (*synth.Sample, error) { return synth.GlicolSample(name) }

// ownSamples are the names of the samples a module brings.
func ownSamples() []string { return synth.BuiltinSamples() }
