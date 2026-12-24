package songmodel

import "github.com/CurtisD4q/susynth/kit/lang"

// What only some languages can do with a set is an ability a language
// answers or does not, as lang's live-play abilities are. The editor and
// the commands ask the set's language for one (lang.As), and a pane or a
// command that needs it says so when the language has none.
//
// Most abilities are the kit's (kit/lang/abilities.go): they take and
// give plain data, a set as its text and a change as line edits
// (lang.Edit), so that a language in a module is asked as one compiled
// in. A change of several things takes each in with Rewrite.Edit. They
// keep their names here, where the song model's own calls take and give
// their types (a Grid, a KeptTake).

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
