package live

import (
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/runner"
)

// A set in another language than the one playing. There is one clock and
// one mixer, so two languages do not play together: the old set stops, and
// then the new one starts. Until the new language's engines are there, and
// have taken the set, the old one plays on. So the gap is as short as it can
// be, and a set with a mistake in it does not cost the music.

// another is a language to take the place of the one there is, for the last
// set that was run in it.
type another struct {
	in   language
	id   int
	set  int // OfSet's
	code string
}

// Language is the name of the language it plays sets in (RunIn's).
func (s *Seq) Language() string { return s.in().name }

// RunIn is Run for a set in the language called name, l. Where that is
// another than the one there is, it is started beside what plays; what plays
// stops when the new language has taken the set, and the set is run. One it
// refuses is an "err" note, and what plays goes on. A run in the language
// there is, or a Stop, meanwhile, has it left as it was.
func (s *Seq) RunIn(name string, l runner.Runner, code string, cursor int) int {
	return s.runIn(language{l, name}, code)
}

// runNow runs code, a set in the language in: at once where that is the
// language there is, and else when it has taken its place.
func (s *Seq) runNow(in language, id, set int, code string) {
	s.runs.Lock()
	same := s.in().name == in.name // it is not changed while a run holds runs
	if same {
		s.runHeld(id, set, code)
	}
	s.runs.Unlock()
	if !same {
		s.change(in, id, set, code)
	}
}

// change has the language in started for the set code, beside what plays.
// One that is being started takes this set and no other.
func (s *Seq) change(in language, id, set int, code string) {
	s.mu.Lock()
	s.next = &another{in, id, set, code}
	going := s.changer
	s.changer = true
	s.mu.Unlock()
	s.noteAsIs(Note{Kind: "log", RunID: id, Text: "starting " + in.title() + " for this set: what plays stops when it is ready…"})
	if !going {
		go s.changeOver()
	}
}

// changeOver starts the languages asked for (next) until none is wanted.
func (s *Seq) changeOver() {
	var beside *Seq // the new language, with an engine of its own that nobody hears
	drop := func() {
		if beside != nil {
			beside.Close()
			beside = nil
		}
	}
	defer drop()
	for {
		s.mu.Lock()
		next, cores := s.next, s.cores
		s.changer = next != nil
		s.mu.Unlock()
		if next == nil {
			return
		}
		if beside != nil && beside.Language() != next.in.name {
			drop()
		}
		if beside == nil {
			beside = newSeqIn(next.in, engine.New(), s.cacheDir)
			beside.cores = cores
			beside.boot()
		}
		if notes, ok := beside.would(next.code); !ok {
			drop() // it may be long before a set of it is run again
			s.mu.Lock()
			still := s.next == next
			if still {
				s.next = nil
			}
			s.mu.Unlock()
			for _, n := range notes {
				if still {
					n.RunID = next.id
					s.noteAsIs(n)
				}
			}
			continue
		}
		if s.putIn(next, beside) {
			beside = nil
		}
	}
}

// putIn has the language next is for take the place of the one there is,
// with the engines of beside, and runs the set. It reports whether it did:
// not when another was asked for meanwhile, or none.
func (s *Seq) putIn(next *another, beside *Seq) bool {
	s.ticks.Lock()
	s.runs.Lock()
	s.mu.Lock()
	still, stops := s.next == next, s.stops
	if still {
		s.next, s.bootErr, s.changing = nil, nil, ""
	}
	s.mu.Unlock()
	if !still {
		s.runs.Unlock()
		s.ticks.Unlock()
		return false
	}
	s.halt(false)
	beside.Eng.SetChains(nil)
	main, trial := beside.feed.take(), beside.trial
	main.WaitForBar(s.ChangeOn() == OnBar)
	was := s.feed.speak(next.in, main)
	s.trialMu.Lock()
	trial, s.trial = s.trial, trial
	s.trialMu.Unlock()
	s.mu.Lock()
	s.version = beside.Version()
	s.mu.Unlock()
	s.Eng.SetOwnSound(next.in.OwnSound())
	s.runHeld(next.id, next.set, next.code)
	s.mu.Lock()
	stopped := s.stops != stops
	s.mu.Unlock()
	if stopped { // the person stopped it as it began
		s.halt(false)
	}
	s.runs.Unlock()
	s.ticks.Unlock()
	if was != nil { // what is heard does not wait for these
		was.Close()
	}
	if trial != nil {
		trial.Close()
	}
	return true
}
