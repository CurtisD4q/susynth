// The helper of a module that is both a language and effects, as someone else
// would write it: one program that is one or the other, by how it is started.
// Its language is the kit's example that gives notes, and its one effect,
// test_half, halves the sound.
package main

import (
	"context"
	"os"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
	"github.com/CurtisD4q/susynth/kit/langhelp"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

type language struct{ *rounds.Player }

func (l language) Ask(_ context.Context, q []byte) ([]byte, error) {
	return modwire.Reply(l.Player, q), nil
}
func (language) Close() {}

type half struct{}

func (half) Names() []string                                 { return []string{"test_half"} }
func (half) DefaultMix(string) float64                       { return 1 }
func (half) FromHz(string, map[string]float64)               {}
func (half) New(string, float64, map[string]float64) fx.Unit { return half{} }
func (half) Set(map[string]float64)                          {}
func (half) KillDelay() float64                              { return 0 }
func (half) Process(out, in []float32) {
	for i := range in {
		out[i] = in[i] / 2
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == langhelp.Arg {
		langhelp.Serve(func(context.Context, string) (langhelp.Language, error) { return language{rounds.New()}, nil }, os.Stdin, os.Stdout)
		return
	}
	fxhelp.Serve(half{}, os.Stdin, os.Stdout)
}
