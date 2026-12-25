package live

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/internal/link"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// A feed told to start part-way through a block is silent to that very
// sample, and Glicol's first sample is there.
func TestTheFeedStartsOnItsSample(t *testing.T) {
	vm, err := runner.Start(main.Engine(), lang.Options{Version: glicoltest.Lang().Describe().Version, SampleRate: engine.SampleRate, CacheDir: testCache}, 1)
	if err != nil {
		t.Fatal(err)
	}
	f := &feed{in: main, bpm: 120}
	f.setVM(vm)
	defer f.close()
	f.setCode("o: sig 0.25", nil)
	f.startOn(1000 + 137) // the second block, 137 frames in

	if names, _ := f.Chains(0, 480); names != nil {
		t.Fatalf("before the start: %v", names)
	}
	if names, _ := f.Chains(480, 480); names != nil {
		t.Fatalf("a block that ends before the start: %v", names)
	}
	names, bufs := f.Chains(960, 480)
	if len(names) != 1 || len(bufs[0]) != 960 {
		t.Fatalf("%v, %d samples", names, len(bufs[0]))
	}
	lead := 1137 - 960
	for i := 0; i < 2*lead; i++ {
		if bufs[0][i] != 0 {
			t.Fatalf("sound at frame %d, before the start at %d", i/2, lead)
		}
	}
	if got := bufs[0][2*lead]; math.Abs(float64(got)-0.25) > 1e-6 {
		t.Fatalf("the start frame is %v, want Glicol's first sample, 0.25", got)
	}
	// and Glicol's clock runs on from there, with no gap
	names, bufs = f.Chains(1440, 480)
	if len(names) != 1 || bufs[0][0] != 0.25 {
		t.Fatalf("the next block: %v %v", names, bufs[0][:2])
	}
}

// fakeSession is a Link session at 120 bpm whose beat 0 was at zero.
type fakeSession struct {
	zero time.Time
}

func (f *fakeSession) BeatAt(t time.Time) float64 { return t.Sub(f.zero).Seconds() * 2 }
func (f *fakeSession) TimeAt(b float64) time.Time {
	return f.zero.Add(time.Duration(b / 2 * float64(time.Second)))
}
func (f *fakeSession) State() link.State           { return link.State{Tempo: 120} }
func (f *fakeSession) SetTempo(float64, time.Time) {}

// With a Link session followed, the first run waits for the session's
// next bar line, and the engine's bar 1 begins on it.
func TestTheFirstRunWaitsForTheSessionsBar(t *testing.T) {
	if testing.Short() {
		t.Skip("plays in real time")
	}
	eng := engine.New()
	s := New(eng, testCache)
	defer s.Close()
	<-s.Ready()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		eng.Run(ctx, func([]float32) error { return nil }, 0)
	}()
	defer func() { cancel(); <-done }()
	time.Sleep(200 * time.Millisecond) // the engine is playing to its "device"

	// a bar is 2 s; the session is 1.3 s into one, so the next is 0.7 s away
	sess := &fakeSession{zero: time.Now().Add(-1300 * time.Millisecond)}
	s.SetLink(sess, 4)
	s.Run("o: sin 440 >> mul 0.2", 0)
	notes := s.Notes()
	if len(notes) != 1 || notes[0].Kind != "ran" || notes[0].When != OnBar {
		t.Fatalf("%+v", notes)
	}
	in := s.StartsIn()
	if in < 500*time.Millisecond || in > 900*time.Millisecond {
		t.Fatalf("starts in %v, want about 0.7 s", in)
	}
	// the engine's beat 0 is the session's bar line, by the wall clock
	g := eng.Grid()
	if wall, ok := eng.WallAt(g.TimeAt(0)); !ok || math.Abs(sess.BeatAt(wall)-math.Round(sess.BeatAt(wall)/4)*4) > 0.01 {
		t.Fatalf("beat 0 is heard at session beat %v, not on a bar line", sess.BeatAt(wall))
	}
	if len(eng.Snapshot().Tracks) != 0 {
		t.Fatal("a track before the bar line")
	}
	time.Sleep(in + 300*time.Millisecond)
	if tr := eng.Snapshot().Tracks; len(tr) != 1 || tr[0].Name != "o" {
		t.Fatalf("after the bar line: %+v", tr)
	}
	if s.StartsIn() != 0 {
		t.Fatalf("still waiting: %v", s.StartsIn())
	}
}

