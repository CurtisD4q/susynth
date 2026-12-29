// Package fx is the one way the engine reaches an effect a chain or a bus
// goes through by a comment (// keys through reverb room 0.8). It holds no
// effect: a Source makes them, and the engine asks nothing else of one, so
// that the effects can come from outside the program.
//
// The effects the program has today are compiled in (internal/synth) and
// are to move out, into a module that runs them as a program of its own.
// This is the line they cross.
package fx

import "slices"

// Unit is one effect as it runs. Time options reach it in seconds.
type Unit interface {
	// Set gives it options (when it is made, and again by control): only
	// the options present change.
	Set(o map[string]float64)
	// Process writes the effect's sound for the interleaved stereo block
	// in to out (which it overwrites).
	Process(out, in []float32)
	// KillDelay is how long the effect lives on after its sounds are
	// gone, in seconds.
	KillDelay() float64
}

// Keyed is a Unit that can be given a sidechain: the sound it judges by,
// for the next block it processes, while it still works on its input.
type Keyed interface {
	SetKey(key []float32)
}

// Releaser is a Unit that is told when it is done with: it is asked nothing after that,
// and what it holds can be used for another.
type Releaser interface {
	Release()
}

// Source makes effects.
type Source interface {
	// New is the effect called name at sample rate sr with options o, or
	// nil where the source has none of that name.
	New(name string, sr float64, o map[string]float64) Unit
	// Names are the effects it has, sorted.
	Names() []string
	// DefaultMix is the mix an effect has unless the set says.
	DefaultMix(name string) float64
	// FromHz turns the options a set gives in Hz into what the effect
	// called name takes, in place.
	FromHz(name string, o map[string]float64)
}

// Timed is a Source that says which options of an effect are times. A set gives those in
// beats, and the effect is given them in seconds; any other it is given as the set has it.
type Timed interface {
	// Times are those of the effect called name; said is false where the source does
	// not know, and BeatTimes hold.
	Times(name string) (options []string, said bool)
}

// BeatTimes are the options that are times of an effect whose source does not say.
var BeatTimes = []string{"phase", "decay", "max_phase", "attack", "release"}

// TimesOf are the options of an effect of s that are times.
func TimesOf(s Source, name string) []string {
	if t, ok := s.(Timed); ok {
		if options, said := t.Times(name); said {
			return options
		}
	}
	return BeatTimes
}

// Teller is a Source that has something to say, now and then, to the person
// playing: why it made no effect, for one. An effects helper gives it a way
// (kit/fxhelp), and what it says is shown as a warning, with the module's
// name before it. It is one line of plain words.
type Teller interface {
	Tell(say func(text string))
}

// None is the source of a program that has no effects: no name is one.
type None struct{}

func (None) New(string, float64, map[string]float64) Unit { return nil }
func (None) Names() []string                              { return nil }
func (None) DefaultMix(string) float64                    { return 1 }
func (None) FromHz(string, map[string]float64)            {}

// Join is the sources as one: an effect is the first source's that has
// one of that name, and is made, mixed and given its options as that
// source does.
func Join(sources ...Source) Source { return joined(sources) }

type joined []Source

// of is the source that has an effect called name, or None.
func (j joined) of(name string) Source {
	for _, s := range j {
		if slices.Contains(s.Names(), name) {
			return s
		}
	}
	return None{}
}

func (j joined) New(name string, sr float64, o map[string]float64) Unit {
	return j.of(name).New(name, sr, o)
}
func (j joined) DefaultMix(name string) float64           { return j.of(name).DefaultMix(name) }
func (j joined) FromHz(name string, o map[string]float64) { j.of(name).FromHz(name, o) }

func (j joined) Times(name string) ([]string, bool) { return TimesOf(j.of(name), name), true }

func (j joined) Names() []string {
	var out []string
	for _, s := range j {
		for _, n := range s.Names() {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	slices.Sort(out)
	return out
}
