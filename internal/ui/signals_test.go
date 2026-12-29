package ui

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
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
// it is gone. That is so where something else takes long to end. With the screen's thread held up, by a question that waits for its answer, say, the same is kept.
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
		wav, bpm := filepath.Join(t.TempDir(), "a.wav"), 91
		if stuck {
			bpm = 93
		}
		a.eng.SetBPM(float64(bpm))
		if err := a.eng.StartRecording(wav); err != nil {
			t.Fatal(err)
		}
		a.eng.Render(48000)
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
		if !out.was() {
			t.Errorf("stuck %v: the output is not closed", stuck)
		}
		if n := framesOf(t, wav); n != 48000 {
			t.Errorf("stuck %v: the recording's header says %d frames", stuck, n)
		}
		if b, err := os.ReadFile(filepath.Join(paths.ConfigDir(), "config.json")); err != nil || !strings.Contains(string(b), fmt.Sprintf(`"bpm": %d`, bpm)) {
			t.Errorf("stuck %v: the settings are not kept: %v %s", stuck, err, b)
		}
		if !stuck && time.Since(begin) < endsWithin {
			t.Error("what is slow was not waited for")
		}
	}
}

// framesOf is how many frames a recording's header says it has.
func framesOf(t *testing.T, wav string) int {
	t.Helper()
	b, err := os.ReadFile(wav)
	if err != nil || len(b) < 44 {
		t.Fatal(err, len(b))
	}
	return int(binary.LittleEndian.Uint32(b[40:])) / 6
}
