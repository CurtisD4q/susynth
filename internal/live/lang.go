package live

import (
	"slices"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// language is a language as a sequencer runs it (internal/runner): its
// reader, its engines, the road from a set as written to the code they
// play, and where its notes are written. A sequencer has one of its own
// (Seq.in), and so has its feed: nothing here asks for another.
//
// What a set says that the song model knows (its song, its plug-ins, its
// moves, its takes) is asked of the song model for the set in this
// language.
type language struct {
	runner.Runner
	name string // what its module is called: two are the same language where this is the same
}

// mainLanguage is the language a sequencer has when none is said (New):
// the main one of those added (internal/chosen), which is Glicol's.
func mainLanguage() language { return language{chosen.Runner(), chosen.Name} }

// songOf is the set code makes, as the song model knows it.
func (in language) songOf(code string) *songmodel.Set { return songmodel.For(in.Reader(), code) }

// heardOf are the names of the parts of code that reach the output.
func (in language) heardOf(code string) []string { return in.songOf(code).HeardParts() }

// heardSetOf is heardOf as a set.
func (in language) heardSetOf(code string) map[string]bool {
	out := map[string]bool{}
	for _, n := range in.heardOf(code) {
		out[n] = true
	}
	return out
}

// tempoOf is the tempo code asks for in a comment, or else the one the code
// itself sets, if it does.
func (in language) tempoOf(code string) (bpm float64, ok bool) {
	if bpm = in.songOf(code).Tempo; bpm == 0 {
		bpm = in.Reader().Read(code).Tempo
	}
	return bpm, bpm != 0
}

// title is what the language calls itself: Glicol.
func (in language) title() string { return in.Reader().Describe().Titled() }

// mistakesOf are what code says that cannot be done, and hintsOf what is
// done but not as it may seem, as the language checks them.
func (in language) mistakesOf(code string) []lang.Mistake {
	if c, ok := in.Reader().(lang.Checker); ok {
		return c.Mistakes(code)
	}
	return in.Reader().Read(code).Mistakes
}

func (in language) hintsOf(code string) []lang.Mistake {
	if c, ok := in.Reader().(lang.Checker); ok {
		return c.Hints(code)
	}
	return nil
}

// songIn is the song code makes: the caller's own.
func (in language) songIn(code string) songmodel.Song {
	s := in.songOf(code).Song
	s.Sections = slices.Clone(s.Sections)
	return s
}

// Starters are the sets the language l comes with, each its file's name
// and its code; none in a language that comes with none.
func Starters(l lang.Reader) []lang.Entry {
	if st, ok := lang.As[lang.Starter](l); ok {
		_, sets := st.Starters()
		return sets
	}
	return nil
}

// sampleCalled is the sound a name in a set's code means; nil, nil when
// there is none. Samples are the program's to find, whatever the set's
// language: the ones a module brings, and the banks in the samples
// folder. A language only names them (its reading's Samples). One that is
// not there is looked for in the folder once more: it may have been put
// there since the folder was read.
func sampleCalled(name string) (*synth.Sample, error) {
	sm, err := synth.GlicolSample(name)
	if sm == nil && err == nil {
		synth.LookAgain(name)
		sm, err = synth.GlicolSample(name)
	}
	return sm, err
}

// ownSamples are the names of the samples a module brings.
func ownSamples() []string { return synth.BuiltinSamples() }
