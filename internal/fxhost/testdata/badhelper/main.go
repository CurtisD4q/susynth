// Command badhelper is an effects helper for the tests of internal/fxhost
// whose effects go wrong inside a block: two give numbers that are not
// numbers, one is listed and cannot be made, which it says why, and one is
// good, to see the others still work beside them.
package main

import (
	"math"
	"os"

	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
)

type own struct {
	name   string
	blocks int
}

func (o *own) Set(map[string]float64) {}
func (o *own) KillDelay() float64     { return 0 }
func (o *own) Process(out, in []float32) {
	o.blocks++
	switch o.name {
	case "bad_nan", "bad_inf":
		if o.blocks > 1 { // asked again after what it gave: the test sees the helper end
			os.Exit(4)
		}
		bad := float32(math.NaN())
		if o.name == "bad_inf" {
			bad = float32(math.Inf(1))
		}
		for i := range out {
			out[i] = in[i]
		}
		out[len(out)/2] = bad
	default:
		for i, x := range in {
			out[i] = x / 2
		}
	}
}

type tests struct{}

var say func(string)

func (tests) Tell(f func(string)) { say = f }

func (tests) Names() []string                   { return []string{"bad_inf", "bad_nan", "bad_none", "good_half"} }
func (tests) DefaultMix(string) float64         { return 1 }
func (tests) FromHz(string, map[string]float64) {}
func (tests) New(name string, _ float64, _ map[string]float64) fx.Unit {
	if name == "bad_none" {
		for range 5 { // too often: a person is shown one a second
			say("no room for\tbad_none,\x1b[31m\nnow")
		}
		return nil
	}
	return &own{name: name}
}

func main() {
	if err := fxhelp.Serve(tests{}, os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
