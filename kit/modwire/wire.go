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

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
)

// Wire is the form of the questions and answers here. A reader says the
// form it answers in when it describes itself, and susynth refuses one
// that answers in another.
const Wire = 1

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
	AskSite              = "site"               // lang.SiteWriter.Site
	AskForSite           = "for-site"           // lang.SiteWriter.ForSite
	AskVaries            = "varies"             // lang.Varier.Varies
	AskVary              = "vary"               // lang.Varier.Vary
)

// What a reader may answer beyond describe and read.
const (
	CanCheck = "check" // mistakes, hints and aimless
	CanWrite = "write" // part-notes and write-part

	CanCatalog = "catalog"  // lang.Catalog: sounds, the four examples and first-set
	CanShelf   = "shelf"    // lang.Shelf: presets
	CanFXNames = "fx-names" // lang.FXNamer
	CanSite    = "site"     // lang.SiteWriter: site and for-site
	CanVary    = "vary"     // lang.Varier: varies and vary
)

// Question is one question: what is asked, and what the call it stands
// for is given (a set's code, a part's name, a part's notes, the name of
// a sample or an instrument and whether that is drums).
type Question struct {
	Ask   string      `json:"ask"`
	Code  string      `json:"code,omitempty"`
	Part  string      `json:"part,omitempty"`
	Notes *score.Part `json:"notes,omitempty"`
	Name  string      `json:"name,omitempty"`
	Drums bool        `json:"drums,omitempty"`
}

// Answer is the answer to one: Error, or what was asked for.
type Answer struct {
	Error       string            `json:"error,omitempty"`
	Wire        int               `json:"wire,omitempty"` // with a description
	Can         []string          `json:"can,omitempty"`  // with a description
	Description *lang.Description `json:"description,omitempty"`
	Reading     *lang.Reading     `json:"reading,omitempty"`
	Mistakes    []lang.Mistake    `json:"mistakes,omitempty"`
	Notes       *score.Part       `json:"notes,omitempty"`
	Edits       []lang.Edit       `json:"edits,omitempty"`
	Entries     []lang.Entry      `json:"entries,omitempty"` // sounds, presets
	Names       []string          `json:"names,omitempty"`   // fx-names
	Text        string            `json:"text,omitempty"`    // an example, first-set, site, for-site, vary
	Yes         bool              `json:"yes,omitempty"`     // varies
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
	var ask Question
	if err := json.Unmarshal(q, &ask); err != nil {
		return fail("the question is not read: " + err.Error())
	}
	checker, checks := r.(lang.Checker)
	writer, writes := r.(lang.PartWriter)
	catalog, shows := r.(lang.Catalog)
	shelf, shelves := r.(lang.Shelf)
	fx, namesFX := r.(lang.FXNamer)
	site, sites := r.(lang.SiteWriter)
	varier, varies := r.(lang.Varier)
	var a Answer
	switch {
	case ask.Ask == AskDescribe:
		d := r.Describe()
		a.Wire, a.Description = Wire, &d
		if checks {
			a.Can = append(a.Can, CanCheck)
		}
		if writes {
			a.Can = append(a.Can, CanWrite)
		}
		for _, c := range []struct {
			can string
			has bool
		}{{CanCatalog, shows}, {CanShelf, shelves}, {CanFXNames, namesFX}, {CanSite, sites}, {CanVary, varies}} {
			if c.has {
				a.Can = append(a.Can, c.can)
			}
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
	default:
		return fail("this reader does not answer " + fmt.Sprintf("%q", ask.Ask))
	}
	out, err := json.Marshal(a)
	if err != nil {
		return fail("the answer is not written: " + err.Error())
	}
	return out
}
