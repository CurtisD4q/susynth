// Command testhelper is an effects helper for the tests of
// internal/fxhost: it serves a few effects of its own that halve the
// sound, follow a sidechain, answer late or never, or end or freeze the
// program.
package main

import (
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
)

type own struct {
	name string
	gain float64
	key  []float32
	late bool // it has been late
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
	case "test_freeze": // the whole program, until it is let go on
		syscall.Kill(os.Getpid(), syscall.SIGSTOP)
		time.Sleep(50 * time.Millisecond) // it does not stop at once
	case "test_late": // the first time
		if !o.late {
			o.late = true
			time.Sleep(700 * time.Millisecond)
		}
	case "test_hang":
		time.Sleep(time.Hour)
	case "test_line": // what is none of the lines
		os.Stdout.WriteString("so far so good\n")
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

var names = []string{"test_crash", "test_freeze", "test_half", "test_hang", "test_key", "test_late", "test_line"}

func (tests) Names() []string           { return names }
func (tests) DefaultMix(string) float64 { return 0.25 }
func (tests) Times(name string) ([]string, bool) {
	return []string{"hold"}, name == "test_half"
}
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
	if err := fxhelp.Serve(tests{}, os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
