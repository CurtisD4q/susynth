package live

import (
	"strings"
	"sync"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// lights runs code (after first, if given) and gives, for each chain, the
// words its notes lit, in order, over the seconds after the last run.
func lights(t *testing.T, on string, seconds float64, codes ...string) map[string][]string {
	t.Helper()
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(on)
	var mu sync.Mutex
	got := map[string][]string{}
	for i, code := range codes {
		last := i == len(codes)-1
		if last {
			s.feed.mu.Lock()
			s.feed.record = func(_ int64, ns []engine.ChainNote) {
				mu.Lock()
				defer mu.Unlock()
				for _, n := range ns {
					w := n.Text
					if n.Line == 0 {
						w = "?"
					}
					got[n.Chain] = append(got[n.Chain], w)
				}
			}
			s.feed.mu.Unlock()
		}
		s.Run(code, i+1)
		if last {
			play(s, seconds)
		} else {
			play(s, 1.3) // part-way into a bar
		}
	}
	return got
}

// The code lights up as it plays: each note lights the seq step that
// played it, for a step in the chain, a ~reference and a seq in another
// chain, at double speed, and after an edit made while it plays.
func TestNotesLightTheirSteps(t *testing.T) {
	code := "// bpm 120\n" +
		"kick: seq 60 _ 60 _60 >> bd 0.1 >> mul 0.3\n" +
		"hat: speed 2.0 >> seq 60 ~h >> hh 0.02 >> mul 0.1\n" +
		"~h: choose 72\n" +
		"lead: seq 72 _ 74 _ >> sawsynth 0.01 0.1 >> mul 0.1"
	got := lights(t, OnBar, 4, code)
	want := map[string]string{"kick": "60 60 60", "hat": "60 ~h 60 ~h", "lead": "72 74"}
	for chain, w := range want {
		g := strings.Join(got[chain], " ")
		if !strings.HasPrefix(g, w) || strings.Contains(g, "?") {
			t.Errorf("%s lit %q, want it to start %q and light a step each time", chain, g, w)
		}
	}
	// an edit, heard from the next bar: the new steps light
	edited := strings.Replace(code, "seq 72 _ 74 _", "seq 76 _ _ 79", 1)
	edited = strings.Replace(edited, "seq 60 _ 60 _60", "seq 60 60 _ 60", 1)
	got = lights(t, OnBar, 4, code, edited)
	if g := strings.Join(got["lead"], " "); strings.Contains(g, "?") || !strings.Contains(g, "76 79") {
		t.Errorf("after the edit lead lit %q", g)
	}
	if g := strings.Join(got["kick"], " "); strings.Contains(g, "?") || strings.Count(g, "60") < 6 {
		t.Errorf("after the edit kick lit %q", g)
	}
	// a chain added at once, part-way through a bar: its own steps
	added := code + "\nbell: seq 84 _ 86 _ >> trisynth 0.01 0.1 >> mul 0.1"
	got = lights(t, OnNow, 4, code, added)
	if g := strings.Join(got["bell"], " "); strings.Contains(g, "?") || !strings.Contains(g, "84 86") {
		t.Errorf("a chain added at once lit %q", g)
	}
}
