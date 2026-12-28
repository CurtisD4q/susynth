package engine

import (
	"context"
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/rt"
)

// The system is blamed only when it held susynth up for longer than
// susynth itself worked.
func TestDropCauses(t *testing.T) {
	ms := time.Millisecond
	for _, c := range []struct {
		what string
		fell bool
		m    moment
		rt   bool
		last DropCause
		want DropCause
	}{
		{"sound was ready: the output's buffer", false, moment{work: ms, made: 10 * ms}, true, DropNone, DropOutput},
		{"a long render kept the output waiting", false, moment{work: 40 * ms, made: 10 * ms}, true, DropNone, DropBusy},
		{"rendering takes longer than the sound", true, moment{work: 240 * ms, made: 100 * ms}, true, DropNone, DropBusy},
		{"the same, and it waited a little too", true, moment{work: 240 * ms, made: 100 * ms, held: 30 * ms}, true, DropNone, DropBusy},
		{"held up, at ordinary priority", true, moment{work: ms, made: 10 * ms, held: 130 * ms}, false, DropNone, DropWaitedNoRT},
		{"held up, at real-time priority", true, moment{work: ms, made: 10 * ms, held: 130 * ms}, true, DropNone, DropWaited},
		{"still catching up with what the system took", true, moment{work: 550 * ms, made: 1100 * ms}, true, DropWaited, DropWaited},
		{"still catching up with a moment of its own", true, moment{work: 550 * ms, made: 1100 * ms}, true, DropBusy, DropBusy},
		{"held up before, and too big now", true, moment{work: 240 * ms, made: 100 * ms}, true, DropWaited, DropBusy},
		{"others had the processor for part of each block", true, moment{work: 60 * ms, made: 100 * ms, held: 45 * ms}, false, DropNone, DropWaitedNoRT},
		{"the same, once a set that was too big is taken out", true, moment{work: 60 * ms, made: 100 * ms, held: 45 * ms}, true, DropBusy, DropWaited},
		{"they had it a little, while it catches up with its own", true, moment{work: 60 * ms, made: 100 * ms, held: 20 * ms}, true, DropBusy, DropBusy},
		{"too big, and others had the processor too", true, moment{work: 110 * ms, made: 100 * ms, held: 90 * ms}, false, DropNone, DropBusy},
		{"far too big, and others had it for longer still", true, moment{work: 240 * ms, made: 100 * ms, held: 600 * ms}, false, DropNone, DropBusy},
		{"held up, and slow to start again", true, moment{work: 12 * ms, made: 10 * ms, held: 600 * ms}, false, DropNone, DropWaitedNoRT},
		{"others kept the output waiting", false, moment{work: 20 * ms, made: 30 * ms, held: 50 * ms}, false, DropNone, DropWaitedNoRT},
		{"an effect did not answer, which looks like being held up", true, moment{work: 6 * ms, made: 10 * ms, held: 2000 * ms, gave: 2000 * ms}, true, DropNone, DropEffect},
		{"the same, and the output ran dry", false, moment{work: 6 * ms, made: 10 * ms, held: 200 * ms, gave: 200 * ms}, false, DropNone, DropEffect},
		{"still catching up with that", true, moment{work: 550 * ms, made: 1100 * ms}, true, DropEffect, DropEffect},
		{"it waited for its own lock", true, moment{work: ms, made: 10 * ms, wait: 130 * ms}, true, DropNone, DropBusy},
	} {
		if got := dropCauseOf(c.fell, c.m, 60*ms, c.rt, c.last); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got.Short(), c.want.Short())
		}
	}
}

// The load is that of the last looks, whatever came before them.
func TestRecentLoadForgets(t *testing.T) {
	var r recent
	if r.load(time.Second) != 0 {
		t.Error("nothing made, and a load of", r.load(time.Second))
	}
	ms := time.Millisecond
	for range 1000 {
		r.add(moment{work: ms / 10, made: 10 * ms})
	}
	r.add(moment{}) // a look with nothing to do
	r.add(moment{work: 240 * ms, made: 100 * ms})
	if got := r.load(100 * ms); got != 2.4 {
		t.Errorf("load %v, want 2.4", got)
	}
}

// A stop part-way through a block is the system's when it is long, and
// longer than all else; a little waiting in each block is the set's.
func TestAStopWithinABlockIsTheSystems(t *testing.T) {
	ms := time.Millisecond
	for _, c := range []struct {
		what      string
		work, off time.Duration
		want      moment
	}{
		{"stopped for long", 136 * ms, 130 * ms, moment{work: 6 * ms, held: 130 * ms}},
		{"waiting in each block for its effects", 240 * ms, 24 * ms, moment{work: 240 * ms}},
		{"a big set that was stopped too", 500 * ms, 130 * ms, moment{work: 500 * ms}},
		{"a short stop", 11 * ms, 10 * ms, moment{work: 11 * ms}},
	} {
		m := moment{work: c.work}
		if m.stopped(c.off, 100*ms); m != c.want {
			t.Errorf("%s: %+v, want %+v", c.what, m, c.want)
		}
	}
}

