// Package runner is what the sequencer asks of the language that plays
// its sets. The sequencer (internal/live) keeps what no language owns,
// and reaches the rest through a Runner: a module's is Conducted.
//
// # What a language that plays is asked for
//
// To be played, a language answers the kit's lang.Engine and no more:
// Start gives a lang.Player, which takes code, a tempo and samples, and
// gives each block's sound. The sequencer's engines are Players it starts
// itself: the ones that are heard, several beside each other on cores of
// their own (Pool), and one more that takes every change first (Trial).
// Both are here, and are the same for every language.
//
// What a Player may also be, the Pool uses where it is: the kit's
// lang.Restarter, lang.BarWaiter, lang.HandPlayer, lang.Sender and
// lang.Renamer, and two of this package's own, which the kit has in
// another shape or not at all: InputAsker and Counter.
//
// # What a language says of its code
//
// The rest of a Runner is the road from a set as it is written to the
// code its engines are given: none of it plays, and all of it is text in
// and text out. It is here, and not among the kit's abilities, because it
// is what playing a set live asks for as the sequencer does it today.
package runner

import "github.com/CurtisD4q/susynth/kit/lang"

// HasVoices reports whether r is a language that gives notes and brings the
// voices that sound them.
func HasVoices(r Runner) bool {
	v, ok := r.(interface{ HasVoices() bool })
	return ok && v.HasVoices()
}

// Runner is a language as the sequencer runs it.
type Runner interface {
	// Reader is the language's reader: what a set says is asked of the
	// song model for the set in this language.
	Reader() lang.Reader
	// Engine is what plays: each engine the sequencer has is one Player
	// of it. VersionOf is the version of it that plays code: the one the
	// code asks for, or the reader's own (its Description's Version).
	Engine() lang.Engine
	VersionOf(code string) string
	// OwnSound is the name the engine gives a note the language sounds
	// itself.
	OwnSound() string
	// Explain gives what a Player said against code (the error of its
	// Update) in plain words, with its line. ok is false for an error
	// that is no refusal of the code: the engine itself failed.
	Explain(code string, err error) (line int, text string, ok bool)
	// Refused is whether err is such a refusal. The language is not asked:
	// the thread that renders may ask this.
	Refused(err error) bool
	// Failed is what to say of code an engine of a version failed on,
	// where said is what the engine said as it did.
	Failed(version, said string) string

	// Prepare makes a set ready to play: each step is tried (try), and one
	// that is refused is left out and said (say; warn: worth a warning).
	// It gives the set as it plays, the code the engines are given, and
	// the parts given voices for notes played by hand.
	Prepare(a Asked, try func(code string) error, say func(text string, warn bool)) (p Prepared, played string, voices []string)
	// Rescore is a set as it plays in another section, from a beat: was
	// is what plays now, whose parts go on (nil: they all begin).
	Rescore(set, section string, key int, bpm, at float64, was Prepared, nextBar float64) Prepared
	// Variant is the code the engines are given for a prepared set in a
	// key, at a tempo.
	Variant(set string, p Prepared, key int, bpm float64, voices []string, buses int) string
	// WithOld is code with a set going out beside it as one code; OldNames
	// the names that set's parts play under, by the names they had; and
	// OldPart the name a part of it had, and whether it is one.
	WithOld(code, old string, oldBPM float64) string
	// Turned is code, the code of p, with each part begun so many beats on
	// from its first note, and by how much of its time round each heard
	// part's steps are moved (nil: code is as it was, as it is for a
	// language that cannot do this).
	Turned(p Prepared, code string, on map[string]float64) (out string, by map[string]float64)
	OldNames(heard []string) map[string]string
	OldPart(part string) (was string, old bool)
	// Split cuts code among so many engines, keeping each part that plays
	// where home has it, and gives where each part is.
	Split(code string, engines int, home map[string]int) (parts []string, homes map[string]int)

	// Expand runs what code carries that is run before the code is read
	// (in Glicol, the JavaScript between ## and #, as glicol.org runs it):
	// it gives the code with each piece's value in its place, what the
	// pieces said, where the places in the code it gives were written
	// (nil: nothing was run), and the samples they asked for from the web.
	// samples are the names a piece may pick a sample from.
	Expand(code string, samples []string) (out string, said []Said, back Places, wants []Want)

	// Samples are the samples code names, each once, with the line each
	// is first on, and RenameSamples code with each called as names says.
	Samples(code string) []SampleUse
	RenameSamples(code string, names map[string]string) string
	// Sings are the words a set gives a part to sing, one a note, and
	// Pitches the notes the part plays, for an instrument to be ready.
	Sings(code, part string) []string
	Pitches(code, part string) []int
}

