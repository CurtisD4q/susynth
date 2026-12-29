// Package modwire is what crosses between susynth and a language that is
// a module: each question susynth asks a language's reader, and each
// answer, as JSON. The questions are the calls of kit/lang (a Reader's,
// and each ability's), which take and give plain data so that they can be
// asked this way.
//
// A module's reader is a WebAssembly file that exports three functions:
//
//	susynth_alloc(size i32) i32      room for a question, in its memory
//	susynth_call(ptr, size i32) i64  answer the question there: the
//	                                 answer's place (high half) and size
//	susynth_free(ptr i32)            the answer has been read
//
// and, built as a WASI reactor, _initialize. It is given no files, no
// network, no arguments and no environment.
package modwire

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// Wire is the form of the questions and answers here. A reader says the
// form it answers in when it describes itself, and susynth refuses one
// that answers in another.
const Wire = 1

// Interface is the number of all that a module and susynth agree on: module.json,
// the questions here, and the lines and memory of a module's helper. It goes up when
// something in it is taken away or comes to mean something else, and never for what is
// added. Each side says its own as susynth asks a language what it is, and a helper is
// told by the environment variable InterfaceEnv. docs/design/module-interface-1.md
// has what may be added, and how.
const Interface = 1

// InterfaceEnv is where a module's helper finds susynth's Interface.
const InterfaceEnv = "SUSYNTH_INTERFACE"

// KnowsEnv is where it finds what susynth knows beyond that (Knows), with a space
// between the words.
const KnowsEnv = "SUSYNTH_KNOWS"

// knows are the words for what was added to Interface since it was given out. There is
// none yet. One is written here with what it is a word for, and is never taken out.
var knows []string

// Knows are the words for what this susynth knows that was added to its Interface: a
// module that cannot do without one says so in its module.json ("needs-also"), and one
// that can does without where the word is not there.
func Knows() []string { return slices.Clone(knows) }

