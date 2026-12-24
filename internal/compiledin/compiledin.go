// Package compiledin is what only a language compiled into susynth can
// do: the abilities that are not plain data, and so do not cross to a
// language in a module. One is given a plan of a song or a function, one
// writes files into a folder, one gives a sample as the engine holds it.
// The abilities a module answers too are the kit's (kit/lang/abilities.go).
//
// They are asked for as the others are, with lang.As.
package compiledin

import (
	"github.com/CurtisD4q/susynth/internal/plan"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/score"
)

// SetWriter is a language that writes whole sets and parts from what no
// language owns: a plan of a song in words, or a song as notes.
type SetWriter interface {
	// FromPlan is a plan as a set, and the part of the plan each of the
	// set's parts is.
	FromPlan(p *plan.Plan) (code string, parts map[string]*plan.Part, err error)
	// AddPart is code with one part of the plan written into it, over the
	// part's own lines only when over says so.
	AddPart(code string, p *plan.Plan, name string, over bool) (string, map[string]*plan.Part, error)
	// FromDoc is a song of notes as a set, called title; has reports
	// whether a sampled instrument is there to play a part.
	FromDoc(d score.Doc, title string, has func(sfz string) bool) string
	// ChordsFor is a new part, called name, that plays a run of chords on
	// what plays names, struck as hits says.
	ChordsFor(name, label, plays, hits string, chords [][]int) string
}

// Starter is a language that comes with sets to start from: its
// templates. StartersVersion counts up when they change, so that a sets
// folder is given the new ones once; InstallStarters writes into dir those
// it does not have, and gives the names of the ones it added.
type Starter interface {
	StartersVersion() int
	InstallStarters(dir string) (added []string, err error)
}

// Sampler is a language whose code names samples: it says which sound a
// name means (its own samples, which every copy of the program has, a
// bank in the samples folder, or a name it reads as another), and which
// names are its own.
type Sampler interface {
	// Sample is the sound a name in the code means; nil, nil when there
	// is none.
	Sample(name string) (*synth.Sample, error)
	// OwnSamples are the names of the language's own samples.
	OwnSamples() []string
}
