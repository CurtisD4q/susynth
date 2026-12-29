package lang

// What follows is what only some languages can do beyond reading, checking
// and writing a part's notes. Each is an ability a language answers or
// does not, and the program offers a person only what theirs can do. Like
// every call here, each takes and gives plain data, so that it is asked of
// a language in a module as of one compiled in (kit/modwire carries them).
//
// An ability that is asked about a set is given the set's text, and one
// that changes a set gives the change back as line edits (Edit), numbered
// as that text has its lines.

import (
	"encoding/json"

	"github.com/CurtisD4q/susynth/kit/score"
)

// Entry is one thing a language has to show: its name, the group it is
// listed in, what it is, and code that plays it as it is.
type Entry struct {
	Name    string `json:"name"`
	Group   string `json:"group"`
	Desc    string `json:"desc"`
	Example string `json:"example"`
}

// Catalog is a language that shows a person what it has before they have
// written any: its own words with an example of each, the code that plays
// a sample or one of the program's instruments, and the set a new editor
// opens with.
type Catalog interface {
	Sounds() []Entry
	SampleExample(name string) string
	AliasExample(name string) string
	InstrumentExample(name string, drums bool) string
	BuiltinExample(name string) string
	FirstSet() string
}

// Shelf is a language that brings presets: sounds ready to put into a
// set, each a few lines of its code. A preset's example is what goes into
// the set, and its name is not one a person's own preset can take.
type Shelf interface {
	Presets() []Entry
}

// FXNamer is a language that says which of the program's built-in effects
// a set may put a part through by name (it may have words of its own for
// the others).
type FXNamer interface {
	FXNames() []string
}

// EffectTaker is a language that says which effects it takes by name, of those it
// is asked about, whether or not the module that brings them is added: it may have
// words of its own for some. A language without it is asked for its FXNames.
type EffectTaker interface {
	// TakesEffects gives an answer for each of names, in their order.
	TakesEffects(names []string) []Taken
}

// Taken says whether an effect is one that a set can name, and, where it is not,
// what to write instead, in the language's words ("": nothing to say).
type Taken struct {
	Name    string `json:"name"`
	Taken   bool   `json:"taken"`
	Instead string `json:"instead,omitempty"`
}

// AskedBy is a language that is told which interface the susynth has that asks it
// (modwire.Interface), and what it knows beyond that (modwire.Knows), as it is asked
// what it is.
type AskedBy interface {
	AskedBy(number int, knows []string)
}

// SetTeller is a language with more to say of a set's parts than their
// names: what the song model asks of the language of the set it holds.
type SetTeller interface {
	// Missing says why the part called name cannot be named where a part
	// that is heard is wanted, in the language's own words.
	Missing(code, name string) string
	// OwnWords is the part called name as the language's own words have
	// it, for a panel to show; "": nothing is shown.
	OwnWords(code, name string) string
	// Settable reports whether a midi line may set a number of name.
	Settable(code, name string) bool
	// CanKey says why the set's notes cannot be moved by so many
	// semitones, or "" when they can.
	CanKey(code string, semitones int) string
}

// SetWriter is a language that writes whole sets and parts from what no
// language owns: a plan of a song in words (kit/plan reads its text), or
// a song as notes.
type SetWriter interface {
	// FromPlan is a plan, as it is written, as a set, and the part of the
	// plan each of the set's parts is.
	FromPlan(plan string) (code string, parts []PartOf, err error)
	// AddPart is code with one part of the plan written into it, over the
	// part's own lines only when over says so.
	AddPart(code, plan, name string, over bool) (string, []PartOf, error)
	// FromDoc is a song of notes as a set, called title. has are the
	// sampled instruments that are there to play a part, of those
	// DocInstruments says the song could be played with.
	DocInstruments(d score.Doc) []string
	FromDoc(d score.Doc, title string, has []string) string
	// ChordsFor is a new part, called name, that plays a run of chords on
	// what plays names, struck as hits says.
	ChordsFor(name, label, plays, hits string, chords [][]int) string
}

// PlanDrummer is a language with drums of its own, for the plain words a plan
// has for a drum (kick, snare, closed hat). A plan's drum is that, or a
// sample of the person's own; a word there is neither for is refused.
type PlanDrummer interface {
	// PlanDrums are those drums: Name is the word as a plan has it, Desc what
	// plays it, in the language's words, and Example a line that does. others
	// says where to get more sounds than the language has, and is ""
	// where there is nothing to say.
	PlanDrums() (own []Entry, others string)
}

// PartOf says which part of a plan (Of) a part of a set is.
type PartOf struct {
	Part string `json:"part"`
	Of   string `json:"of"`
}

// SiteWriter is a language with a site of its own that plays its sets
// (glicol.org): it writes a set as the site can play it.
type SiteWriter interface {
	Site() string
	ForSite(code string) (text string, notes []Mistake)
}

// Varier is a language whose sets can say that a part plays otherwise on
// every Nth bar, in the language's own code.
type Varier interface {
	// Varies reports whether code has such lines.
	Varies(code string) bool
	// Vary is code with each such part written as its line says, and
	// what could not be.
	Vary(code string) (string, []Mistake)
}

