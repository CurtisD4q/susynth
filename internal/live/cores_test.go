package live

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// oneEngine is how much Glicol gives one engine before it uses the next: an
// ordinary chain counts for 1. The Glicol module does not say it, so the
// tests below find out by what is shared: they fail if it is another.
const oneEngine = 24

// full is n groups of chains that are heard as silence, each as much as
// one engine is given.
func full(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "full%d: mix ~full%dx.. >> mul 0.0\n", i, i)
		for k := 1; k < oneEngine; k++ {
			fmt.Fprintf(&b, "~full%dx%d: sig 0.0\n", i, k)
		}
	}
	return b.String()
}

// aSample is a sample a set plays.
var aSample = regexp.MustCompile(`\bsp \\[\w-]+`)

// onCores renders code with that many engines allowed.
func onCores(t *testing.T, cores int, code string, seconds float64) ([]float32, []Note) {
	t.Helper()
	was := startCores
	startCores = cores
	defer func() { startCores = was }()
	out, notes, _ := render(t, code, seconds)
	return out, notes
}

// A set shared among engines sounds exactly as it does in one: every song
// of the library that has more than one group of chains, sample for sample.
// Before each song's chains come four groups that fill an engine each, so
// that no engine has room and every group of the song goes to the one with
// the least to do.
func TestSharedAmongEnginesASetSoundsTheSame(t *testing.T) {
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
		code, _, _ = WithJS(main.Runner, code)
		code = aSample.ReplaceAllString(code, `sp \test_kick`) // glicol.org's samples are not here, and silence is the same in any engine
		code = full(4) + code
		used := map[int]bool{} // the engines the song's own chains are on
		_, homes := main.Split(code, 4, nil)
		for name, engine := range homes {
			if !strings.HasPrefix(strings.TrimPrefix(name, "~"), "full") {
				used[engine] = true
			}
		}
		if len(used) < 2 {
			continue // one group, or code that is not cut: nothing to share
		}
		shared++
		if raceOn && shared%5 != 1 {
			continue // a fifth of them: the race detector makes each many times slower
		}
		one, _ := onCores(t, 1, code, 3)
		four, notes := onCores(t, 4, code, 3)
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
	was := startCores
	startCores = 3
	defer func() { startCores = was }()
	eng := engine.New()
	s := New(eng, testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	// each pair, c1 and the ~g1 it uses, has chains of silence with it, so
	// that two pairs are all an engine is given
	chains := func(n int) string {
		var b strings.Builder
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, "c%d: seq %d _ >> sawsynth 0.01 0.1 >> mul ~g%d >> add ~z%d\n~g%d: sig 0.05\n~z%d: mix ~z%dx..\n", i, 59+i, i, i, i, i, i)
			for k := 4; k <= oneEngine/2; k++ {
				fmt.Fprintf(&b, "~z%dx%d: sig 0.0\n", i, k)
			}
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
