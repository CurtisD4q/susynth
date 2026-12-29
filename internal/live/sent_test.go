package live

import (
	"fmt"
	"slices"
	"testing"

	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// sender is an engine whose part a gives a note and begins a MIDI note in its first block, and is silent after.
type sender struct{ blocks int }

var _ lang.BarWaiter = (*sender)(nil)

func (s *sender) Taken() int { return 0 }

func (s *sender) Start(lang.Options) (lang.Player, error)           { return &sender{}, nil }
func (s *sender) Update(string) error                               { return nil }
func (s *sender) SetTempo(float64) error                            { return nil }
func (s *sender) AddSample(string, []float32, []float32, int) error { return nil }
func (s *sender) WaitForBar(bool) error                             { return nil }
func (s *sender) Restart() error                                    { s.blocks = 0; return nil }
func (s *sender) Close() error                                      { return nil }
func (s *sender) Render(n int) (lang.Block, error) {
	b := lang.Block{Parts: []string{"a"}, Sound: [][]float32{make([]float32, 2*n)}}
	if s.blocks++; s.blocks == 1 {
		b.Notes = []lang.Note{{Part: "a", Pitch: 60, Voice: "x"}}
		b.Sent = []lang.Sent{{Frame: 3, Event: lang.Event{Kind: lang.EventMIDI, Part: "a", Bytes: []int{0x91, 64, 90}}}}
	}
	return b, nil
}

// The MIDI notes a language began are ended once when it is gone, or begins afresh; and not again when the sound was
// stopped, which ends them itself.
func TestTheNotesOwedAreSentOnce(t *testing.T) {
	pool := func() *runner.Pool {
		p, err := runner.Start(&sender{}, lang.Options{SampleRate: 48000}, 1)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	for how, want := range map[string][]string{
		"gone":   {"3 [145 64 90]", "0 [129 64 0]", "3 [145 64 90]"},
		"afresh": {"3 [145 64 90]", "0 [129 64 0]", "3 [145 64 90]"},
		"stop":   {"3 [145 64 90]", "3 [145 64 90]"},
	} {
		f := newFeed(language{}, 120)
		f.setVM(pool())
		f.start()
		var got []string
		at := int64(0)
		block := func() {
			f.Chains(at, 100)
			at += 100
			for _, s := range f.Sent() {
				got = append(got, fmt.Sprint(s.Frame, s.Event.Bytes))
			}
		}
		block()
		if ns := f.Notes(); len(ns) != 1 || !ns[0].OwnMIDI {
			t.Errorf("the notes of a set that sends MIDI are %+v", ns)
		}
		block()
		switch how {
		case "gone":
			f.setVM(pool())
		case "afresh":
			f.mu.Lock()
			f.clear = true
			f.mu.Unlock()
		case "stop":
			f.stop()
			block()
			f.start()
		}
		block()
		block()
		f.close()
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", how, got, want)
		}
	}
}
