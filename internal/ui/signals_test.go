package ui

import (
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
)

// closes is an output that remembers whether it was closed.
type closes struct {
	mu     sync.Mutex
	closed bool
}

func (c *closes) Emit(engine.Event) {}
func (c *closes) Close() error      { c.mu.Lock(); c.closed = true; c.mu.Unlock(); return nil }
func (c *closes) was() bool         { c.mu.Lock(); defer c.mu.Unlock(); return c.closed }

// A signal ends the program as quitting does: the outputs are closed, which lets go of their notes, and then
// it is gone. That is so where something else takes long to end. With the screen's thread held up by something else it ends all the same, and not much later.
func TestASignalEndsAsQuittingDoes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, stuck := range []bool{false, true} {
		a := testApp()
		a.seq = live.New(a.eng, engineCache)
		a.seqCancel = func() { time.Sleep(endsWithin + time.Second) } // slow to end
		a.uiDo = make(chan func(), 1)
		out := &closes{}
		a.outs = []engine.Output{out}
		a.eng.SetOutputs(a.outs)
		if !stuck {
			go func() { (<-a.uiDo)() }()
		}
		ch, ended := make(chan os.Signal, 1), make(chan int, 1)
		go a.endOn(ch, func(code int) { ended <- code })
		begin := time.Now()
		ch <- syscall.SIGTERM
		select {
		case code := <-ended:
			if code != 128+15 {
				t.Errorf("it ends with %d", code)
			}
		case <-time.After(endsWithin + 5*time.Second):
			t.Fatal("it does not end")
		}
		if !stuck && !out.was() {
			t.Error("the output is not closed")
		}
		if time.Since(begin) < endsWithin {
			t.Error("what is slow was not waited for")
		}
	}
}
