package ui

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	mint "github.com/CurtisD4q/min-kit"
)

// endSignals are how something else ends susynth: a shutdown, or the terminal's window being closed.
var endSignals = []os.Signal{syscall.SIGTERM, syscall.SIGHUP}

// endsWithin is how long the program may take to end after one.
const endsWithin = 1500 * time.Millisecond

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
	done := make(chan struct{})
	select {
	case a.uiDo <- func() { a.shutdown(); close(done) }: // on the screen's thread, whose things these are
	default:
	}
	late := time.NewTimer(endsWithin)
	defer late.Stop()
	select {
	case <-done:
	case <-late.C:
	}
	exit(code)
}