// slowFeed takes share of the time its sound lasts to make it, of the
// processor's time where that is measured, from frame after on: before that,
// next to none.
type slowFeed struct {
	share float64
	after int64
	stop  time.Duration // once, within a block
}

func (f *slowFeed) Chains(at int64, n int) ([]string, [][]float32) {
	if f.stop > 0 && at >= SampleRate/2 { // as if the system took the processor away
		time.Sleep(f.stop)
		f.stop = 0
	}
	if at >= f.after {
		took := func() func() time.Duration {
			if cpu := rt.ThreadCPU(); cpu > 0 {
				return func() time.Duration { return rt.ThreadCPU() - cpu }
			}
			t := time.Now()
			return func() time.Duration { return time.Since(t) }
		}()
		for took().Seconds() < f.share*float64(n)/SampleRate {
		}
	}
	return nil, nil
}

// These tests run the engine against the clock, on the machine that tests
// it. Where other programs take the processor meanwhile, the engine blames
// them, and rightly: then a try shows nothing of what it was to show. So one
// is tried again, a few times, and fails where no try shows it; what is
// wrong in the engine is wrong at every try.
func tried(t *testing.T, try func() (wrong string)) {
	t.Helper()
	var q rt.Queue
	defer q.Close()
	wrong := ""
	for n := 1; n <= 4; n++ {
		before, _ := q.Waited()
		if wrong = try(); wrong == "" {
			return
		}
		after, told := q.Waited()
		t.Logf("try %d: %s (others had the processor for %v of it, measured: %v)", n, wrong, after-before, told)
	}
	t.Error(wrong)
}

// A set that is too big, run after some silence: the figure is what it
// needs and not the mean with the silence in it, and the blame is the
// set's, at the first dropout and at those after it.
func TestTooBigASetIsSaidToBe(t *testing.T) {
	runtime.LockOSThread() // its processor time is asked for
	defer runtime.UnlockOSThread()
	tried(t, func() string {
		e := New()
		e.SetChains(&slowFeed{share: 2.4, after: SampleRate})
		e.Play()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		enough := time.Now().Add(2500 * time.Millisecond)
		e.Run(ctx, func([]float32) error {
			if time.Now().After(enough) && e.Snapshot().Underruns >= 2 { // later on a busy machine
				cancel()
			}
			return nil
		}, 0)
		v, s := e.Snapshot(), e.Stats()
		switch {
		case v.Underruns < 2:
			return fmt.Sprintf("%d dropouts: the test shows nothing", v.Underruns)
		case v.DropCause != DropBusy || s.DropsBy[DropBusy] < 2:
			return fmt.Sprintf("the last dropout is said to be %q, and of all %d by cause: %v", v.DropCause.Short(), v.Underruns, s.DropsBy)
		case v.DropLoad < 2.3 || v.DropLoad > 5:
			return fmt.Sprintf("it is said to need %.0f%%, want about 240%%", 100*v.DropLoad)
		}
		return ""
	})
}

// A set that is small, held up once for a while between blocks or within
// one: that is not the set's doing, nor are the dropouts while it catches
// up.
func TestHeldUpIsNotTheSet(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, within := range []bool{false, true} {
		if within && rt.ThreadCPU() == 0 {
			continue // not measured on this system
		}
		tried(t, func() string {
			e, f := New(), &slowFeed{share: 0.6}
			if within {
				f.stop = 600 * time.Millisecond
			}
			e.SetChains(f)
			e.Play()
			ctx, cancel := context.WithTimeout(context.Background(), 1800*time.Millisecond)
			n := 0
			e.Run(ctx, func([]float32) error {
				if n++; n == 30 && !within {
					time.Sleep(600 * time.Millisecond)
				}
				return nil
			}, 0)
			cancel()
			v, s := e.Snapshot(), e.Stats()
			if v.Underruns < 2 {
				return fmt.Sprintf("within a block %v: %d dropouts: the test shows nothing", within, v.Underruns)
			}
			if waited := s.DropsBy[DropWaited] + s.DropsBy[DropWaitedNoRT]; waited < 2 || v.DropLoad > 1.5 {
				return fmt.Sprintf("within a block %v: %d dropouts by cause %v, load %.2f: the set was blamed", within, v.Underruns, s.DropsBy, v.DropLoad)
			}
			return ""
		})
	}
}

// The low-latency look-ahead follows the output's buffer, with a margin
// for the render to wake late.
func TestLowLatencyAheadFollowsTheBuffer(t *testing.T) {
	e := New()
	e.SetLowLatency(true)
	if e.RunAhead() != 60*time.Millisecond {
		t.Errorf("default %v, want 60 ms (40 ms and its margin)", e.RunAhead())
	}
	e.SetLowLatencyBuffer(20 * time.Millisecond)
	if e.RunAhead() != 30*time.Millisecond {
		t.Errorf("20 ms buffer: %v", e.RunAhead())
	}
	e.SetLowLatency(false)
	if e.RunAhead() != lookAhead {
		t.Errorf("not low: %v", e.RunAhead())
	}
}
