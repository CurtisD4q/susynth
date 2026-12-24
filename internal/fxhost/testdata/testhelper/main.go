// Command testhelper is an effects helper for the tests of
// internal/fxhost: it serves the effects compiled into susynth, and a few
// of its own that halve the sound, follow a sidechain, never answer, or
// end the program.
package main

import (
	"os"
	"slices"
	"time"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
)

type own struct {
	name string
	gain float64
	key  []float32
}

func (o *own) Set(opts map[string]float64) {
	if g, ok := opts["gain"]; ok {
		o.gain = g
	}
}
func (o *own) KillDelay() float64   { return o.gain * 10 }
func (o *own) SetKey(key []float32) { o.key = key }
func (o *own) Process(out, in []float32) {
	switch o.name {
	case "test_crash":
		os.Exit(3)
	case "test_hang":
		time.Sleep(time.Hour)
	case "test_key": // the sidechain, where there is one; silence where not
		for i := range out {
			out[i] = 0
			if o.key != nil {
				out[i] = o.key[i]
			}
		}
		return
	}
	for i, x := range in {
		out[i] = float32(float64(x) * o.gain)
	}
}

type tests struct{}

var names = []string{"test_crash", "test_half", "test_hang", "test_key"}

func (tests) Names() []string           { return names }
func (tests) DefaultMix(string) float64 { return 0.25 }
func (tests) FromHz(_ string, o map[string]float64) {
	if hz, ok := o["hz"]; ok { // a made-up rule, to see it is the helper that applies it
		delete(o, "hz")
		o["gain"] = hz / 1000
	}
}
func (tests) New(name string, _ float64, o map[string]float64) fx.Unit {
	if !slices.Contains(names, name) {
		return nil
	}
	u := &own{name: name, gain: 0.5}
	u.Set(o)
	return u
}

func main() {
	if err := fxhelp.Serve(fx.Join(tests{}, synth.Effects{}), os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
