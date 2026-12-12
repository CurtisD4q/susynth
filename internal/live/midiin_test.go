//go:build unix

package live

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/midi"
)

// A key pressed on a MIDI keyboard wakes a thread that syncs on it, which
// plays the note it was given.
func TestMIDIInPlaysNotes(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "midiC9D0")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip("no fifo:", err)
	}
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	ctx, cancel := context.WithCancel(context.Background())
	// stop the session and wait for it: the Ruby VM is shared with the next test
	defer func() { cancel(); s.Wait() }()
	go e.Run(ctx, func([]float32) error { return nil }, 0)
	s.Start(ctx)
	s.Run(`live_loop :keys do
  n, vel = sync "/midi*/note_on"
  play n, amp: vel / 127.0
end
`, 0)
	opened := make(chan *midi.In, 1)
	go func() {
		in, err := midi.OpenIn(fifo, func(m midi.Message) { s.ExternalCue(m.Cue(midi.PortName(fifo))) })
		if err != nil {
			t.Error(err)
		}
		opened <- in
	}()
	w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := <-opened
	defer in.Close()
	time.Sleep(500 * time.Millisecond)
	w.Write([]byte{0x90, 67, 100})
	time.Sleep(800 * time.Millisecond)
	w.Close()
	var got []string
	for _, n := range e.Roll(1000, 1000).Notes {
		got = append(got, n.Name)
	}
	found := false
	for _, n := range e.Roll(1000, 1000).Notes {
		if n.Name == "keys" && n.Note == 67 {
			found = true
		}
	}
	if !found {
		t.Fatalf("no note 67 from :keys: %v", strings.Join(got, " "))
	}
}
