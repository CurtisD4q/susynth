package main

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/audio"
	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/live"
)

// A program whose holdings only rise and fall, or that loads something
// once and keeps it, is not taken for one that leaks; one that keeps
// growing is.
func TestSoakGrowth(t *testing.T) {
	steady := make([]health, 40)
	for i := range steady {
		steady[i] = health{goroutines: 40 + i%7, heapMB: 30 + float64(i%5)*20, files: 20 + i%3, helpers: 4}
	}
	q, ok := growth(steady)
	if !ok {
		t.Fatal("40 samples were not enough")
	}
	if l := leaks(q); len(l) > 0 {
		t.Errorf("ups and downs taken for leaks: %v", l)
	}
	once := make([]health, 40) // a cache filled half way through, then kept
	for i := range once {
		once[i] = health{goroutines: 40, heapMB: 180, files: 20, helpers: 4}
		if i > 18 {
			once[i].heapMB = 270
		}
	}
	if q, _ := growth(once); len(leaks(q)) > 0 {
		t.Errorf("one step up taken for a leak: %v", leaks(q))
	}
	leaking := make([]health, 40)
	for i := range leaking {
		leaking[i] = health{goroutines: 40 + 2*i, heapMB: 30 + 8*float64(i), files: 20 + i, helpers: 4, rubyMB: 40 + 7*float64(i)}
	}
	q, _ = growth(leaking)
	l := strings.Join(leaks(q), "; ")
	for _, want := range []string{"goroutines", "open files", "memory in use", "Ruby's memory"} {
		if !strings.Contains(l, want) {
			t.Errorf("a steady climb in %s was not noticed: %q", want, l)
		}
	}
	if _, ok := growth(steady[:5]); ok {
		t.Error("five samples were judged")
	}
}

// waitSink takes sound until it is told to stop taking it, as a sound
// server that hangs does; then Write waits until Close.
type waitSink struct {
	mu     sync.Mutex
	cond   *sync.Cond
	stuck  bool
	closed bool
	wrote  chan struct{}
	once   sync.Once
}

func newWaitSink(stuck bool) *waitSink {
	s := &waitSink{stuck: stuck, wrote: make(chan struct{})}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func (s *waitSink) Name() string           { return "test" }
func (s *waitSink) Latency() time.Duration { return 0 }
func (s *waitSink) Write([]float32) error {
	s.once.Do(func() { close(s.wrote) })
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.stuck && !s.closed {
		s.cond.Wait()
	}
	if s.closed {
		return errors.New("closed")
	}
	time.Sleep(time.Millisecond)
	return nil
}
func (s *waitSink) Close() error {
	s.mu.Lock()
	s.closed = true
	s.cond.Broadcast()
	s.mu.Unlock()
	return nil
}

// Switching the output, as Alt+a does, works over and over, also from an
// output that has stopped taking sound.
func TestSoakSwitchesOutputs(t *testing.T) {
	e := engine.New()
	p := newPlayer(e, "test")
	n := 0
	p.open = func(string) (audio.Sink, error) {
		n++
		return newWaitSink(n%2 == 0), nil // every other one hangs
	}
	c := &churn{e: e, p: p, start: time.Now()}
	if err := p.start(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		<-p.sink.(*waitSink).wrote
		if !c.switchOutput() {
			t.Fatalf("switch %d failed: %v", i+1, c.problems)
		}
	}
	if c.switches != 4 || len(c.problems) > 0 {
		t.Fatalf("switches %d, problems %v", c.switches, c.problems)
	}
	if err := p.stop(time.Second); err != nil {
		t.Fatal(err)
	}
}

// A note said on every run of the code is printed once, with how often.
func TestSoakNotesOnceEach(t *testing.T) {
	ns := []live.Note{
		{Kind: "log", Warn: true, Text: "the instrument piano is not installed"},
		{Kind: "err", Line: 3, Text: "undefined method"},
		{Kind: "log", Warn: true, Text: "the instrument piano is not installed"},
		{Kind: "log", Warn: true, Text: "the instrument piano is not installed"},
	}
	got := onceEach(ns)
	if len(got) != 2 || !strings.HasSuffix(got[0].Text, "(3 times)") || got[1].Text != "undefined method" {
		t.Fatalf("%+v", got)
	}
}

// A second with trouble in it says when the machine had kept susynth-sonicpi off
// the processor, and how much of that a hypervisor took.
func TestSoakIncidentNamesTheMachine(t *testing.T) {
	in := incident{at: 86 * time.Second, d: trouble{dropouts: 1}, machine: 31 * time.Millisecond, steal: 3}
	in.drops[engine.DropOutput] = 1
	got := in.String()
	for _, want := range []string{"1 dropouts (output 1)", "THE MACHINE kept susynth-sonicpi off the processor 31 ms", "a hypervisor took 30 ms"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	quiet := incident{at: time.Second, d: trouble{late: 2}, machine: 2 * time.Millisecond}
	if strings.Contains(quiet.String(), "MACHINE") {
		t.Errorf("a 2 ms gap was called the machine's: %q", quiet.String())
	}
}
