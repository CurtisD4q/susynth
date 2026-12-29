package live

import (
	"context"
	"slices"

	"github.com/CurtisD4q/susynth/internal/runner"
)

// A language that gives its notes ahead of time (runner.GivesNotes) has to play a set for a moment to say what
// it has, which can take longer than a key that is held down takes to come again. So while such a set plays, a
// run of it is not waited for: it is done on a thread of its own, and while one is at work only the newest of
// those asked for since waits. The ones between are never heard, and nothing is said of them.

// inTheBack has the run done beside whoever asked for it, if it is one of those, and reports whether it is.
// Where nobody has a screen to draw (SetPatience), a run is waited for.
func (s *Seq) inTheBack(in language, id, set int, code string) bool {
	if in.name != s.in().name || !runner.GivesNotes(in.Runner) || runner.HasPrograms(in.Runner, code) {
		return false
	}
	s.mu.Lock()
	if s.patience <= 0 || !s.running {
		s.mu.Unlock()
		return false
	}
	s.newest = &pendingRun{id: id, set: set, code: code, in: in, stops: s.stops}
	s.notes = slices.DeleteFunc(s.notes, s.overtaken)
	going := s.working
	s.working = true
	s.mu.Unlock()
	s.endScript()
	if !going {
		go s.runNewest()
	}
	return true
}

// overtaken is whether n is the outcome of a run that another has taken the place of since. s.mu is held.
func (s *Seq) overtaken(n Note) bool {
	if s.newest == nil || n.RunID == 0 || n.RunID != s.atWork {
		return false
	}
	return n.Kind == "ran" || n.Kind == "err" || n.Kind == "again" || n.Kind == "ask"
}

// runNewest does the runs asked for (newest) until none waits.
func (s *Seq) runNewest() {
	for {
		s.mu.Lock()
		p := s.newest
		s.newest = nil
		if p == nil {
			s.working = false
			s.mu.Unlock()
			return
		}
		s.atWork = p.id
		s.mu.Unlock()

		s.runs.Lock()
		same := s.in().name == p.in.name // it is not changed while a run holds runs
		x := p.in.scripted(context.Background(), p.code)
		x.stopped = func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.stops != p.stops
		}
		if same && !x.stopped() {
			if s.runHeld(p.id, p.set, x); x.stopped() { // as it was taken in
				s.halt(false)
			}
		}
		s.runs.Unlock()
		s.mu.Lock()
		last := s.runID == p.id
		s.mu.Unlock()
		if !same && last && !x.stopped() {
			s.change(p.in, p.id, p.set, p.code)
		}
	}
}
