package runner

import (
	"errors"
	"strings"
	"sync"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// Trial is an engine no one hears, which takes every change first and
// plays a moment of it: code that is wrong, or that makes the engine
// itself fail, never reaches the ones that are heard.
type Trial struct {
	mu     sync.Mutex
	r      Runner
	o      lang.Options
	player lang.Player
	has    map[string]bool // the samples it has
}

// trialFrames is the moment a Trial plays of code it has taken.
const trialFrames = 256

// StartTrial starts a trial engine of r's language.
func StartTrial(r Runner, o lang.Options) (*Trial, error) {
	player, err := r.Engine().Start(o)
	if err != nil {
		return nil, err
	}
	return &Trial{r: r, o: o, player: player}, nil
}

// Close stops the trial engine. A nil Trial has none to stop.
func (t *Trial) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.player != nil {
		t.player.Close()
		t.player = nil
	}
}

// Said is what the language said of the code it was given, and as it played its
// moment, since the last asking (Sayer).
func (t *Trial) Said() []lang.Event {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if s, ok := t.player.(Sayer); ok {
		return s.Said()
	}
	return nil
}

// Try gives code to the trial engine, and with play has it play a moment
// of it. give is asked to add the samples the code names that the trial
// has not yet: has is its record, which give keeps. The error is a
// refusal (the Runner's Explain takes it as one) when the engine would
// not take the code, or could not play it.
func (t *Trial) Try(code string, play bool, give func(has map[string]bool, add AddSample) error) error {
	return t.TryOf(0, code, play, give)
}

// TryOf is Try for code of a set (Setter).
func (t *Trial) TryOf(set int, code string, play bool, give func(has map[string]bool, add AddSample) error) error {
	if t == nil {
		return errors.New("no engine is running")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.player == nil {
		return errors.New("no engine is running")
	}
	if t.has == nil {
		t.has = map[string]bool{}
	}
	if give != nil {
		if err := give(t.has, t.player.AddSample); err != nil {
			return &Refusal{Text: err.Error()}
		}
	}
	if s, ok := t.player.(Setter); ok {
		s.OfSet(set)
	}
	err := t.player.Update(code)
	if _, _, refused := t.r.Explain(code, err); err != nil && refused {
		return err
	}
	if err == nil && play {
		_, err = t.player.Render(trialFrames)
	}
	if err == nil {
		return nil
	}
	// The engine itself failed. That trial is finished: start another.
	t.player.Close()
	t.player, _ = t.r.Engine().Start(t.o)
	t.has = nil
	said, _, _ := strings.Cut(err.Error(), "\n")
	return &Refusal{Text: t.r.Failed(t.o.Version, said)}
}
