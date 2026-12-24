package live

import (
	"fmt"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicol"
)

// onCores renders code with that many engines allowed, each given budget
// before the next is used.
func onCores(t *testing.T, cores, budget int, code string, seconds float64) ([]float32, []Note) {
	t.Helper()
	wasCores, wasBudget := startCores, glicol.SplitBudget
	startCores, glicol.SplitBudget = cores, budget
	defer func() { startCores, glicol.SplitBudget = wasCores, wasBudget }()
	out, notes, _ := render(t, code, seconds)
	return out, notes
}

// A set shared among engines sounds exactly as it does in one: every song
// of the library that has more than one group of chains, sample for sample.
func TestSharedAmongEnginesASetSoundsTheSame(t *testing.T) {
	if chosen.Module() {
		t.Skip("it sets the split budget of the Glicol compiled in (glicol.SplitBudget), which a Glicol in a module does not read")
	}
	if testing.Short() {
		t.Skip("renders the library twice")
	}
	files, _ := filepath.Glob("testdata/compat/ok/*.glicol")
	shared := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		code := string(b)
		if strings.Contains(code, "Math.random") || strings.Contains(code, "r()") || strings.Contains(code, "s()") {
			continue // picks afresh each run
		}
		code, _, _ = WithJS(code)
		parts, _ := func() ([]string, map[string]int) {
			was := glicol.SplitBudget
			glicol.SplitBudget = 1
			defer func() { glicol.SplitBudget = was }()
			return glicol.Split(code, 4, nil)
		}()
		if parts[1] == "" {
			continue // one group: nothing to share
		}
		shared++
		if raceOn && shared%5 != 1 {
			continue // a fifth of them: the race detector makes each many times slower
		}
		one, _ := onCores(t, 1, glicol.SplitBudget, code, 3)
		four, notes := onCores(t, 4, 1, code, 3)
		if !strings.Contains(kinds(notes), "Glicol plays it on") {
			t.Errorf("%s: it was not shared:\n%s", filepath.Base(f), kinds(notes))
		}
		if len(one) != len(four) || peak(one) == 0 {
			t.Fatalf("%s: %d and %d samples, peak %v", filepath.Base(f), len(one), len(four), peak(one))
		}
		for i := range one {
			if one[i] != four[i] {
				t.Errorf("%s: sample %d is %v in one engine and %v in four", filepath.Base(f), i, one[i], four[i])
				break
			}
		}
	}
	if shared < 10 {
		t.Errorf("only %d songs of the library were shared", shared)
	}
}

// Live: a set grows past what one engine is given, and the new chains go to
// another engine while the ones playing stay; notes, numbers set as it
// plays and a stop all reach every engine.
func TestLiveASetGrowsOntoAnotherCore(t *testing.T) {
	if chosen.Module() {
		t.Skip("it sets the split budget of the Glicol compiled in (glicol.SplitBudget), which a Glicol in a module does not read")
	}
	wasCores, wasBudget := startCores, glicol.SplitBudget
	startCores, glicol.SplitBudget = 3, 4
	defer func() { startCores, glicol.SplitBudget = wasCores, wasBudget }()
	eng := engine.New()
	s := New(eng, testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	chains := func(n int) string {
		var b strings.Builder
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, "c%d: seq %d _ >> sawsynth 0.01 0.1 >> mul ~g%d\n~g%d: sig 0.05\n", i, 59+i, i, i)
		}
		return b.String()
	}
	play := func() map[string]bool {
		heard := map[string]bool{}
		for range 40 {
			eng.Render(2048)
			for _, n := range s.feed.Notes() {
				heard[n.Chain] = true
			}
		}
		return heard
	}
	s.Run(chains(2), 0)
	play()
	if have, busy := s.Cores(); have != 3 || busy != 1 {
		t.Fatalf("a small set: %d of %d engines", busy, have)
	}
	s.Notes()
	s.Run(chains(5), 0)
	notes := s.Notes()
	heard := play()
	if have, busy := s.Cores(); have != 3 || busy != 3 {
		t.Fatalf("a set of 5 pairs with room for 2 an engine: %d of %d engines", busy, have)
	}
	if !strings.Contains(kinds(notes), "Glicol plays it on 3 cores") {
		t.Errorf("it was not said:\n%s", kinds(notes))
	}
	if len(heard) != 5 {
		t.Errorf("notes of %d chains reached the engine, want 5: %v", len(heard), heard)
	}
	s.mu.Lock()
	home := s.home
	s.mu.Unlock()
	if home["c1"] != 0 || home["c2"] != 0 || home["c5"] == 0 || home["c5"] != home["~g5"] {
		t.Errorf("homes: %v", home)
	}
	// a number in a chain of another engine is set as it plays
	if err := s.OSCIn("/glicol/g5", []string{"0.5"}); err != nil {
		t.Fatal(err)
	}
	play()
	s.tick()
	if ns := s.Notes(); len(ns) != 0 {
		t.Errorf("setting ~g5: %s", kinds(ns))
	}
	// fewer chains: the engines left with none fall silent, the rest stay
	s.Run(chains(1), 0)
	play()
	if _, busy := s.Cores(); busy != 1 {
		t.Errorf("one pair plays on %d engines", busy)
	}
	s.Stop(false)
	time.Sleep(10 * time.Millisecond)
	s.Run(chains(5), 0)
	if !strings.Contains(kinds(s.Notes()), "Glicol plays it on 3 cores") {
		t.Error("after a stop it is not said again")
	}
}
