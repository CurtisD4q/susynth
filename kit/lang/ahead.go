package lang

import (
	"encoding/json"
	"slices"
)

// NotePlayer is a language that gives notes, and gives them ahead of time:
// it is a Reader's ability (As), where an Engine's Player makes sound on
// the thread that renders. The program keeps the time and sounds the
// notes. The language has no clock: it is told how far to work, works out
// what plays before then, and answers. So a set rendered as fast as the
// machine can plays the notes it plays live, and a language that is slow,
// or stops, holds up nothing but its own notes.
//
// It is asked four things: Run this text, give the notes Until a time,
// this Came in, and Stop. One NotePlayer plays one set: the program opens
// another for another, apart from the one that reads for the editor.
//
// # Time
//
// Every time is in seconds, from the start of the set, on the program's
// clock, and never in beats: each part may have a tempo of its own. A time
// is worked out from the set alone, and never from how far a question
// asked: a language that adds up the steps it was asked in is a little out
// after each.
//
// # What has been asked for is settled
//
// A set's notes are the same however they are asked for: in one question
// or a thousand, each asked once or ten times, with any bound on how many
// come at once. Notes that have been asked for are not taken back, so what
// is told (Run, Came, Stop) of a time before the furthest asked for
// happens at the furthest asked for. What is told of a time still to come
// is kept until then: told early or just in time, it plays the same.
// Things told of one time happen in the order they were told in, and
// before the notes at that time.
//
// langtest.CheckNotes holds a language to all of this.
type NotePlayer interface {
	// Run has code play from r.At on. The mistakes are what is wrong with
	// it: with one that is not a Warning the code is not taken, and what
	// plays goes on. An error is a language that cannot answer.
	Run(r Run) ([]Mistake, error)
	// Until gives what plays before the time to and has not been given yet,
	// at most so many events (most; 0: as many as the language gives at
	// once). It is an error before any code has been taken, so that a
	// language that was started again is not mistaken for a silent one.
	Until(to float64, most int) (Given, error)
	// Came tells of something that came in.
	Came(c Came) error
	// Stop ends the part called part at a time, or every part (""). A part
	// that has ended plays again when code is next Run with it in, as new.
	Stop(at float64, part string) error
}

// Run is code to play.
type Run struct {
	Code string `json:"-"` // it crosses as a question's code
	// At is when it is heard from.
	At float64 `json:"at,omitempty"`
	// Afresh forgets what played: every part starts at At, as in a language
	// just opened. Otherwise the code changes what plays, and a part that
	// is in both goes on as its language has it go on. The numbers of notes
	// and effects (Event.ID) then begin again too, and what was open is over,
	// and is not said to end.
	Afresh bool `json:"afresh,omitempty"`
	// Beat is the beat that the program's bars are at at At, counted from 0 at the set's
	// start. Where the tempo has changed since then it is not At by the tempo: a language
	// whose parts are to stay in time with the bars places them by it.
	Beat float64 `json:"beat"`
	// Tempo is the tempo to play at, in beats a minute.
	Tempo float64 `json:"tempo,omitempty"`
	// Samples and Voices are the names the program can play: samples, and
	// its own instruments. A set may name others, which is worth a Warning.
	Samples []string `json:"samples,omitempty"`
	Voices  []string `json:"voices,omitempty"`
	// Lengths are how many seconds the first of Samples last, one after another: those are the
	// person's own, as their files are now. 0 is one whose file does not say. One that has the
	// name of a sample of the language's own is the one that is meant.
	Lengths []float64 `json:"lengths,omitempty"`
}

// Given is an answer to Until.
type Given struct {
	// Events are in the order of their times, none before the last answer's
	// UpTo and all before the time asked for. Those of one time are in the
	// order the language has them, the same each time.
	Events []Event `json:"events,omitempty"`
	// UpTo is the time every event before which has now been given. Short of
	// the time asked for, there is more: some events at UpTo itself may
	// have been given, and the next answer goes on from there. A language
	// may stop short of its own accord, with much to work out. Every
	// answer that stops short gives an event or gets further.
	UpTo float64 `json:"up_to"`
}

// The kinds of Event. A program leaves out a kind it does not know.
const (
	EventNote    = "note"    // a note starts
	EventTempo   = "tempo"   // the tempo to count bars in, from here on
	EventSaid    = "said"    // the code said something (Text)
	EventMistake = "mistake" // something went wrong as it played (Text), and what of the set could go on did

	// What the code does with its sound beyond the notes. They are for what
	// sounds the notes: a language whose notes a program's own voices play
	// may give them, and they are not heard then.
	EventEffect    = "effect"     // an effect opens (Voice is its name): notes play into it by its ID
	EventEffectEnd = "effect-end" // no more plays into the effect ID. It rings on
	EventChange    = "change"     // Options of the note or the effect ID change, from now on

	// What the code sends out of the program (sent.go has what each may hold). The
	// program sends it at the moment that what sounds at At is heard, or does not: a set
	// may be somebody else's, and the person playing says where it may go.
	EventMIDI = "midi" // Bytes, a message to a MIDI device
	EventOSC  = "osc"  // Values, to the OSC address Text
)

// Slide ends the name of an option that says over how many seconds the option
// before it goes to where a change has it: cutoff 80 with cutoff_slide 2. One that
// a note, an effect or a change gives holds for the changes after it too.
const Slide = "_slide"

