package main

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// stale is a language that does not look at Afresh.
type stale struct{ *rounds.Player }

func (s stale) Run(r lang.Run) ([]lang.Mistake, error) {
	r.Afresh = false
	return s.Player.Run(r)
}

// A maker of a language is told where its sets do not begin afresh.
func TestWhetherALanguageBeginsAfresh(t *testing.T) {
	const set = "tempo 90\nlead:\n  pick 60 62 64 65 67\n  rest 0.7\n  play 40\n  rest 0.9\n"
	if why := afresh(rounds.New(), set, 30, 300); why != "" {
		t.Errorf("of one that does it says %q", why)
	}
	if why := afresh(stale{rounds.New()}, set, 30, 300); !strings.Contains(why, "note") {
		t.Errorf("of one that does not it says %q", why)
	}
}