// GridCell is one step.
type GridCell struct {
	Text   string `json:"text"`
	Note   int    `json:"note"`   // 0: a rest, or not a single note
	Locked bool   `json:"locked"` // more than one note, or a ~chain: changed in the code
	// Index is which of the chain's notes it is, from 0 (-1: a rest):
	// what its vel, len and slide lines count by.
	Index  int     `json:"index"`
	Level  float64 `json:"level"`
	Beats  float64 `json:"beats"` // as the set's vel and len lines say; 0: they do not
	Slides bool    `json:"slides"`
	// Line, From and To are where the cell is written: its line, from 1,
	// and its characters, in runes from 0.
	Line int `json:"line"`
	From int `json:"from"`
	To   int `json:"to"`
}

// Grid is a part's steps.
type Grid struct {
	Part  string     `json:"part"`
	Cells []GridCell `json:"cells"`
	Speed float64    `json:"speed"` // times round in a bar
	Drum  bool       `json:"drum"`  // its notes are hits: one is as good as another
	// Why says why the steps cannot be changed here ("": they can).
	Why string `json:"why"`
}

// Words are the grid's steps as the code has them.
func (g Grid) Words() []string {
	out := make([]string, len(g.Cells))
	for i, c := range g.Cells {
		out[i] = c.Text
	}
	return out
}

// CellAt is where cell i is written: its line, and its first column.
func (g Grid) CellAt(i int) (line, col int) { return g.Cells[i].Line, g.Cells[i].From }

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
	TypeNotes(code string, line, col int, notes []int) (edits []Edit, ok bool)
	// SlideNotes has the notes from from to to of a line slide, or not if
	// they did, and says which.
	SlideNotes(code string, line, from, to int) (edits []Edit, said string, ok bool)
	// Transpose moves the notes of the lines first to last by semitones,
	// and gives how many it moved.
	Transpose(code string, first, last, semitones int) ([]Edit, int, error)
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
	Beat     float64 `json:"beat"`
	Note     int     `json:"note"`
	Velocity int     `json:"velocity"`
}

// KeptTake is a take kept in the set: its number, its notes as code (what
// its language writes them as), what it says of their levels and
// lengths, and the lines these are on (0: not said).
type KeptTake struct {
	N       int    `json:"n"`
	Notes   string `json:"notes"`
	Vel     string `json:"vel"`
	Len     string `json:"len"`
	Line    int    `json:"line"`
	VelLine int    `json:"vel_line"`
	LenLine int    `json:"len_line"`
}

// UnmarshalJSON reads a KeptTake as modules before interface 1 wrote it too: VelLine,
// where it is vel_line now.
func (k *KeptTake) UnmarshalJSON(b []byte) error {
	type plain KeptTake
	var was struct{ VelLine, LenLine int }
	if err := json.Unmarshal(b, &was); err != nil {
		return err
	}
	p := plain{VelLine: was.VelLine, LenLine: was.LenLine}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*k = KeptTake(p)
	return nil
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
	AddTake(code, part, take string, vel []int, lenSteps float64) ([]Edit, int, error)
	// UseTake has the part play take n again.
	UseTake(code, part string, n int) ([]Edit, error)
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

// Starter is a language that comes with sets to start from: whole songs
// to play, read and change, which the program puts into a new sets
// folder. Each set is its file's name, ending and all (Name), a line on
// what it is (Desc) and its code (Example). The version counts up when
// the sets are added to, so that a sets folder is given the new ones
// once, and one the person deleted or changed stays as they left it.
type Starter interface {
	Starters() (version int, sets []Entry)
}

// Exampler is a language that has lines of its own code for the places
// where the program explains itself: a pane that has nothing to show yet,
// what is said when a line is missing, the guide. What is shown there is
// the language's, so that the program holds no line of any language.
type Exampler interface {
	// Example is the language's code for a kind of thing (the Example
	// kinds below), about name where the kind takes one. "" where it has
	// none: the program then explains without an example.
	Example(kind, name string) string
}

// Helper is a language that says its own part of the program's help page:
// the language itself, a line of it beside what that line does. A line
// with only its Group is a heading; one with a Name has that (a line of
// code, a key) beside its Desc; one with only a Desc is a line of words.
// Example is not used.
type Helper interface {
	Help() []Entry
}

// The kinds of example a program asks an Exampler for.
const (
	// ExamplePart is one line that makes a part that is heard.
	ExamplePart = "part"
	// ExampleSample is one line that plays the sample called name.
	ExampleSample = "sample"
	// ExampleSampleWord is how the code names the sample called name.
	ExampleSampleWord = "sample-word"
	// ExampleSlices is one line whose notes each play a slice of the
	// sample called name.
	ExampleSlices = "slices"
	// ExampleGuideSet is, for the guide to making a song, the parts that
	// come under a set's comments (a kick that plays the sample 808bd,
	// and a bass), and a line or two on how to read them. Its lines are
	// set in by two spaces, as the guide's are.
	ExampleGuideSet = "guide-set"
	// ExampleGuideTraps is, for the guide, what trips people up that is
	// the language's own: items that begin "  - ", as the guide's do.
	ExampleGuideTraps = "guide-traps"
)

// Abler is a language whose abilities are not all the one value: a
// language that is a module is a Reader, and answers each ability its
// module has with a value of its own. Abilities are those values.
type Abler interface {
	Abilities() []any
}

// As is the language l as the ability T (a Checker, a Catalog), and
// whether it has it: l itself where it answers T, or the one of its
// Abilities that does. The program asks for every ability this way, so
// that a language in a module is asked as one compiled in.
func As[T any](l any) (T, bool) {
	if t, ok := l.(T); ok {
		return t, true
	}
	if a, ok := l.(Abler); ok {
		for _, x := range a.Abilities() {
			if t, ok := x.(T); ok {
				return t, true
			}
		}
	}
	var none T
	return none, false
}
