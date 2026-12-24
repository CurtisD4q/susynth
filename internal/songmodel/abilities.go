package songmodel

import (
	"github.com/CurtisD4q/susynth/internal/plan"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
)

// What only some languages can do with a set is an ability a language
// answers or does not, as lang's live-play abilities are. The editor and
// the commands ask the set's language for one (lang.As), and a pane or a
// command that needs it says so when the language has none.
//
// Most abilities are the kit's (kit/lang/abilities.go): they take and
// give plain data, a set as its text and a change as line edits
// (lang.Edit), so that a language in a module is asked as one compiled
// in. A change of several things takes each in with Rewrite.Edit. They
// keep their names here. What follows them are the abilities that are
// not plain data yet: they are given a plan, a function, a folder to
// write in, or give a sample, and only a language compiled in has them.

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

type (
	Sound      = lang.Entry
	Grid       = lang.Grid
	GridCell   = lang.GridCell
	HandNote   = lang.HandNote
	KeptTake   = lang.KeptTake
	Stepper    = lang.Stepper
	NoteWriter = lang.NoteWriter
	TakeKeeper = lang.TakeKeeper
	PartMover  = lang.PartMover
	Soloist    = lang.Soloist
	Catalog    = lang.Catalog
	Shelf      = lang.Shelf
	FXNamer    = lang.FXNamer
	SiteWriter = lang.SiteWriter
	Varier     = lang.Varier
)

// EffectNames, where the program sets it, gives the effects there are to
// name: the program's own and those the added modules bring. A language's
// reader that tells an effect from a plug-in by its name asks here, and
// not the effects compiled in. It gives the same names each time it is
// asked while the program runs.
var EffectNames func() []string
