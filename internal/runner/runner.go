// Package runner is what the sequencer asks of the language that plays
// its sets: to start its engines, to make a set ready for them, to share
// it among them, and to say where its notes are written. The sequencer
// (internal/live) keeps what no language owns, and reaches the rest
// through a Runner; Glicol's is internal/glicolrun.
//
// It is wider than lang.Engine, which is all a language has to answer to
// be played. What is here is what playing a set live asks for beside
// that, as the sequencer does it today.
package runner

import "github.com/susynth/susynth-glicol/internal/lang"

// Runner is a language as the sequencer runs it.
type Runner interface {
	// Reader is the language's reader: what a set says is asked of the
	// song model for the set in this language.
	Reader() lang.Reader
	// OwnSound is the name the engine gives a note the language sounds
	// itself.
	OwnSound() string

	// DefaultVersion is the version that plays a set that names none, and
	// VersionOf the one code asks for.
	DefaultVersion() string
	VersionOf(code string) string
	// Start starts so many engines of a version at a tempo, to be heard;
	// StartTrial starts one more that takes every change first.
	Start(o lang.Options, bpm float64, engines int) (Player, error)
	StartTrial(o lang.Options, bpm float64) (Trial, error)
	// Refused reports whether err is the language refusing code (and not
	// its engine failing), and Explain gives a refusal in plain words,
	// with its line.
	Refused(err error) bool
	Explain(code string, err error) (line int, text string, ok bool)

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

// AddSample gives an engine a sample, as frames in two sides at a rate.
type AddSample = func(name string, left, right []float32, rate int) error

// Player is the engines that are heard. Its calls come one at a time,
// from the thread that renders.
type Player interface {
	// Engines is how many engines there are, and how many have code.
	Engines() (have, busy int)
	Close() error
	// Restart forgets the code and starts the clock again.
	Restart() error
	// WaitForBar has new code taken in on a bar line of the player's own
	// clock, or on the next block.
	WaitForBar(wait bool) error
	SetTempo(bpm float64) error
	// HandVoices is how many notes played by hand sound together, and
	// HandNote plays one.
	HandVoices() int
	HandNote(pitch, level float64) bool
	// SetInput has the player ask in for each block's audio input.
	SetInput(in func(dst []float32))
	// UpdateParts takes new code as each engine is to have it. give is
	// asked, for each engine with code, to add the samples its part names
	// that it has not yet: has is the engine's record, which give keeps.
	UpdateParts(parts []string, give func(part string, has map[string]bool, add AddSample) error) error
	// RenameUntilTaken gives parts' sound under other names until the
	// code last given is taken in.
	RenameUntilTaken(names map[string]string)
	// Send sets a number of a part while it plays.
	Send(part string, node, param int, value float64) error
	// Render plays the next frames. The block's lists are the player's
	// own, and are read before the next call.
	Render(frames int) (lang.Block, error)
	// Pending is how many frames are made and not yet read, and
	// NotNumbers how many samples were not numbers and were made silence.
	Pending() int
	NotNumbers() int64
}

// Trial is an engine no one hears, which takes every change first.
type Trial interface {
	// Try gives it code, and with play has it play a moment of it. give
	// is asked to add the samples the code names that it has not yet.
	// The error is a refusal when the language would not take the code.
	Try(code string, play bool, give func(has map[string]bool, add AddSample) error) error
	Close()
}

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
