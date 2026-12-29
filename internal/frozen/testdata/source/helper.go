//go:build !wasip1

package main

import (
	"context"
	"os"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/example/rounds/voices"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/langhelp"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// source is the example's voices, that sound a person's own samples too, and a note
// with the vowel "a" a quarter as loud.
type source struct{ voices.Source }

func (source) Tell(say func(string)) { say("voices are here") }

func (s source) Names() voicehelp.Names {
	n := s.Source.Names()
	n.Own = true
	return n
}

// all is what the example's voices can do.
type all interface {
	voicehelp.Voices
	voicehelp.Preparer
	voicehelp.Effects
}

func (s source) Open(rate int) voicehelp.Voices {
	return player{s.Source.Open(rate).(all)}
}

type player struct{ all }

func (p player) Start(ev lang.Event) (voicehelp.Voice, error) {
	for _, o := range ev.Options {
		if o.Name == "vowel" && o.Type == lang.OptionText && o.Text == "a" {
			ev.Level /= 4
		}
	}
	return p.all.Start(ev)
}

// Sample sounds one of the person's as it is, frame by frame.
func (player) Sample(ev lang.Event, s *voicehelp.Sound) (voicehelp.Voice, error) {
	return &own{s: s, level: float32(ev.Level)}, nil
}

type own struct {
	s     *voicehelp.Sound
	at    int
	level float32
}

func (o *own) Make(out []float32) bool {
	right := o.s.Right
	if right == nil {
		right = o.s.Left
	}
	for i := 0; i+1 < len(out) && o.at < len(o.s.Left); i += 2 {
		out[i] += o.s.Left[o.at] * o.level
		out[i+1] += right[o.at] * o.level
		o.at++
	}
	return o.at < len(o.s.Left)
}

// effects are the module's for any set: test_gain, and test_key, which gives the sound it
// listens to.
type effects struct{}

func (effects) Tell(say func(string)) { say("effects are here") }

func (effects) Names() []string { return []string{"test_gain", "test_key"} }
func (effects) DefaultMix(name string) float64 {
	if name == "test_key" {
		return 1
	}
	return 0.5
}
func (effects) Times(name string) ([]string, bool) {
	return []string{"hold"}, name == "test_gain"
}
func (effects) FromHz(_ string, o map[string]float64) {
	if hz, ok := o["hz"]; ok {
		o["gain"] = hz / 1000
	}
}
func (effects) New(name string, rate float64, o map[string]float64) fx.Unit {
	if rate < 8000 {
		return nil
	}
	u := &unit{gain: 1, listens: name == "test_key"}
	u.Set(o)
	return u
}

type unit struct {
	gain    float64
	listens bool
	key     []float32
}

func (u *unit) Set(o map[string]float64) {
	if g, ok := o["gain"]; ok {
		u.gain = g
	}
}
func (u *unit) KillDelay() float64   { return 2 * u.gain }
func (u *unit) SetKey(key []float32) { u.key = key }
func (u *unit) Process(out, in []float32) {
	for i := range out {
		switch {
		case !u.listens:
			out[i] = in[i] * float32(u.gain)
		case u.key != nil:
			out[i] = u.key[i]
		default:
			out[i] = 0
		}
	}
}

func main() {
	in, out := filters(os.Stdin, os.Stdout)
	what := ""
	if len(os.Args) > 1 {
		what = os.Args[1]
	}
	var err error
	switch what {
	case langhelp.Arg:
		err = langhelp.Serve(func(context.Context, string) (langhelp.Language, error) {
			return copyOf{language{rounds.New()}}, nil
		}, in, out)
	case voicehelp.Arg:
		err = voicehelp.Serve(source{}, in, out)
	default:
		err = fxhelp.Serve(effects{}, in, out)
	}
	if err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
}
