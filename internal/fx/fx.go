// Package fx is the one way the engine reaches an effect a chain or a bus
// goes through by a comment (// keys through reverb room 0.8). It holds no
// effect: a Source makes them, and the engine asks nothing else of one, so
// that the effects can come from outside the program.
//
// The effects the program has today are compiled in (internal/synth) and
// are to move out, into a module that runs them as a program of its own.
// This is the line they cross.
package fx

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

// Source makes effects.
type Source interface {
	// New is the effect called name at sample rate sr with options o, or
	// nil where the source has none of that name.
	New(name string, sr float64, o map[string]float64) Unit
	// Names are the effects it has, sorted.
	Names() []string
	// DefaultMix is the mix an effect has unless the set says.
	DefaultMix(name string) float64
	// FromHz turns the options a set gives in Hz into what the source's
	// effects take, in place.
	FromHz(o map[string]float64)
}

// None is the source of a program that has no effects: no name is one.
type None struct{}

func (None) New(string, float64, map[string]float64) Unit { return nil }
func (None) Names() []string                              { return nil }
func (None) DefaultMix(string) float64                    { return 1 }
func (None) FromHz(map[string]float64)                    {}
