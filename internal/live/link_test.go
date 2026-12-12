package live

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/link"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
)

// fakeSession is a Link session in a test: a tempo and a beat pinned to a
// moment, changed the way a session changes them.
type fakeSession struct {
	mu     sync.Mutex
	bpm    float64
	beat   float64
	at     time.Time
	tempos []float64 // SetTempo calls
}

func (f *fakeSession) BeatAt(t time.Time) float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.beat + t.Sub(f.at).Seconds()*f.bpm/60
}

func (f *fakeSession) TimeAt(beat float64) time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.at.Add(time.Duration((beat - f.beat) * 60 / f.bpm * float64(time.Second)))
}

func (f *fakeSession) State() link.State {
	f.mu.Lock()
	defer f.mu.Unlock()
	return link.State{Tempo: f.bpm, Peers: 1}
}

// SetTempo changes the tempo from at, the beat carrying on, as Link does.
func (f *fakeSession) SetTempo(bpm float64, at time.Time) {
	b := f.BeatAt(at)
	f.mu.Lock()
	f.bpm, f.beat, f.at = bpm, b, at
	f.tempos = append(f.tempos, bpm)
	f.mu.Unlock()
}

// jump moves the session's beat, as joining another session does.
func (f *fakeSession) jump(by float64) {
	f.mu.Lock()
	f.beat += by
	f.mu.Unlock()
}

// noteTimes collects when each note is heard, by the clock.
type noteTimes struct {
	mu sync.Mutex
	at []time.Time
}

func (n *noteTimes) Emit(e engine.Event) {
	if e.Kind == engine.KindNote {
		n.mu.Lock()
		n.at = append(n.at, e.At)
		n.mu.Unlock()
	}
}
func (n *noteTimes) Close() error { return nil }
func (n *noteTimes) take() []time.Time {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := n.at
	n.at = nil
	return out
}

// offBeat is how far a moment is from the nearest whole multiple of step
// session beats, in milliseconds.
func offBeat(f *fakeSession, at time.Time, step float64) float64 {
	b := f.BeatAt(at)
	d := math.Abs(b - math.Round(b/step)*step)
	return d * 60 / f.State().Tempo * 1000
}

// Following a Link session: the first run starts on the session's bar
// line, notes of code that keeps to the grid fall on the session's beats,
// and they still do after the session's tempo changes and after its beat
// jumps (another session was joined).
func TestFollowsALinkSession(t *testing.T) {
	v := sharedVM(t)
	v.SetCapabilities([]string{rubyvm.CapLink})
	e := engine.New()
	notes := &noteTimes{}
	e.SetOutputs([]engine.Output{notes})
	s := New(v, e)
	f := &fakeSession{bpm: 150, beat: 1001.37, at: time.Now()}
	s.SetLink(f, 4)
	ctx, cancel := context.WithCancel(context.Background())
	// stop the session and wait for it: the Ruby VM is shared with the next test
	defer func() { cancel(); s.Wait() }()
	s.Start(ctx)
	go e.Run(ctx, func([]float32) error { return nil }, 0)
	time.Sleep(50 * time.Millisecond)
	s.Run("use_bpm :link\nlive_loop :tick do\n  play 60, release: 0.1\n  sleep 1\nend\n", 0)
	wait := func(n int) []time.Time {
		t.Helper()
		var got []time.Time
		for end := time.Now().Add(20 * time.Second); len(got) < n; time.Sleep(10 * time.Millisecond) {
			got = append(got, notes.take()...)
			if time.Now().After(end) {
				t.Fatalf("only %d of %d notes", len(got), n)
			}
		}
		return got
	}
	got := wait(4)
	if d := offBeat(f, got[0], 4); d > 1 {
		t.Errorf("the first note is %.2f ms off the session's bar line", d)
	}
	for i, at := range got {
		if d := offBeat(f, at, 1); d > 1 {
			t.Errorf("note %d is %.2f ms off the session's beat", i, d)
		}
	}
	if g := e.Grid(); math.Abs(g.BPM-150) > 1e-6 {
		t.Errorf("the engine's tempo is %v, want the session's 150", g.BPM)
	}
	if b := e.Grid().BeatAt(e.Now()); b < 0 || b > 40 {
		t.Errorf("susynth-sonicpi should count its own bars from the start, but is at beat %v", b)
	}

	// the session slows down; notes already on their way keep their time,
	// the ones after are on the new beats
	f.SetTempo(90, time.Now())
	time.Sleep(700 * time.Millisecond)
	notes.take()
	for i, at := range wait(4) {
		if d := offBeat(f, at, 1); d > 1.5 {
			t.Errorf("after the tempo change note %d is %.2f ms off the beat", i, d)
		}
	}
	if g := e.Grid(); math.Abs(g.BPM-90) > 1e-6 {
		t.Errorf("the engine's tempo is %v, want 90", g.BPM)
	}

	// the session's beat jumps by 8.37 beats, as when another session is
	// joined: notes go back on the beat, and susynth-sonicpi keeps its own bar count
	before := e.Grid().BeatAt(e.Now())
	f.jump(8.37)
	time.Sleep(700 * time.Millisecond)
	notes.take()
	for i, at := range wait(4) {
		if d := offBeat(f, at, 1); d > 1.5 {
			t.Errorf("after the jump note %d is %.2f ms off the beat", i, d)
		}
	}
	if moved := e.Grid().BeatAt(e.Now()) - before; moved < 0 || moved > 16 {
		t.Errorf("susynth-sonicpi's own beat count moved by %v beats over the jump", moved)
	}

	// set_link_bpm! from code reaches the session
	s.Run("set_link_bpm! 132\n", 0)
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.mu.Lock()
		n := len(f.tempos)
		last := 0.0
		if n > 0 {
			last = f.tempos[n-1]
		}
		f.mu.Unlock()
		if last == 132 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("set_link_bpm! did not reach the session (last tempo set: %v)", last)
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Errorf("line %d: %s", n.Line, n.Text)
		}
	}
}