// asItIs is code made ready with nothing playing before it: in no section
// and no other key.
func asItIs(code string) runner.Prepared { return main.Rescore(code, "", 0, 120, 0, nil, 0) }

// setCode leaves code for the next block, with the samples it names. The
// order its chains are written in is the order of the tracks.
func (f *feed) setCode(code string, samples []sample) {
	f.setCodeRenaming(asItIs(code), []string{code}, samples, nil, 0, nil)
}

// The steps of code are made before the thread that renders takes the
// code in, and are the ones for the tempo it is taken in at: when the
// tempo changes while the code waits, and when it changes so late that
// the code is taken in with the steps of the tempo before.
func TestStepsAreMadeBeforeTheyAreTaken(t *testing.T) {
	vm, err := runner.Start(main.Engine(), lang.Options{Version: glicoltest.Lang().Describe().Version, SampleRate: engine.SampleRate, CacheDir: testCache}, 1)
	if err != nil {
		t.Fatal(err)
	}
	f := &feed{in: main, bpm: 120}
	f.setVM(vm)
	defer f.close()
	code := "// bpm 120\n// swing 66\n// humanise 6 level 15\nhat: seq 60 60 60 60 60 60 60 60 >> hh 0.05\nlead: seq 60 _ 64 67 >> sawsynth 0.01 0.1\n"
	scored := asItIs(code)
	wantAt := func(bpm float64) map[string]lang.Steps { return scored.Steps(bpm) }
	same := func(got, want map[string]lang.Steps) bool {
		if len(got) != len(want) || len(got) == 0 {
			return false
		}
		for name, w := range want {
			g := got[name]
			if len(g.Steps) != len(w.Steps) {
				return false
			}
			for i := range w.Steps {
				if g.Steps[i] != w.Steps[i] {
					return false
				}
			}
		}
		return true
	}
	if same(wantAt(120), wantAt(90)) {
		t.Fatal("the set's steps are the same at two tempos: it tests nothing")
	}

	// the tempo changes while the code waits
	f.setCodeRenaming(scored, []string{code}, nil, nil, 1, nil)
	f.setBPM(90, 4)
	f.mu.Lock()
	waiting, forBPM := f.codeSteps, f.codeStepsBPM
	f.mu.Unlock()
	if forBPM != 90 || !same(waiting, wantAt(90)) {
		t.Fatalf("the steps of code that waits are for %v", forBPM)
	}
	f.startOn(0)
	f.Chains(0, 4800)
	f.mu.Lock()
	lit := f.steps
	f.mu.Unlock()
	if !same(lit, wantAt(90)) {
		t.Error("the steps lit are not those of the tempo the code was taken in at")
	}

	// the tempo changes too late: the code is taken in with the steps it
	// had, and they are put right after
	f.setCodeRenaming(scored, []string{code + "// again\n"}, nil, nil, 2, nil)
	f.mu.Lock()
	f.bpm = 150 // as setBPM leaves it, before its steps are made
	f.mu.Unlock()
	for range 40 { // past the bar line the code waits for
		f.Chains(0, 4800)
	}
	f.mu.Lock()
	lit, taken := f.steps, f.tookStepsBPM != f.tookBPM
	f.mu.Unlock()
	if !taken || !same(lit, wantAt(90)) {
		t.Fatalf("taken in at a tempo its steps were not made for: %v", taken)
	}
	f.resteps(true)
	f.mu.Lock()
	lit = f.steps
	f.mu.Unlock()
	if !same(lit, wantAt(150)) {
		t.Error("the steps were not put right for the tempo the code was taken in at")
	}
}
