// Package tapstest gives the tests a second language that plays: the kit's
// test language (langtest.Taps), as the sequencer runs a language, with a
// voice. It is in the test's own program, so nothing is built or loaded.
package tapstest

import (
	"fmt"
	"math"
	"strings"

	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// Name is what it is called, and Ending what its files end in.
const Name, Ending = "taps", ".taps"

// Runner is the language as a sequencer runs one. Nothing in a set of it is
// made ready: it plays as it is written.
func Runner() runner.Runner {
	return runner.Conducted(runner.Conduct{Reader: langtest.Taps.Reader, Conductor: plainRoad{}, Engine: beeps{langtest.Taps.Engine},
		Refused: func(err error) (line, col int, text string, ok bool) {
			if err == nil {
				return 0, 0, "", false
			}
			n, _ := fmt.Sscanf(err.Error(), "line %d:", &line)
			_, text, _ = strings.Cut(err.Error(), ": ")
			return line, 0, text, n == 1
		}})
}

type plainRoad struct{}

func (plainRoad) VersionOf(string) string                        { return "1" }
func (plainRoad) OwnSound() string                               { return "tap" }
func (plainRoad) Explain(_ string, _, _ int, said string) string { return said }
func (plainRoad) Failed(_, said string) string                   { return said }
func (plainRoad) Ready(a lang.Asked, _ []lang.Tried) lang.Ready {
	return lang.Ready{Readied: lang.Readied{Made: true, Code: a.Code, Section: a.Section, At: a.At, Key: a.Key}, Played: a.Code}
}
func (plainRoad) Rescore(set, section string, key int, _, at float64, _ lang.Readied, _ float64) lang.Readied {
	return lang.Readied{Made: true, Code: set, Section: section, At: at, Key: key}
}
func (plainRoad) Fresh(_, _ lang.Readied) bool                    { return false }
func (plainRoad) Begun(p lang.Readied, beat float64) lang.Readied { p.At = beat; return p }
func (plainRoad) Steps(lang.Readied, float64) []lang.PartSteps    { return nil }
func (plainRoad) Variant(set string, _ lang.Readied, _ int, _ float64, _ []string, _ int) string {
	return set
}
func (plainRoad) WithOld(code, _ string, _ float64) string { return code }
func (plainRoad) OldNames(heard []string) []string         { return heard }
func (plainRoad) OldPart(string) (string, bool)            { return "", false }
func (plainRoad) Split(code string, engines int, _ []string, _ []int) ([]string, []string, []int) {
	return append([]string{code}, make([]string, engines-1)...), nil, nil
}
func (plainRoad) Samples(string) []lang.SampleUse                 { return nil }
func (plainRoad) RenameSamples(code string, _, _ []string) string { return code }
func (plainRoad) Sings(string, string) []string                   { return nil }
func (plainRoad) Pitches(string, string) []int                    { return nil }
func (plainRoad) Expands(string) bool                             { return false }

// beeps are the notes the language gives, as short tones.
type beeps struct{ lang.Engine }

func (b beeps) Start(o lang.Options) (lang.Player, error) {
	p, err := b.Engine.Start(o)
	if err != nil {
		return nil, err
	}
	return &beeper{tapper: p.(tapper), rate: float64(o.SampleRate), on: map[string]*tone{}}, nil
}

// tapper is what the language's player is.
type tapper interface {
	lang.Player
	lang.BarWaiter
	lang.HandPlayer
	lang.Restarter
}

type tone struct {
	step, phase float64
	left        int // frames
}

type beeper struct {
	tapper
	rate  float64
	parts []string // of the code last given
	on    map[string]*tone
}

func (b *beeper) Update(code string) error {
	if err := b.tapper.Update(code); err != nil {
		return err
	}
	for _, p := range langtest.Taps.Read(code).Parts {
		if b.on[p.Name] == nil {
			b.on[p.Name] = &tone{}
			b.parts = append(b.parts, p.Name)
		}
	}
	return nil
}

func (b *beeper) Restart() error {
	b.parts, b.on = nil, map[string]*tone{}
	return b.tapper.Restart()
}

func (b *beeper) Render(frames int) (lang.Block, error) {
	blk, err := b.tapper.Render(frames)
	if err != nil {
		return blk, err
	}
	for _, name := range b.parts {
		sound, t := make([]float32, 2*frames), b.on[name]
		for i := range frames {
			for _, n := range blk.Notes {
				if n.Part == name && n.Frame == i {
					*t = tone{step: 2 * math.Pi * 440 * math.Pow(2, (n.Pitch-69)/12) / b.rate, left: int(b.rate / 10)}
				}
			}
			if t.left > 0 {
				t.left--
				t.phase += t.step
				v := float32(0.3 * math.Sin(t.phase))
				sound[2*i], sound[2*i+1] = v, v
			}
		}
		blk.Parts, blk.Sound = append(blk.Parts, name), append(blk.Sound, sound)
	}
	return blk, nil
}