// The questions.
const (
	AskDescribe  = "describe"   // lang.Reader.Describe, and what else it answers
	AskRead      = "read"       // lang.Reader.Read
	AskMistakes  = "mistakes"   // lang.Checker.Mistakes
	AskHints     = "hints"      // lang.Checker.Hints
	AskAimless   = "aimless"    // lang.Checker.Aimless
	AskPartNotes = "part-notes" // lang.PartWriter.PartNotes
	AskWritePart = "write-part" // lang.PartWriter.WritePart

	AskSounds            = "sounds"             // lang.Catalog.Sounds
	AskSampleExample     = "sample-example"     // lang.Catalog.SampleExample
	AskAliasExample      = "alias-example"      // lang.Catalog.AliasExample
	AskInstrumentExample = "instrument-example" // lang.Catalog.InstrumentExample
	AskBuiltinExample    = "builtin-example"    // lang.Catalog.BuiltinExample
	AskFirstSet          = "first-set"          // lang.Catalog.FirstSet
	AskPresets           = "presets"            // lang.Shelf.Presets
	AskFXNames           = "fx-names"           // lang.FXNamer.FXNames
	AskTakesFX           = "takes-fx"           // lang.EffectTaker.TakesEffects: of names
	AskSite              = "site"               // lang.SiteWriter.Site
	AskForSite           = "for-site"           // lang.SiteWriter.ForSite
	AskVaries            = "varies"             // lang.Varier.Varies
	AskVary              = "vary"               // lang.Varier.Vary
	AskStarters          = "starters"           // lang.Starter.Starters: the version in counts
	AskDrumNames         = "drum-names"         // lang.DrumNamer.DrumNames
	AskExample           = "example"            // lang.Exampler.Example: its kind in label, its name in name
	AskHelp              = "help"               // lang.Helper.Help
	AskPlanDrums         = "plan-drums"         // lang.PlanDrummer.PlanDrums: others in text

	AskGrid            = "grid"              // lang.Stepper.Grid
	AskGridDoubled     = "grid-doubled"      // lang.Stepper.GridDoubled
	AskGridHalved      = "grid-halved"       // lang.Stepper.GridHalved
	AskGridNotesBefore = "grid-notes-before" // lang.Stepper.GridNotesBefore
	AskTypeNotes       = "type-notes"        // lang.NoteWriter.TypeNotes
	AskSlideNotes      = "slide-notes"       // lang.NoteWriter.SlideNotes
	AskTranspose       = "transpose"         // lang.NoteWriter.Transpose
	AskNoteAt          = "note-at"           // lang.NoteWriter.NoteAt
	AskNoteCount       = "note-count"        // lang.NoteWriter.NoteCount
	AskFreeName        = "free-name"         // lang.NoteWriter.FreeName
	AskScaleCode       = "scale-code"        // lang.NoteWriter.ScaleCode
	AskChordsCode      = "chords-code"       // lang.NoteWriter.ChordsCode
	AskTakeLimits      = "take-limits"       // lang.TakeKeeper.TakeLimits
	AskTakeBars        = "take-bars"         // lang.TakeKeeper.TakeBars
	AskTakeCode        = "take-code"         // lang.TakeKeeper.TakeCode
	AskTakeNotes       = "take-notes"        // lang.TakeKeeper.TakeNotes
	AskKeptTakes       = "kept-takes"        // lang.TakeKeeper.KeptTakes
	AskAddTake         = "add-take"          // lang.TakeKeeper.AddTake
	AskUseTake         = "use-take"          // lang.TakeKeeper.UseTake
	AskLift            = "lift"              // lang.PartMover.Lift
	AskFitIn           = "fit-in"            // lang.PartMover.FitIn
	AskUses            = "uses"              // lang.PartMover.Uses
	AskAlone           = "alone"             // lang.PartMover.Alone
	AskPlugExample     = "plug-example"      // lang.PartMover.PlugExample
	AskApart           = "apart"             // lang.Soloist.Apart
	AskOnly            = "only"              // lang.Soloist.Only
	AskOnlyOf          = "only-of"           // lang.Soloist.OnlyOf
)

// What a reader may answer beyond describe and read.
const (
	CanCheck = "check" // mistakes, hints and aimless
	CanWrite = "write" // part-notes and write-part

	CanCatalog = "catalog"  // lang.Catalog: sounds, the four examples and first-set
	CanShelf   = "shelf"    // lang.Shelf: presets
	CanFXNames = "fx-names" // lang.FXNamer
	CanTakesFX = "takes-fx" // lang.EffectTaker
	CanSite    = "site"     // lang.SiteWriter: site and for-site
	CanVary    = "vary"     // lang.Varier: varies and vary
	CanExample = "example"  // lang.Exampler
	CanStart   = "starters" // lang.Starter
	CanDrums   = "drums"    // lang.DrumNamer
	CanHelp    = "help"     // lang.Helper

	CanPlanDrums = "plan-drums" // lang.PlanDrummer

	CanSteps = "steps" // lang.Stepper: grid and the three of a grid
	CanNotes = "notes" // lang.NoteWriter: type-notes to chords-code
	CanTakes = "takes" // lang.TakeKeeper: take-limits to use-take
	CanParts = "parts" // lang.PartMover: lift to plug-example
	CanSolo  = "solo"  // lang.Soloist: apart, only and only-of
)