// Event is one thing a language has happen.
type Event struct {
	At   float64 `json:"at"`
	Kind string  `json:"kind"`
	// Part is the part it is of ("": the set's). Line is the line of the
	// code it is from (0: nowhere known), and From and To the characters of
	// that line (To 0: the whole line). They are of the code last taken
	// when it plays.
	Part string `json:"part,omitempty"`
	Line int    `json:"line,omitempty"`
	From int    `json:"from,omitempty"`
	To   int    `json:"to,omitempty"`

	// A note's: Voice is what plays it, as the language names it. Drum is
	// the drum or sample it strikes ("": it plays a pitch), Pitch its MIDI
	// note (0 is the note 0, and not one that is not said; it is not read of a drum),
	// Level how hard it is played, above 0 and up to 1, and Length
	// how long it is held, in seconds (0 of either: not said). Options are
	// what else the code says of it, for a voice that knows them.
	Voice   string   `json:"voice,omitempty"`
	Drum    string   `json:"drum,omitempty"`
	Pitch   float64  `json:"pitch,omitempty"`
	Level   float64  `json:"level,omitempty"`
	Length  float64  `json:"length,omitempty"`
	Options []Option `json:"options,omitempty"`

	// ID is the number of a note that may be changed, or of an effect: above 0,
	// below 1<<40, and one that nothing else the player gives has. Of an
	// effect's end and a change it is whose. Into is the ID of the effect that a
	// note, or another effect, plays into (0: none), which opened before it in
	// the order given.
	ID   int64 `json:"id,omitempty"`
	Into int64 `json:"into,omitempty"`

	// A tempo's: in beats a minute, and Beats how many of them a bar has from
	// here on (0: not said, and it goes on as it was).
	Tempo float64 `json:"tempo,omitempty"`
	Beats float64 `json:"beats,omitempty"`

	Text string `json:"text,omitempty"` // what was said, or went wrong, or an OSC address

	// Absent is Mistake.Absent, of a mistake that was said as the set was taken. It is the
	// program's own note, and a language gives none.
	Absent bool `json:"-"`

	// Port is where the code would have what it sends go: a MIDI port by its name, or
	// for OSC a "host:port" ("": it does not say). It is a wish, and the program decides.
	Port   string  `json:"port,omitempty"`
	Bytes  []int   `json:"bytes,omitempty"`  // one whole MIDI message, the status first
	Values []Value `json:"values,omitempty"` // the arguments of an OSC message
}

// MarshalJSON writes a note that strikes no drum with its Pitch, though that is 0: it
// is the lowest key of MIDI's, and what is not written has not been said.
func (e Event) MarshalJSON() ([]byte, error) {
	type event Event
	if e.Kind != EventNote || e.Drum != "" || e.Pitch != 0 {
		return json.Marshal(event(e))
	}
	return json.Marshal(struct {
		event
		Pitch float64 `json:"pitch"`
	}{event: event(e)})
}

// Option is what the code gives a note by name: a number (cutoff 80), or a text
// (vowel a). Who does not know its Type leaves the option out, and does not read
// it as a number.
type Option struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	// Type is "" for a number, which is Value, and OptionText for a text, Text. As
	// with a cue's Value, one with a Text and no Type is a text too.
	Type string `json:"type,omitempty"`
	Text string `json:"text,omitempty"`
}

// OptionText is the Type of an Option that is a text.
const OptionText = "text"

// Number is the option's number, and whether it is one.
func (o Option) Number() (float64, bool) { return o.Value, o.Type == "" && o.Text == "" }

// The kinds of thing that Came in.
const (
	CameCue     = "cue"     // a named moment, from another program or the person
	CameNote    = "note"    // a key, from a MIDI device
	CameControl = "control" // a knob, a fader or a pedal of one
)

// Came is something that came in from outside, at a time. A language
// leaves alone what it has no use for, and a kind it does not know.
type Came struct {
	At   float64 `json:"at"`
	Kind string  `json:"kind"`
	// Name is what a cue is called, or the device a key or a knob is on.
	Name string `json:"name,omitempty"`
	// Values are what a cue came with.
	Values []Value `json:"values,omitempty"`
	// Channel, from 1, and Number are a key's or a knob's: the MIDI note or
	// the controller. Level is how hard the key was struck, from above 0 to
	// 1 (0: it was let go), or where the knob is, from 0 to 1.
	// Both cross though they are 0, which each can be.
	Channel int     `json:"channel,omitempty"`
	Number  int     `json:"number"`
	Level   float64 `json:"level"`
}

// Value is a number, or a text where Text is not "", but where Type says what it is: as
// an Option is.
type Value struct {
	Number float64 `json:"number,omitempty"`
	Text   string  `json:"text,omitempty"`
	Type   string  `json:"type,omitempty"` // "", or one of these
}

// Known reports whether its Type is one of those here.
func (v Value) Known() bool {
	return slices.Contains([]string{"", ValueInt, ValueText, ValueTrue, ValueFalse}, v.Type)
}

// The Types of a Value. Who does not know the Type of one leaves out the whole event, or
// the whole cue that came in, and never reads it as a number.
const (
	ValueInt   = "int"   // Number, which is whole
	ValueText  = "text"  // Text, though it may be ""
	ValueTrue  = "true"  // neither
	ValueFalse = "false" // neither
)
