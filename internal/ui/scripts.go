package ui

import (
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/runner"
)

// scripts is what a set's JavaScript wrote, for who asks which chains there are. One that is long at it, or does not
// end, is waited for beside the screen, and one at a time: each has a JavaScript engine of its own.
type scripts struct {
	mu   sync.Mutex
	busy *scriptRun // the one at work
	last *scriptRun // the last that was done
	wait time.Duration
}

type scriptRun struct {
	in        string // its language
	code      string
	done      chan struct{}
	out, lost string
}

const scriptBusy = "the set's JavaScript is still at work"

// scripted is live.Scripted, waited for no longer than most (or a.scripts.wait, for a test). lost says so where it is not
// done by then; asked again later for the same set, it is there.
func (a *App) scripted(in tongue, code string, most time.Duration) (out, lost string) {
	if !runner.HasPrograms(in.run, code) {
		return code, ""
	}
	s := &a.scripts
	s.mu.Lock()
	most = max(most, s.wait)
	r := s.busy
	if r == nil {
		if r = s.last; r == nil || r.in != in.name || r.code != code {
			r = &scriptRun{in: in.name, code: code, done: make(chan struct{})}
			s.busy = r
			go func() {
				r.out, r.lost = live.Scripted(in.run, code)
				s.mu.Lock()
				s.busy, s.last = nil, r
				s.mu.Unlock()
				close(r.done)
			}()
		}
	}
	s.mu.Unlock()
	if r.in != in.name || r.code != code { // another set's is at work
		return code, scriptBusy
	}
	t := time.NewTimer(most)
	defer t.Stop()
	select {
	case <-r.done:
		return r.out, r.lost
	case <-t.C:
		return code, scriptBusy
	}
}