// Question is one question: what is asked, and what the call it stands
// for is given. A call's arguments go in the fields of their kinds, as
// Reply reads them: a set's code in Code, a part's name in Part, any
// other name in Name, a line and a column in Line and Col, and so on.
type Question struct {
	Ask string `json:"ask"`
	// Interface is susynth's (describe). 0: one from before it was said.
	Interface int `json:"interface,omitempty"`
	// Knows is what it knows beyond that (describe): Knows. None: nothing.
	Knows []string `json:"knows,omitempty"`
	// Effects are the effects the program has to name, its own and those
	// its modules bring, where it has said (songmodel.EffectNames): a
	// reader that tells an effect from a plug-in by its name reads with
	// them, as it would compiled into the program.
	Effects []string    `json:"effects,omitempty"`
	Code    string      `json:"code,omitempty"`  // a set; for fit-in, the preset; for take-notes, the take
	Part    string      `json:"part,omitempty"`  // a part's name
	Notes   *score.Part `json:"notes,omitempty"` // write-part
	Name    string      `json:"name,omitempty"`  // a sample, an instrument, a new part, the base of a free name
	Drums   bool        `json:"drums,omitempty"` // instrument-example

	Line   int             `json:"line,omitempty"`
	Col    int             `json:"col,omitempty"`
	From   int             `json:"from,omitempty"`   // slide-notes
	To     int             `json:"to,omitempty"`     // slide-notes
	First  int             `json:"first,omitempty"`  // transpose
	Last   int             `json:"last,omitempty"`   // transpose
	N      int             `json:"n,omitempty"`      // a cell, semitones, bars, a take's number, a section
	Ints   []int           `json:"ints,omitempty"`   // notes typed, a scale's notes, a take's levels
	Chords [][]int         `json:"chords,omitempty"` // chords-code
	Grid   *lang.Grid      `json:"grid,omitempty"`   // the three of a grid
	Hand   []lang.HandNote `json:"hand,omitempty"`   // take-code
	Beats  float64         `json:"beats,omitempty"`  // take-bars
	Bar    float64         `json:"bar,omitempty"`    // take-bars, take-code
	Len    float64         `json:"len,omitempty"`    // add-take: its notes' length in steps
	Take   string          `json:"take,omitempty"`   // add-take: the take's code
	Label  string          `json:"label,omitempty"`  // scale-code, chords-code
	Into   string          `json:"into,omitempty"`   // fit-in: the set the preset goes into
	Before string          `json:"before,omitempty"` // alone: the set as it was last run
	Effect bool            `json:"effect,omitempty"` // plug-example
	Plug   string          `json:"plug,omitempty"`   // plug-example
	Preset string          `json:"preset,omitempty"` // plug-example
	Names  []string        `json:"names,omitempty"`  // only-of: the parts to keep; takes-fx

	// Conduct is what a question of making a set ready for an engine
	// carries (conduct.go).
	Conduct *Conduct `json:"conduct,omitempty"`
	// Play is what a question of playing notes carries (ahead.go).
	Play *Play `json:"play,omitempty"`
}

// Answer is the answer to one: Error, or what was asked for.
type Answer struct {
	Error       string            `json:"error,omitempty"`
	Wire        int               `json:"wire,omitempty"`      // with a description
	Interface   int               `json:"interface,omitempty"` // with a description: the module's
	Can         []string          `json:"can,omitempty"`       // with a description
	Description *lang.Description `json:"description,omitempty"`
	Reading     *lang.Reading     `json:"reading,omitempty"`
	Mistakes    []lang.Mistake    `json:"mistakes,omitempty"`
	Notes       *score.Part       `json:"notes,omitempty"`
	Edits       []lang.Edit       `json:"edits,omitempty"`
	Entries     []lang.Entry      `json:"entries,omitempty"` // sounds, presets, plan-drums
	Names       []string          `json:"names,omitempty"`   // fx-names; a grid's words, parts
	Text        string            `json:"text,omitempty"`    // code a call gives, or what it says
	Yes         bool              `json:"yes,omitempty"`     // varies; and whether a call that reports it could be done
	Grid        *lang.Grid        `json:"grid,omitempty"`
	Counts      []int             `json:"counts,omitempty"` // the numbers a call gives, in its order
	Ints        []int             `json:"ints,omitempty"`   // take-code: how hard each note is played
	Takes       []lang.KeptTake   `json:"takes,omitempty"`
	Taken       []lang.Taken      `json:"taken,omitempty"` // takes-fx
	Drums       *lang.DrumNames   `json:"drums,omitempty"`
	Conducted   *Conducted        `json:"conducted,omitempty"`
	Given       *lang.Given       `json:"given,omitempty"` // until
}

