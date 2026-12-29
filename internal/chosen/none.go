package chosen

import (
	"errors"

	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Why is why there is no language to read or play a set in: no module of
// one has been added, or the one that has cannot be used. It is nil when
// there is one. A program that is to do something with a set asks this
// first, says what to add, and goes no further.
func Why() error {
	once.Do(choose)
	return why
}

// none stands where a language would, so that what needs none (looking
// after the modules, listing the plug-ins) runs all the same. It reads
// nothing in a set but that it cannot be read.
type none struct{ why error }

func (none) Describe() lang.Description {
	return lang.Description{Name: "none", Title: "no language", Kind: lang.Sound, Version: "0", Extensions: []string{".set"},
		CommentMark: "//", PartWord: "part", MinTempo: 20, MaxTempo: 400}
}

func (n none) Read(string) lang.Reading {
	return lang.Reading{Mistakes: []lang.Mistake{{Text: "there is no language to read this set in: " + n.why.Error()}}}
}

// Start is none's engine. Where there are other languages it is one that plays
// nothing: what holds a language from its start (the editor's sequencer) has it
// until a set in one of those is run. Where there are none it is why.
func (n none) Start(lang.Options) (lang.Player, error) {
	if Else() == nil {
		return nil, n.why
	}
	return &silent{}, nil
}

// silent plays nothing, and takes nothing.
type silent struct{}

func (*silent) Update(code string) error {
	if code != "" {
		return errors.New("there is no language to play this set in")
	}
	return nil
}
func (*silent) SetTempo(float64) error                            { return nil }
func (*silent) AddSample(string, []float32, []float32, int) error { return nil }
func (*silent) Render(int) (lang.Block, error)                    { return lang.Block{}, nil }
func (*silent) Close() error                                      { return nil }

// WaitForBar and Taken are what the sequencer asks of what plays (lang.BarWaiter).
func (*silent) WaitForBar(bool) error { return nil }
func (*silent) Taken() int            { return 0 }

// noRunner is none as the sequencer runs a language.
func noRunner(why error) runner.Runner {
	n := none{why}
	return runner.Conducted(runner.Conduct{Reader: n, Conductor: runner.Plain{Version: "0"}, Engine: n, Refused: func(error) (int, int, string, bool) { return 0, 0, "", false }})
}

// Else is the language that is used where none is named and the main one is not
// there: the first by name of the others. nil where the main one is there, and
// where there is none at all.
func Else() *Language {
	if Why() == nil {
		return nil
	}
	for _, l := range All() {
		if !l.Main {
			return l
		}
	}
	return nil
}
