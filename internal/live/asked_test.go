package live

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// asked is the sequencer's language with every question that a module
// would be asked passed through ask first. What a Prepared answers is
// asked too.
type asked struct {
	runner.Runner
	ask func(what string)
}

type askedSet struct {
	runner.Prepared
	ask func(what string)
}

func (a asked) in(p runner.Prepared) runner.Prepared {
	if q, ok := p.(*askedSet); ok {
		return q.Prepared
	}
	return p
}

func (p *askedSet) Fresh(was runner.Prepared) bool {
	p.ask("Fresh")
	return p.Prepared.Fresh(asked{}.in(was))
}

func (p *askedSet) Begun(beat float64) runner.Prepared {
	p.ask("Begun")
	return &askedSet{p.Prepared.Begun(beat), p.ask}
}

func (p *askedSet) Steps(bpm float64) map[string]lang.Steps {
	p.ask("Steps")
	return p.Prepared.Steps(bpm)
}

func (a asked) VersionOf(code string) string { a.ask("VersionOf"); return a.Runner.VersionOf(code) }

func (a asked) Explain(code string, err error) (int, string, bool) {
	a.ask("Explain")
	return a.Runner.Explain(code, err)
}

func (a asked) Prepare(q runner.Asked, try func(string) error, say func(string, bool)) (runner.Prepared, string, []string) {
	a.ask("Prepare")
	q.Before = a.in(q.Before)
	p, played, voices := a.Runner.Prepare(q, try, say)
	return &askedSet{p, a.ask}, played, voices
}

func (a asked) Rescore(set, section string, key int, bpm, at float64, was runner.Prepared, next float64) runner.Prepared {
	a.ask("Rescore")
	return &askedSet{a.Runner.Rescore(set, section, key, bpm, at, a.in(was), next), a.ask}
}

func (a asked) Variant(set string, p runner.Prepared, key int, bpm float64, voices []string, buses int) string {
	a.ask("Variant")
	return a.Runner.Variant(set, a.in(p), key, bpm, voices, buses)
}

func (a asked) WithOld(code, old string, bpm float64) string {
	a.ask("WithOld")
	return a.Runner.WithOld(code, old, bpm)
}

func (a asked) OldNames(heard []string) map[string]string {
	a.ask("OldNames")
	return a.Runner.OldNames(heard)
}

func (a asked) OldPart(part string) (string, bool) { a.ask("OldPart"); return a.Runner.OldPart(part) }

func (a asked) Split(code string, engines int, home map[string]int) ([]string, map[string]int) {
	a.ask("Split")
	return a.Runner.Split(code, engines, home)
}

func (a asked) Samples(code string) []runner.SampleUse {
	a.ask("Samples")
	return a.Runner.Samples(code)
}
func (a asked) Sings(code, part string) []string { a.ask("Sings"); return a.Runner.Sings(code, part) }
func (a asked) Pitches(code, part string) []int {
	a.ask("Pitches")
	return a.Runner.Pitches(code, part)
}

// asking has the sequencer's language ask through ask for the test.
func asking(t *testing.T, ask func(what string)) {
	t.Helper()
	was := run
	run = asked{was, ask}
	t.Cleanup(func() { run = was })
}

// The language may be a module, which can take its time: it is not asked
// by a thread that holds the sequencer's lock (the screen and the ticks
// wait for it), nor by the one that renders, which holds the feed's.
func TestTheLanguageIsNotAskedWithALockHeld(t *testing.T) {
	var s *Seq
	var mu sync.Mutex
	count, said := map[string]int{}, map[string]bool{}
	free := func(what, lock string, m *sync.Mutex) {
		mu.Lock()
		known := said[what+lock]
		mu.Unlock()
		if known {
			return
		}
		// another thread holds a lock for a moment; the one that asks
		// would hold it for as long as this waits
		for range 300 {
			if m.TryLock() {
				m.Unlock()
				return
			}
			time.Sleep(time.Millisecond)
		}
		pc := make([]uintptr, 20)
		frames, by := runtime.CallersFrames(pc[:runtime.Callers(3, pc)]), ""
		for {
			f, more := frames.Next()
			if strings.Contains(f.Function, "internal/live.") {
				by += fmt.Sprintf(" < %s:%d", f.Function[strings.LastIndex(f.Function, ".")+1:], f.Line)
			}
			if !more {
				break
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if !said[what+lock] {
			said[what+lock] = true
			t.Errorf("%s is asked with %s held%s", what, lock, by)
		}
	}
	asking(t, func(what string) {
		if s == nil {
			return
		}
		mu.Lock()
		count[what]++
		mu.Unlock()
		free(what, "the sequencer's lock", &s.mu)
		free(what, "the feed's lock", &s.feed.mu)
	})
	s = New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	s.SetChangeOn(OnBar)
	const song = "// bpm 240\n// section a 1 bar: all\n// section b 1 bar: lead\n// section c 1 bar: all\n// song repeat\n// b key +2\n// c tempo 200\n// swing 60\n" +
		"lead: seq 60 62 64 65 >> sawsynth 0.01 0.1 >> mul 0.2\nbass: seq 36 _ 43 _ >> sawsynth 0.01 0.1 >> mul 0.2\n"
	s.Run(song, 1)
	play(s, 3.5) // through each section
	s.Run(strings.Replace(song, "60 62", "62 60", 1), 2)
	play(s, 1.2)
	if _, err := s.MixIn("// bpm 240\npad: seq 48 >> trisynth 0.1 0.3 >> mul 0.1"); err != nil {
		t.Fatal(err)
	}
	play(s, 1.2)
	names := trackNames(s.Eng)
	if !strings.Contains(strings.Join(names, " "), engine.OldPrefix+"lead") {
		t.Errorf("the old set's chains are not heard as old tracks: %v", names)
	}
	s.Forecast(s.Eng.Rendered(), s.Eng.Rendered()+engine.SampleRate)
	s.StopOld()
	play(s, 1)
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Errorf("%+v", n)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, what := range []string{"Prepare", "Begun", "Rescore", "Variant", "Steps", "OldNames", "WithOld", "OldPart", "Split"} {
		if count[what] == 0 {
			t.Errorf("%s was never asked, so nothing was tried of it", what)
		}
	}
}

// A tempo that is another at every tick, as a Link session's is while it
// is swept, does not ask the language at every tick for the steps of code
// that waits for its bar. The steps are right once it rests.
func TestASweptTempoDoesNotAskAtEveryTick(t *testing.T) {
	steps := 0
	asking(t, func(what string) {
		if what == "Steps" {
			steps++
		}
	})
	const code = "// bpm 120\n// humanise 6 level 15\nhat: seq 60 60 60 60 >> hh 0.05\n"
	p := run.Rescore(code, "", 0, 120, 0, nil, 0)
	f := &feed{bpm: 120}
	f.setCodeRenaming(p, []string{code}, nil, nil, 1, nil)
	steps = 0
	for i := range 100 {
		f.setBPM(120+float64(i+1)/10, 4)
	}
	if steps > 2 {
		t.Errorf("asked for the steps %d times in 100 ticks", steps)
	}
	f.setBPM(130, 4) // it rests
	f.setBPM(130, 4)
	if f.codeStepsBPM != 130 || steps > 3 {
		t.Errorf("at rest at 130 the steps are for %v, asked for %d times", f.codeStepsBPM, steps)
	}
	f.setBPM(90, 4) // one change is taken up at once
	if f.codeStepsBPM != 90 {
		t.Errorf("a tempo changed once: the steps are for %v", f.codeStepsBPM)
	}
}