// Reply is a reader's answer to the question in q, as JSON: what a
// module's susynth_call gives back. A question that is not read, is not
// known, or is one the reader does not answer gets an Answer with an
// Error; so does a reader that panics.
func Reply(r lang.Reader, q []byte) (out []byte) {
	fail := func(text string) []byte {
		b, _ := json.Marshal(Answer{Error: text})
		return b
	}
	defer func() {
		if p := recover(); p != nil {
			out = fail(fmt.Sprint("the reader stopped: ", p))
		}
	}()
	ask, err := readQuestion(q)
	if err != nil {
		return fail("the question is not read: " + err.Error())
	}
	if ask.Effects != nil {
		names := ask.Effects
		songmodel.EffectNames = func() []string { return names }
	}
	checker, checks := r.(lang.Checker)
	writer, writes := r.(lang.PartWriter)
	catalog, shows := r.(lang.Catalog)
	shelf, shelves := r.(lang.Shelf)
	fx, namesFX := r.(lang.FXNamer)
	site, sites := r.(lang.SiteWriter)
	varier, varies := r.(lang.Varier)
	stepper, steps := r.(lang.Stepper)
	notes, writesNotes := r.(lang.NoteWriter)
	keeper, keeps := r.(lang.TakeKeeper)
	mover, moves := r.(lang.PartMover)
	solo, solos := r.(lang.Soloist)
	exampler, examples := r.(lang.Exampler)
	starter, starts := r.(lang.Starter)
	drummer, drums := r.(lang.DrumNamer)
	helper, helps := r.(lang.Helper)
	planDrummer, plansDrums := r.(lang.PlanDrummer)
	var a Answer
	switch {
	case ask.Ask == AskDescribe:
		if t, ok := lang.As[lang.AskedBy](r); ok {
			t.AskedBy(max(ask.Interface, 1), ask.Knows)
		}
		d := r.Describe()
		a.Wire, a.Interface, a.Description = Wire, Interface, &d
		if checks {
			a.Can = append(a.Can, CanCheck)
		}
		if writes {
			a.Can = append(a.Can, CanWrite)
		}
		for _, c := range []struct {
			can string
			has bool
		}{{CanCatalog, shows}, {CanShelf, shelves}, {CanFXNames, namesFX}, {CanSite, sites}, {CanVary, varies},
			{CanSteps, steps}, {CanNotes, writesNotes}, {CanTakes, keeps}, {CanParts, moves}, {CanSolo, solos}, {CanExample, examples}, {CanStart, starts}, {CanDrums, drums}, {CanHelp, helps}, {CanPlanDrums, plansDrums}} {
			if c.has {
				a.Can = append(a.Can, c.can)
			}
		}
		if _, ok := lang.As[lang.Conductor](r); ok {
			a.Can = append(a.Can, CanConduct)
		}
		if _, ok := lang.As[lang.Expander](r); ok {
			a.Can = append(a.Can, CanExpand)
		}
		if _, ok := lang.As[lang.SetTeller](r); ok {
			a.Can = append(a.Can, CanTell)
		}
		if _, ok := lang.As[lang.SetWriter](r); ok {
			a.Can = append(a.Can, CanSets)
		}
		if _, ok := lang.As[lang.EffectTaker](r); ok {
			a.Can = append(a.Can, CanTakesFX)
		}
		if _, ok := lang.As[lang.NotePlayer](r); ok {
			a.Can = append(a.Can, CanPlay)
		}
	case ask.Ask == AskRead:
		got := r.Read(ask.Code)
		a.Reading = &got
	case ask.Ask == AskMistakes && checks:
		a.Mistakes = checker.Mistakes(ask.Code)
	case ask.Ask == AskHints && checks:
		a.Mistakes = checker.Hints(ask.Code)
	case ask.Ask == AskAimless && checks:
		a.Mistakes = checker.Aimless(ask.Code)
	case ask.Ask == AskPartNotes && writes:
		notes, err := writer.PartNotes(ask.Code, ask.Part)
		if err != nil {
			return fail(err.Error())
		}
		a.Notes = &notes
	case ask.Ask == AskWritePart && writes && ask.Notes != nil:
		edits, err := writer.WritePart(ask.Code, ask.Part, *ask.Notes)
		if err != nil {
			return fail(err.Error())
		}
		a.Edits = edits
	case ask.Ask == AskSounds && shows:
		a.Entries = catalog.Sounds()
	case ask.Ask == AskSampleExample && shows:
		a.Text = catalog.SampleExample(ask.Name)
	case ask.Ask == AskAliasExample && shows:
		a.Text = catalog.AliasExample(ask.Name)
	case ask.Ask == AskInstrumentExample && shows:
		a.Text = catalog.InstrumentExample(ask.Name, ask.Drums)
	case ask.Ask == AskBuiltinExample && shows:
		a.Text = catalog.BuiltinExample(ask.Name)
	case ask.Ask == AskFirstSet && shows:
		a.Text = catalog.FirstSet()
	case ask.Ask == AskPresets && shelves:
		a.Entries = shelf.Presets()
	case ask.Ask == AskPlanDrums && plansDrums:
		a.Entries, a.Text = planDrummer.PlanDrums()
	case ask.Ask == AskFXNames && namesFX:
		a.Names = fx.FXNames()
	case ask.Ask == AskSite && sites:
		a.Text = site.Site()
	case ask.Ask == AskForSite && sites:
		a.Text, a.Mistakes = site.ForSite(ask.Code)
	case ask.Ask == AskVaries && varies:
		a.Yes = varier.Varies(ask.Code)
	case ask.Ask == AskVary && varies:
		a.Text, a.Mistakes = varier.Vary(ask.Code)

	case ask.Ask == AskGrid && steps:
		g := stepper.Grid(ask.Code, ask.Part)
		a.Grid = &g
	case ask.Ask == AskGridDoubled && steps && ask.Grid != nil:
		a.Names = stepper.GridDoubled(*ask.Grid)
	case ask.Ask == AskGridHalved && steps && ask.Grid != nil:
		a.Names, a.Yes = stepper.GridHalved(*ask.Grid)
	case ask.Ask == AskGridNotesBefore && steps && ask.Grid != nil:
		before, all := stepper.GridNotesBefore(*ask.Grid, ask.N)
		a.Counts = []int{before, all}

	case ask.Ask == AskTypeNotes && writesNotes:
		a.Edits, a.Yes = notes.TypeNotes(ask.Code, ask.Line, ask.Col, ask.Ints)
	case ask.Ask == AskSlideNotes && writesNotes:
		a.Edits, a.Text, a.Yes = notes.SlideNotes(ask.Code, ask.Line, ask.From, ask.To)
	case ask.Ask == AskTranspose && writesNotes:
		edits, n, err := notes.Transpose(ask.Code, ask.First, ask.Last, ask.N)
		if err != nil {
			return fail(err.Error())
		}
		a.Edits, a.Counts = edits, []int{n}
	case ask.Ask == AskNoteAt && writesNotes:
		var index int
		a.Names, index, a.Text, a.Yes = notes.NoteAt(ask.Code, ask.Line, ask.Col)
		a.Counts = []int{index}
	case ask.Ask == AskNoteCount && writesNotes:
		a.Counts = []int{notes.NoteCount(ask.Code, ask.Part)}
	case ask.Ask == AskFreeName && writesNotes:
		a.Text = notes.FreeName(ask.Code, ask.Name)
	case ask.Ask == AskScaleCode && writesNotes:
		a.Text = notes.ScaleCode(ask.Name, ask.Label, ask.Ints)
	case ask.Ask == AskChordsCode && writesNotes:
		a.Text = notes.ChordsCode(ask.Name, ask.Label, ask.Chords)

	case ask.Ask == AskTakeLimits && keeps:
		steps, bars, voices := keeper.TakeLimits()
		a.Counts = []int{steps, bars, voices}
	case ask.Ask == AskTakeBars && keeps:
		a.Counts = []int{keeper.TakeBars(ask.Beats, ask.Bar)}
	case ask.Ask == AskTakeCode && keeps:
		var lost int
		a.Text, a.Ints, lost = keeper.TakeCode(ask.Hand, ask.N, ask.Bar)
		a.Counts = []int{lost}
	case ask.Ask == AskTakeNotes && keeps:
		a.Counts = []int{keeper.TakeNotes(ask.Code)}
	case ask.Ask == AskKeptTakes && keeps:
		var now int
		a.Takes, now = keeper.KeptTakes(ask.Code, ask.Part)
		a.Counts = []int{now}
	case ask.Ask == AskAddTake && keeps:
		edits, n, err := keeper.AddTake(ask.Code, ask.Part, ask.Take, ask.Ints, ask.Len)
		if err != nil {
			return fail(err.Error())
		}
		a.Edits, a.Counts = edits, []int{n}
	case ask.Ask == AskUseTake && keeps:
		edits, err := keeper.UseTake(ask.Code, ask.Part, ask.N)
		if err != nil {
			return fail(err.Error())
		}
		a.Edits = edits

	case ask.Ask == AskLift && moves:
		a.Text, a.Yes = mover.Lift(ask.Code, ask.Part)
	case ask.Ask == AskFitIn && moves:
		a.Text = mover.FitIn(ask.Code, ask.Into)
	case ask.Ask == AskUses && moves:
		a.Names = mover.Uses(ask.Code, ask.Part)
	case ask.Ask == AskAlone && moves:
		a.Text, a.Names, a.Yes = mover.Alone(ask.Code, ask.Before, ask.Part)
	case ask.Ask == AskPlugExample && moves:
		a.Text = mover.PlugExample(ask.Name, ask.Effect, ask.Plug, ask.Preset)

	case ask.Ask == AskApart && solos:
		a.Yes = solo.Apart(ask.Code)
	case ask.Ask == AskOnly && solos:
		a.Text = solo.Only(ask.Code, ask.N)
	case ask.Ask == AskOnlyOf && solos:
		a.Text, a.Yes = solo.OnlyOf(ask.Code, ask.N, ask.Names)
	case ask.Ask == AskHelp && helps:
		a.Entries = helper.Help()
	case ask.Ask == AskStarters && starts:
		version, sets := starter.Starters()
		a.Counts, a.Entries = []int{version}, sets
	case ask.Ask == AskDrumNames && drums:
		d := drummer.DrumNames()
		a.Drums = &d
	case ask.Ask == AskExample && examples:
		a.Text = exampler.Example(ask.Label, ask.Name)
	default:
		if t, ok := lang.As[lang.EffectTaker](r); ok && ask.Ask == AskTakesFX {
			a.Taken = t.TakesEffects(ask.Names)
		} else if known, err := play(r, ask, &a); err != nil {
			return fail(err.Error())
		} else if !known && !conduct(r, ask, &a) {
			return fail("this reader does not answer " + fmt.Sprintf("%q", ask.Ask))
		}
	}
	if ask.Ask == AskDescribe && ask.Interface == 0 || len(a.Takes) > 0 { // who says no interface is 2.0.x; and of the takes it is not known who asks
		out, err = writeOlder(a)
	} else {
		out, err = writeAnswer(a)
	}
	if err != nil {
		return fail("the answer is not written: " + err.Error())
	}
	return out
}
