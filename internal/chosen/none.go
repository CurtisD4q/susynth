package chosen

import (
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

// Start is none's engine: there is none.
func (n none) Start(lang.Options) (lang.Player, error) { return nil, n.why }

// noRunner runs nothing. What it does not answer itself is not there to
// be asked: no set gets as far as being made ready, since no engine starts.
type noRunner struct {
	runner.Runner
	none
}

func (r noRunner) Reader() lang.Reader     { return r.none }
func (r noRunner) Engine() lang.Engine     { return r.none }
func (r noRunner) VersionOf(string) string { return "0" }
func (r noRunner) OwnSound() string        { return "" }
