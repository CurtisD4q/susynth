package live

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/osc"
)

type catch struct {
	mu  sync.Mutex
	evs []engine.Event
}

func (c *catch) Emit(ev engine.Event) {
	c.mu.Lock()
	c.evs = append(c.evs, ev)
	c.mu.Unlock()
}
func (c *catch) Close() error { return nil }

// osc in code reaches the outputs on time; a cue from outside wakes a
// thread, which is then heard.
func TestOSCOutAndIn(t *testing.T) {
	v := vm(t)
	e := engine.New()
	c := &catch{}
	e.SetOutputs([]engine.Output{c})
	s := New(v, e)
	// in real time, so the outputs get wall-clock times
	ctx, cancel := context.WithCancel(context.Background())
	// stop the session and wait for it: the Ruby VM is shared with the next test
	defer func() { cancel(); s.Wait() }()
	go e.Run(ctx, func([]float32) error { return nil }, 0)
	s.Start(ctx)
	s.Run(`use_bpm 60
live_loop :o do
  osc_send "127.0.0.1", 9000, "/beat", tick
  sleep 1
end
live_loop :in do
  sync "/osc*/go"
  sample :bd_haus
end
`, 0)
	time.Sleep(1500 * time.Millisecond)
	if err := s.ExternalCue("/osc:127.0.0.1:5555/go", []string{"i:1"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	cancel()
	c.mu.Lock()
	var oscs []string
	for _, ev := range c.evs {
		if ev.Kind == engine.KindOSC {
			ms, err := osc.Parse(ev.Data)
			if err != nil {
				t.Fatal(err)
			}
			oscs = append(oscs, ev.To+" "+ms[0].Addr)
		}
	}
	c.mu.Unlock()
	if len(oscs) < 2 || oscs[0] != "127.0.0.1:9000 /beat" {
		t.Fatalf("%q", oscs)
	}
	var got string
	for _, n := range e.Roll(1000, 1000).Notes {
		got += n.Name + " " + n.Drum + "\n"
	}
	if !strings.Contains(got, "in @sp.bd_haus") {
		t.Fatalf("the cue did not wake :in:\n%s", got)
	}
}
