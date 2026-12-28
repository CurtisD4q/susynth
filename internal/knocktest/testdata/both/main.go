// The helper of a module that is both a language and effects, as someone else
// would write it: one program that is one or the other, by how it is started.
// Its language is the kit's example that gives notes, and its one effect,
// test_half, halves the sound. It has voices for the notes too (the kit's
// example of those), which susynth asks for where its module.json says so.
package main

import (
	"bytes"
	"context"
	"os"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/example/rounds/voices"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
	"github.com/CurtisD4q/susynth/kit/langhelp"
	"github.com/CurtisD4q/susynth/kit/modwire"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// A set with the comment "# hangs" is taken, and what it plays is never given.
type language struct {
	*rounds.Player
	hangs *bool
}

func (l language) Ask(ctx context.Context, q []byte) ([]byte, error) {
	switch {
	case bytes.Contains(q, []byte(`"ask":"run"`)):
		*l.hangs = bytes.Contains(q, []byte("# hangs"))
	case *l.hangs && bytes.Contains(q, []byte(`"ask":"until"`)):
		<-ctx.Done()
		return nil, ctx.Err()
	}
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
		langhelp.Serve(func(context.Context, string) (langhelp.Language, error) {
			return language{rounds.New(), new(bool)}, nil
		}, os.Stdin, os.Stdout)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == voicehelp.Arg {
		voicehelp.Serve(voices.Source{}, os.Stdin, os.Stdout)
		return
	}
	fxhelp.Serve(half{}, os.Stdin, os.Stdout)
}