// Ruby keeps to the grid Go gives it: each sleep is so many of the grid's
// beats, through a tempo change, and link waits for the bar line.
func TestRubyKeepsToTheGrid(t *testing.T) {
	v := sharedVM(t)
	v.SetCapabilities([]string{rubyvm.CapLink})
	if _, err := v.StopAll(); err != nil {
		t.Fatal(err)
	}
	// 120 bpm from 0; from 1 s (beat 2) on, 60 bpm
	v.Grid(0, 0, 120)
	v.Grid(1, 2, 60)
	ms, err := v.Run(1, 0, 0, "use_bpm :link\nin_thread do\n  5.times do\n    play 60\n    sleep 1\n  end\n  link\n  play 72\n  puts current_bpm, current_bpm_mode\nend\n")
	if err != nil {
		t.Fatal(err)
	}
	more, err := v.Advance(20)
	if err != nil {
		t.Fatal(err)
	}
	var times []float64
	var said []string
	for _, m := range append(ms, more...) {
		switch m.Kind() {
		case "ev":
			h, err := Translate(m)
			if err != nil {
				t.Fatal(err)
			}
			times = append(times, float64(h.At)/engine.SampleRate)
		case "log":
			said = append(said, m.Arg(len(m)-2))
		case "err":
			t.Fatalf("%v", m)
		}
	}
	// beats 0 1 2 3 4, then link waits for beat 8
	want := []float64{0, 0.5, 1, 2, 3, 7}
	if len(times) != len(want) {
		t.Fatalf("notes at %v, want %v", times, want)
	}
	for i := range want {
		if math.Abs(times[i]-want[i]) > 1e-4 {
			t.Fatalf("notes at %v, want %v", times, want)
		}
	}
	t.Log(said)
}

// A stop forgets the tempo grid Ruby was given: the next run is sent one
// of its own, and an old point would time that run's first beats on a tempo
// that is no longer playing. (It did: a session test after this file's grid
// test had every note but the first 20 ms off the session's beat.)
func TestStopForgetsTheGrid(t *testing.T) {
	v := sharedVM(t)
	v.Grid(0, 0, 120)
	v.Grid(1, 2, 60)
	if _, err := v.StopAll(); err != nil {
		t.Fatal(err)
	}
	ms, err := v.Run(1, 0, 0, "puts $__grid.size")
	if err != nil {
		t.Fatal(err)
	}
	more, _ := v.Advance(1)
	for _, m := range append(ms, more...) {
		if m.Kind() == "log" && m.Arg(len(m)-2) != "0" {
			t.Errorf("Ruby still has %s grid points after a stop", m.Arg(len(m)-2))
		}
	}
}
