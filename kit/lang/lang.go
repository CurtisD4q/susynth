// Package lang is the one way the program reaches a language a set is
// written in. Whatever plays a set (Glicol today) answers the calls here,
// and the editor, the commands and the engine ask nothing else of it, so
// that a second language is a second answer and not a second program.
//
// # Two halves
//
// A language has two halves, which may be two files of a module:
//
//   - a Reader, which reads a set's text: what it is called, where its
//     parts are, what its comments say, what is wrong with it. A Reader
//     that is also a PartWriter turns notes back into the language's code.
//   - an Engine, which plays it: it starts a Player, which is given the
//     code and gives back each block's sound, or its notes, or both.
//
// A language that makes no sound of its own has no Engine: its Reader is
// also a NotePlayer (ahead.go), which gives its notes ahead of time.
//
// # What a language does not do
//
// A song's sections, its mix, its plug-ins, its chords and its takes are
// written in a set's comments and read by the program, the same in every
// language (kit/score, kit/songmodel). A language only hands over its
// comments, each without its mark.
//
// # Words
//
// Here a voice of a set is a part, whatever its language calls one (a
// chain in Glicol, a live_loop in Sonic Pi). The engine and the editor
// still say chain, from when Glicol was the one language, and are to say
// part too.
//
// # Plain data
//
// Every call here takes and gives plain data: numbers, text, lists of
// them, and structs of those. No call takes a function, a map, a pointer
// or another interface (a Player, which Start gives, is the one handle).
// That is so each call can be made of a language in a WebAssembly file as
// it is of one compiled in, unchanged. plain_test.go holds every type here
// to it.
package lang

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/kit/score"
)

// Kind is where a language's sound comes from.
type Kind string

const (
	// Sound: its engine makes every sample, a buffer for each part.
	Sound Kind = "sound"
	// Notes: it sends timed notes, and the program's own voices (samples,
	// instruments, plug-ins) sound them.
	Notes Kind = "notes"
)

// Description is what a language says of itself, once.
type Description struct {
	Name     string   `json:"name"` // one lower-case word: glicol
	Kind     Kind     `json:"kind"`
	Version  string   `json:"version"`  // the version that plays a set that names none
	Versions []string `json:"versions"` // every version a set can ask for; none: only Version
	// Extensions are the endings of its files, each with its dot (.glicol):
	// a set's language is chosen by them.
	Extensions []string `json:"extensions"`
	// CommentMark starts a comment that runs to its line's end (//, #, --). A
	// language that has none of these does not fit: the program writes such lines.
	CommentMark string `json:"comment_mark"`
	// PartWord is what it calls a part (chain, loop), for what is said to
	// the person of a set in it.
	PartWord string `json:"part_word"`
	// Title is its name as it is written for a person (Glicol, Sonic Pi).
	// None: Name serves.
	Title string `json:"title"`
	// NotesWord is what it calls the place a part's notes are written
	// (seq), when it has a word for one. None: the program says "notes".
	NotesWord string `json:"notes_word"`
	// Groups are the groups its own sounds are listed in (Word.Group, a
	// Catalog's Entry.Group), in the order to show them, each with a line
	// about it. A group it does not name is shown after these, with none.
	Groups []Group `json:"groups"`
	// MinTempo and MaxTempo are the tempos it can play, in beats a minute.
	MinTempo float64 `json:"min_tempo"`
	MaxTempo float64 `json:"max_tempo"`
	// StartTempo is the tempo of a set that names none, in its code or in a line of the
	// program's (# bpm 90). 0: the program's own.
	StartTempo float64  `json:"start_tempo,omitempty"`
	Words      []Word   `json:"words"`  // what the editor completes and explains
	Cannot     []string `json:"cannot"` // what it cannot do, said for the person
}

// UnmarshalJSON reads a Description as modules before interface 1 wrote it too:
// CommentMark, where it is comment_mark now. What has one word in its name is read
// in capitals and in small letters by encoding/json itself.
func (d *Description) UnmarshalJSON(b []byte) error {
	type plain Description // with none of its methods
	var was struct {
		CommentMark, PartWord, NotesWord string
		MinTempo, MaxTempo               float64
	}
	if err := json.Unmarshal(b, &was); err != nil {
		return err
	}
	p := plain{CommentMark: was.CommentMark, PartWord: was.PartWord, NotesWord: was.NotesWord, MinTempo: was.MinTempo, MaxTempo: was.MaxTempo}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*d = Description(p)
	return nil
}

// Titled is its name for a person: Title, or Name when it gives none.
func (d Description) Titled() string {
	if d.Title != "" {
		return d.Title
	}
	return d.Name
}

// Group is a group of a language's sounds, and a line about it.
type Group struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

// Word is a word of the language: what is typed, the group the Sounds page
// lists it in, and a line about it.
type Word struct {
	Text  string `json:"text"`
	Group string `json:"group"`
	About string `json:"about"`
}