// WithEngine is r played by another engine: the same language, its code
// read and made ready as r does, and its sound made by e (an engine from
// another module than r's own).
func WithEngine(r Runner, e lang.Engine) Runner { return withEngine{r, e} }

type withEngine struct {
	Runner
	engine lang.Engine
}

func (w withEngine) Engine() lang.Engine { return w.engine }

// Refusal is a refusal of code that no engine made: a sample the code
// names could not be given, or the engine failed on the code and was
// started again. Every Runner's Explain takes it as a refusal that says
// Text.
type Refusal struct{ Text string }

func (r *Refusal) Error() string { return r.Text }

// InputAsker is a Player whose code can play the audio input, and which
// asks for it: in is called for each block the engine makes, to fill one
// block of frames, left and right in turn (nil: silence). The kit's
// lang.InputTaker is given the input before each Render; an engine that
// makes its sound in blocks of its own asks for each as it comes to it.
type InputAsker interface {
	SetInput(in func(dst []float32))
}

// Counter is a Player that makes its sound some frames ahead of what is
// read, and says so: Pending is how many frames are made and not yet
// read (a change made now is heard no sooner), and NotNumbers how many
// samples were not numbers and were made silence.
type Counter interface {
	Pending() int
	NotNumbers() int64
}

// Sayer is a Player whose language says things as it plays, beside its
// sound and its notes: what a set has it say, and what went wrong (a
// lang.EventSaid or a lang.EventMistake each). Said gives those since the
// last asking; it is asked by the thread that renders, and must not wait.
type Sayer interface {
	Said() []lang.Event
}

// Setter is a Player that is told which set the code it is given from here on
// is of, by a number: the same for a set that is run again as it is changed,
// and another for another file. A language that keeps things of a set from one
// run to the next (its loops, its counts, its place) is a new copy for another.
type Setter interface {
	OfSet(set int)
}

// Unheard is a Player that is told when its sound is made for a file and
// not for the ear: nothing is lost then by waiting, and one that asks
// another for its notes waits for them.
type Unheard interface {
	Unheard(unheard bool)
}

// Mixer is a Player that gives its whole sound as one, as its engine
// makes it, with nothing of the program in the way: Mix fills dst with the
// next frames, left and right in turn. It takes the place of Render for
// them, not of the parts it gives.
type Mixer interface {
	Mix(dst []float32) error
}

// Weigher is a Player that says how much memory its engine has, in bytes.
type Weigher interface {
	Memory() uint64
}

// SampleUse is one sample code names, and the first line it is on.
type SampleUse struct {
	Name string
	Line int
}

// Asked is what a set is to be prepared for.
type Asked struct {
	Set     string  // the set as it is written
	Code    string  // its code as the language is to have it
	Section string  // the section playing, "" in a set with none
	Key     int     // the section's key, in semitones
	BPM     float64 // the tempo it plays at
	// At is the beat the section's patterns count from, Before what was
	// playing (nil: nothing), and NextBar the beat a part that changes its
	// voices begins on.
	At, NextBar float64
	Before      Prepared
	// Buses is how many notes played by hand the engines can take at once.
	Buses int
}

// Prepared is a set as its language plays it in a section: the sequencer
// keeps it between runs, and gives it back when the section changes.
type Prepared interface {
	// Code is the set with what its lines have each part play written as
	// the language's own notes.
	Code() string
	// Section is the section it was prepared for, At the beat its parts
	// count from, and Key the key it is in.
	Section() string
	At() float64
	Key() int
	// Fresh reports whether a part of it plays other voices than it did
	// in was, and so begins anew.
	Fresh(was Prepared) bool
	// Begun is the set with its parts counted from a beat.
	Begun(beat float64) Prepared
	// Steps are where each heard part's notes are written, timed at a
	// tempo, to light them as they play.
	Steps(bpm float64) map[string]lang.Steps
}

// AddSample gives an engine a sample, as frames in two sides at a rate
// (lang.Player's AddSample).
type AddSample = func(name string, left, right []float32, rate int) error

// Said is what a piece of code run by Expand said: on its line, and
// whether it is a warning.
type Said struct {
	Line int
	Warn bool
	Text string
}

// Want is a sample code asked for from the web: its name, its address,
// and the line that asks.
type Want struct {
	Name, URL string
	Line      int
}

// Places are where the places in code Expand gave were written.
type Places interface {
	// Line is the line a line of that code was written on.
	Line(line int) int
	// Span is where a part of one line of it (from up to to, with the
	// text there) was written.
	Span(line, from, to int, text string) (int, int, int, string)
}
