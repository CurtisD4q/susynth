package songmodel

import (
	"github.com/CurtisD4q/susynth/internal/plan"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
)

// What follows is what only some languages can do with a set, each an
// ability a language answers or does not, as lang's live-play abilities
// are. The editor and the commands ask the set's language for one, and a
// pane or a command that needs it says so when the language has none. An
// ability is given a set as its text, and a change it makes is given back
// as line edits (lang.Edit), numbered as that text has its lines: plain
// data, so that a language in a module can be asked as one compiled in. A
// change of several things takes each in with Rewrite.Edit.

// Stepper is a language whose parts are written as steps a grid can show
// and change (Glicol's seq).
type Stepper interface {
	// Grid is the steps of the part called name.
	Grid(code, part string) Grid
	// GridDoubled are the grid's steps at twice the count, each note where
	// it was; GridHalved are they at half, when no two notes would meet.
	GridDoubled(g Grid) []string
	GridHalved(g Grid) ([]string, bool)
	// GridNotesBefore is how many of the part's notes come before cell i,
	// and how many it has in all.
	GridNotesBefore(g Grid, i int) (before, all int)
}

// NoteWriter is a language whose notes are written in its code where a
// cursor can be on one.
type NoteWriter interface {
	// TypeNotes writes notes at a place in the code that takes notes, and
	// reports whether it is one.
	TypeNotes(code string, line, col int, notes []int) (edits []lang.Edit, ok bool)
	// SlideNotes has the notes from from to to of a line slide, or not if
	// they did, and says which.
	SlideNotes(code string, line, from, to int) (edits []lang.Edit, said string, ok bool)
	// Transpose moves the notes of the lines first to last by semitones,
	// and gives how many it moved.
	Transpose(code string, first, last, semitones int) ([]lang.Edit, int, error)
	// NoteAt is the note written at a column of a line: the parts that
	// play it, which of each part's notes it is, from 0, and its text.
	NoteAt(code string, line, col int) (parts []string, index int, text string, ok bool)
	// NoteCount is how many notes the part plays in one time round.
	NoteCount(code, part string) int
	// FreeName is a name no part of the set has: base, or base and a number.
	FreeName(code, base string) string
	// ScaleCode and ChordsCode are a new part, called name, that plays a
	// scale's notes or a run of chords.
	ScaleCode(name, label string, notes []int) string
	ChordsCode(name, label string, chords [][]int) string
}

// HandNote is a note played by hand: when, in beats from the bar the take
// began on, which, and how hard (1 to 127).
type HandNote struct {
	Beat           float64
	Note, Velocity int
}

// KeptTake is a take kept in the set: its number, its notes as code (what
// its language writes them as), what it says of their levels and
// lengths, and the lines these are on (0: not said).
type KeptTake struct {
	N                      int
	Notes, Vel, Len        string
	Line, VelLine, LenLine int
}

// TakeKeeper is a language that writes what is played by hand as a part's
// notes, and keeps the takes before it in the set.
type TakeKeeper interface {
	// TakeLimits are the steps a bar of a take has in 4/4, the most bars a
	// take has, and the most notes of one step it keeps.
	TakeLimits() (steps, maxBars, voices int)
	// TakeBars is how many bars, of bar beats, a take of so many beats is
	// written as.
	TakeBars(beats, bar float64) int
	// TakeCode is the notes as the language writes them, how hard each is
	// played, and how many notes did not fit.
	TakeCode(notes []HandNote, bars int, bar float64) (code string, vel []int, lost int)
	// TakeNotes is how many notes code, a take as TakeCode wrote it, has.
	TakeNotes(code string) int
	// KeptTakes are the takes kept for a part, in the order of their
	// numbers, and the number of the one the part plays now (-1: none).
	KeptTakes(code, part string) (takes []KeptTake, now int)
	// AddTake gives the part a new take to play (take, as TakeCode wrote
	// it), keeping the one it had, and gives the take's number.
	AddTake(code, part, take string, vel []int, lenSteps float64) ([]lang.Edit, int, error)
	// UseTake has the part play take n again.
	UseTake(code, part string, n int) ([]lang.Edit, error)
}

// PartMover is a language that can take a part out of a set whole, with
// what it needs, and put one into another set.
type PartMover interface {
	// Lift is the part called name with everything it uses, as code that
	// plays by itself: a preset.
	Lift(code, part string) (string, bool)
	// FitIn is preset with its names changed so that none is one into has.
	FitIn(preset, into string) string
	// Uses are the other parts the part called name needs.
	Uses(code, part string) []string
	// Alone is the code that plays the part called name alone, as now
	// has it, with the rest as before had them, and what it plays with.
	Alone(now, before, part string) (code string, with []string, ok bool)
	// PlugExample is a new part called name that plays a plug-in, or goes
	// through one.
	PlugExample(name string, effect bool, plug, preset string) string
}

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

// Soloist is a language that can write a set as one of its sections
// alone, every line keeping its number.
type Soloist interface {
	// Apart reports whether each section sounds by itself as it does in
	// the song.
	Apart(code string) bool
	// Only is the set as section i alone; OnlyOf is that with none but
	// the parts named in mine, and false where they cannot be played
	// without another.
	Only(code string, i int) string
	OnlyOf(code string, i int, mine []string) (string, bool)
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

// The abilities that take and give plain data are the kit's (kit/lang),
// where a language in a module answers them too; they keep their names
// here.
type (
	Sound      = lang.Entry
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