// Reading is what a set's text says, as far as its language knows.
type Reading struct {
	Parts    []Part    `json:"parts"`
	Comments []Comment `json:"comments"`
	Tempo    float64   `json:"tempo"`   // the tempo the code itself sets; 0: it sets none
	Samples  []string  `json:"samples"` // the samples it names, each once, in order
	Input    bool      `json:"input"`   // it plays the audio input
	Mistakes []Mistake `json:"mistakes"`
}

// Part is one voice of a set, by whatever name its language has for one (a
// chain in Glicol, a live_loop in Sonic Pi): its name and its lines, from
// 1. Heard is whether it reaches the output, and so has a track.
type Part struct {
	Name  string `json:"name"`
	First int    `json:"first"`
	Last  int    `json:"last"`
	Heard bool   `json:"heard"`
}

// Comment is a comment with a line to itself: its line, from 1, and what
// it says after its mark.
type Comment struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Mistake is something wrong in the text: its line, from 1 (0: the whole
// set), the characters it is at (To 0: the whole line), and what to say.
// Warning is one the set still plays with. Absent is a Warning that is no fault
// of the set's: it names a sound of the language's own that is left out here,
// and not one that nobody has. A check warns of it, and the set passes.
type Mistake struct {
	Line    int    `json:"line"`
	From    int    `json:"from"`
	To      int    `json:"to"`
	Text    string `json:"text"`
	Warning bool   `json:"warning"`
	Absent  bool   `json:"absent,omitempty"`
}

// Reader is the half of a language that reads text. Read is asked often,
// of the same text and of text one key apart: it must be quick, give the
// same answer for the same text, and never fail, whatever it is given.
type Reader interface {
	Describe() Description
	Read(code string) Reading
}

// Checker is a Reader that says more of a set than Read does: what its
// comments ask for that cannot be done, and what is done but not as it may
// seem. Read is asked at every key and must be quick; these are asked when
// a set is checked. A language without them has only Read's mistakes.
type Checker interface {
	// Mistakes are what the set says that cannot be done: something is
	// left out for each.
	Mistakes(code string) []Mistake
	// Hints are what is done, but not as it may seem: nothing is left out.
	Hints(code string) []Mistake
	// Aimless are the lines that are read, and aimed at nothing the set
	// has. The set plays all the same.
	Aimless(code string) []Mistake
}

// PartWriter is a Reader that also writes notes as its language's code:
// what the piano roll, takes, chords and the score need. PartNotes is the
// notes a part is written with, and WritePart the changes that have it
// play notes instead. What WritePart writes, PartNotes reads back: the
// same notes, each within Near of a beat of where it was.
type PartWriter interface {
	Reader
	PartNotes(code, part string) (score.Part, error)
	WritePart(code, part string, notes score.Part) ([]Edit, error)
}

// Near is how far, in beats, a note written and read back may be from
// where it was: a hundredth of a beat, 5 ms at 120 beats a minute. A
// language need not be able to write every time exactly.
const Near = 0.01

// Edit replaces the lines First to Last of a text (from 1, both counted)
// with Lines. Last one less than First puts Lines in above First, and no
// Lines takes lines out. A change is given as Edits, and not as the whole
// new text, so that the editor keeps its cursor and one undo.
type Edit struct {
	First int      `json:"first"`
	Last  int      `json:"last"`
	Lines []string `json:"lines"`
}

// Apply is code with edits made. Edits are in any order and must not
// overlap; one that names lines code does not have is an error.
func Apply(code string, edits []Edit) (string, error) {
	lines := strings.Split(code, "\n")
	edits = slices.Clone(edits)
	slices.SortFunc(edits, func(a, b Edit) int { return b.First - a.First }) // from the end: earlier lines keep their numbers
	next := len(lines) + 2
	for _, e := range edits {
		if e.First < 1 || e.Last < e.First-1 || e.Last > len(lines) || e.First > len(lines)+1 {
			return "", fmt.Errorf("an edit of lines %d to %d: the text has %d", e.First, e.Last, len(lines))
		}
		if max(e.Last, e.First) >= next {
			return "", fmt.Errorf("two edits both change line %d", max(e.Last, e.First))
		}
		next = e.First
		lines = slices.Replace(lines, e.First-1, e.Last, e.Lines...)
	}
	return strings.Join(lines, "\n"), nil
}

// Engine is the half of a language that plays.
type Engine interface {
	Start(o Options) (Player, error)
}

// Options are what a Player is started with.
type Options struct {
	Version    string // one of the Description's Versions; "": its Version
	SampleRate int    // frames a second: the program's, which the Player makes its sound at
	CacheDir   string // a folder it may keep what is slow to make in; "": none
}

// Player is a language playing: one for each set that sounds. Its calls
// come one at a time, from the thread that renders.
type Player interface {
	// Update takes new code, to play from the next block. An error is what
	// is wrong with the code, to show the person; the code before it plays on.
	Update(code string) error
	SetTempo(bpm float64) error
	// AddSample gives it a sample the code may name, as frames in two
	// sides at sampleRate.
	AddSample(name string, left, right []float32, sampleRate int) error
	// Render plays the next frames. The Block's lists are the Player's own,
	// and are read before the next call.
	Render(frames int) (Block, error)
	Close() error
}

// What follows is what playing live asks for beyond a Player's own calls.
// Each is a thing a Player may also be: a language answers those it needs
// to, and the program asks a Player which it is and offers a person only
// what theirs can do. Glicol's engine answers them all.

// BarWaiter is a Player that can take new code in on a bar line of its own
// clock, so that what is new starts in step with what plays, and not with
// the next block. Taken counts the times new code has been taken in and is
// what plays: with waiting, that is later than Update.
type BarWaiter interface {
	WaitForBar(wait bool) error
	Taken() int
}

// HandPlayer is a Player that sounds notes played by hand, on a keyboard
// or the MIDI device, from the next block. HandVoices is how many sound
// together (0: none now), and HandNote plays one, a MIDI note as hard as
// level (above 0, up to 1), and reports whether it was taken.
type HandPlayer interface {
	HandVoices() int
	HandNote(pitch, level float64) bool
}

// InputTaker is a Player whose code can play the audio input. Before each
// Render it is given that block's input, left and right in turn.
type InputTaker interface {
	TakeInput(in []float32) error
}

// Sender is a Player that takes a number while it plays, without its code
// changing: what a knob, a fader or a message sets. Where the number goes
// is the language's to say, by a part and two counts from 0 (in Glicol,
// the part's node and the node's number). It lasts until the code sets it
// again.
type Sender interface {
	Send(part string, node, param int, value float64) error
}

// Renamer is a Player that can give a part's sound under another name
// until the code it was last given is taken in: a set being mixed out into
// the next keeps its tracks to the sample while its parts are renamed.
type Renamer interface {
	RenameUntilTaken(names []Rename) error
}

// Rename is a part's name, and the name its sound is given under.
type Rename struct{ From, To string }

// Restarter is a Player that can forget its code and start its clock
// again, keeping its tempo and its samples.
type Restarter interface {
	Restart() error
}

// Block is what a Player made of some frames. A Sound language gives each
// heard part's name and its sound, left and right in turn; a Notes
// language gives neither. Either gives the notes that start in the block.
type Block struct {
	Parts []string
	Sound [][]float32
	Notes []Note
	Sent  []Sent // what the parts send out of the program, in order
}

// Sent is a message a part sends (EventMIDI, EventOSC), and the frame of the block it goes on.
type Sent struct {
	Frame int
	Event Event
}

// Note is a note a part played: the frame of the block it starts on, its
// pitch as a MIDI note, and what plays it, as the language names it
// (sawsynth, or a sample's name). Drum is the drum or sample it strikes,
// as the piano roll and MIDI files name it ("": it plays a pitch), and
// Shown what the Tracks pane then says ("": the drum's name). Length is
// how long it sounds in seconds and Level how hard it is played, above 0
// and up to 1; 0 is not said. Line, From and To are where in the code it
// is written, to light it as it plays (Line 0: nowhere known). Sounded is
// that its sound is in the Block already, or is known not to be: the
// program sounds it no second time, and shows it and sends it out as it
// does any other.
type Note struct {
	Part           string
	Frame          int
	Pitch          float64
	Voice          string
	Drum, Shown    string
	Length, Level  float64
	Line, From, To int
	Sounded        bool
}

// Language is both halves of one language.
type Language struct {
	Reader
	Engine
}

// Registry is the languages there are. The program asks it which language
// a file is in; nothing else in the program names one.
type Registry struct{ langs []Language }

// Add puts a language in. A second of the same name, or one that claims a
// file ending another has, is an error.
func (r *Registry) Add(l Language) error {
	if l.Reader == nil {
		return errors.New("a language needs a Reader")
	}
	d := l.Describe()
	if d.Name == "" || len(d.Extensions) == 0 {
		return errors.New("a language needs a name and a file ending")
	}
	for _, have := range r.langs {
		h := have.Describe()
		if h.Name == d.Name {
			return fmt.Errorf("there is a language called %s already", d.Name)
		}
		for _, e := range d.Extensions {
			if slices.Contains(h.Extensions, e) {
				return fmt.Errorf("%s files are %s's already", e, h.Name)
			}
		}
	}
	r.langs = append(r.langs, l)
	return nil
}

// Names are the languages' names, in the order they were added.
func (r *Registry) Names() []string {
	var out []string
	for _, l := range r.langs {
		out = append(out, l.Describe().Name)
	}
	return out
}

// ByFile is the language a file is in, by its ending.
func (r *Registry) ByFile(path string) (Language, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	for _, l := range r.langs {
		if slices.Contains(l.Describe().Extensions, ext) {
			return l, true
		}
	}
	return Language{}, false
}

// ByName is the language called name.
func (r *Registry) ByName(name string) (Language, bool) {
	for _, l := range r.langs {
		if l.Describe().Name == name {
			return l, true
		}
	}
	return Language{}, false
}
