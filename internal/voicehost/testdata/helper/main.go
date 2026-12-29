// Command helper is the kit's example of voices in a helper of its own, for the
// tests of internal/voicehost, with synths beside them that do what a helper
// must not.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/CurtisD4q/susynth/kit/example/rounds/voices"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

type source struct{ voices.Source }

func (s source) Names() voicehelp.Names {
	n := s.Source.Names()
	n.Voices = append(n.Voices, "dies", "hangs", "freezes", "steady")
	n.Own = true
	return n
}

func (s source) Open(rate int) voicehelp.Voices { return player{s.Source.Open(rate)} }

type player struct{ voicehelp.Voices }

func (p player) Start(ev lang.Event) (voicehelp.Voice, error) {
	switch ev.Voice {
	case "dies":
		fmt.Fprintln(os.Stderr, "no more\x1b[31m of this")
		os.Exit(3)
	case "hangs":
		time.Sleep(time.Hour)
	case "freezes": // the whole program, and all it reads
		freeze()
	case "steady":
		return steady{}, nil
	}
	return p.Voices.Start(ev)
}

// Sample sounds what it was handed as it is, whatever its rate, and of it as many frames as
// the option frames says: a word that is nobody's but this helper's.
func (p player) Sample(ev lang.Event, s *voicehelp.Sound) (voicehelp.Voice, error) {
	t := &tape{left: s.Left}
	for _, o := range ev.Options {
		if o.Name == "frames" {
			t.left = t.left[:min(len(t.left), int(o.Value))]
		}
	}
	return t, nil
}

type tape struct{ left []float32 }

func (t *tape) Make(out []float32) bool {
	n := min(len(out)/2, len(t.left))
	for i, v := range t.left[:n] {
		out[2*i] += v
		out[2*i+1] += v
	}
	t.left = t.left[n:]
	return len(t.left) > 0
}

// steady sounds for ever, always the same.
type steady struct{}

func (steady) Make(out []float32) bool {
	for i := range out {
		out[i] += 0.5
	}
	return true
}

func (steady) Skip(int) bool { return true }

// Effect is the example's, and one of its own: times, the sound times by.
func (p player) Effect(ev lang.Event, after int64) (voicehelp.Effect, error) {
	if ev.Voice == "times" {
		t := &times{by: 1}
		t.Change(ev.Options)
		return t, nil
	}
	return p.Voices.(voicehelp.Effects).Effect(ev, after)
}

type times struct{ by float32 }

func (t *times) Rings() float64 { return 0 }
func (t *times) Change(options []lang.Option) {
	for _, o := range options {
		if o.Name == "by" {
			t.by = float32(o.Value)
		}
	}
}
func (t *times) Process(x []float32) {
	for i := range x {
		x[i] *= t.by
	}
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != voicehelp.Arg {
		os.Exit(2)
	}
	if err := voicehelp.Serve(source{}, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
