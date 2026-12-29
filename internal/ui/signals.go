package ui

import (
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	mint "github.com/CurtisD4q/min-kit"
)

// endSignals are how something else ends susynth: a shutdown, or the terminal's window being closed.
var endSignals = []os.Signal{syscall.SIGTERM, syscall.SIGHUP}

// endsWithin is how long the program may take to end after one.
const endsWithin = 1500 * time.Millisecond

// askedFor is how long the screen's thread has to begin on it.
const askedFor = 300 * time.Millisecond

// takeSignals has susynth end as ^Q ends it when it is told to: the notes that are held on a MIDI output are let go, a recording
// is finished and the settings are kept. Nothing is asked: what is not saved is offered at the next start,
// as after a crash. The terminal's own handler (Mint's), which ends the program at once, is taken
// off: it is put on each time the screen is entered, and so this is called with the screen up.
func (a *App) takeSignals() {
	signal.Reset(endSignals...)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, endSignals...)
	go a.endOn(ch, func(code int) {
		mint.ScreenLeave()
		os.Exit(code)
	})
}

// endOn waits for a signal, ends what the program does, and then calls exit once.
func (a *App) endOn(ch <-chan os.Signal, exit func(code int)) {
	s, ok := <-ch
	if !ok {
		return
	}
	code := 1
	if n, ok := s.(syscall.Signal); ok {
		code = 128 + int(n) // as a shell has it
	}
	a.seq.Stop(false) // first: nothing sounds, and no note is left held, whatever else takes its time
	done, late := make(chan struct{}), time.NewTimer(endsWithin)
	defer late.Stop()
	var taken atomic.Bool
	select {
	case a.uiDo <- func() { // on the screen's thread, whose things these are
		if taken.CompareAndSwap(false, true) {
			a.shutdown()
			close(done)
		}
	}:
	default:
	}
	// A question that waits for its answer holds that thread ("Quit without saving?"), as may
	// something that is stuck. What must not be missed is then done from here.
	select {
	case <-done:
	case <-time.After(askedFor):
		if taken.CompareAndSwap(false, true) {
			go func() { a.endFirst(); close(done) }()
		}
		select {
		case <-done:
		case <-late.C:
		}
	}
	exit(code)
}
