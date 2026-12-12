package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"runtime/pprof"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/audio"
	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/live"
	"github.com/susynth/susynth-sonicpi/internal/plughost"
	"github.com/susynth/susynth-sonicpi/internal/rt"
)

// What a player does to a set while it plays, for soak to do at the same
// time as it measures: run the code again, move the mixer, turn plug-in
// controls and change presets, switch the sound output, record. And what
// goes wrong in a long session: a plug-in that crashes, a program that
// slowly holds more and more. Each is off unless asked for (-thorough
// asks for all of them).

// churnOpts says how often each thing is done: 0 is never.
type churnOpts struct {
	edit, mix, plugs, crash, swap time.Duration
	record                        bool
	every                         time.Duration // a line of figures this often
}

func (o churnOpts) any() bool {
	return o.edit > 0 || o.mix > 0 || o.plugs > 0 || o.crash > 0 || o.swap > 0 || o.record
}

// thorough is what -thorough asks for.
var thorough = churnOpts{
	edit: 8 * time.Second, mix: 250 * time.Millisecond, plugs: 400 * time.Millisecond,
	crash: 20 * time.Second, swap: 30 * time.Second, record: true,
}

// player plays the engine into an output and can switch it for a new one,
// as Alt+a does in the editor.
type player struct {
	e      *engine.Engine
	name   string
	sink   audio.Sink
	cancel context.CancelFunc
	done   chan struct{}
	failed chan error // the output stopped on its own
	open   func(name string) (audio.Sink, error)
}

func newPlayer(e *engine.Engine, name string) *player {
	return &player{e: e, name: name, failed: make(chan error, 1), open: audio.Open}
}

func (p *player) start() error {
	s, err := p.open(p.name)
	if err != nil {
		return err
	}
	p.sink = s
	if pl, ok := s.(audio.Pulling); ok { // as the editor sets the engine up
		p.e.SetPulledFrom(pl.Pulled)
	} else {
		p.e.SetPulledFrom(nil)
	}
	if h, ok := s.(audio.Heard); ok {
		p.e.SetHeardFrom(h.Heard, s.Latency())
	} else {
		p.e.SetHeardFrom(nil, 0)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	done := p.done
	go func() {
		defer close(done)
		if err := p.e.Run(ctx, s.Write, s.Latency()); err != nil && ctx.Err() == nil {
			select {
			case p.failed <- err:
			default:
			}
		}
	}()
	return nil
}

// stop stops the sound as the editor does: the output is closed, then the
// engine is waited for. An engine that has not stopped within limit has
// frozen.
func (p *player) stop(limit time.Duration) error {
	if p.cancel == nil {
		return nil
	}
	p.cancel()
	p.cancel = nil // asked once only, whatever happens: the output is closed
	p.sink.Close()
	select {
	case <-p.done:
	case <-time.After(limit):
		return fmt.Errorf("the sound did not stop within %s of being asked to: it froze", limit)
	}
	return nil
}

// trouble is what can go wrong with the sound, counted.
type trouble struct {
	dropouts int
	late     int64 // events late
	plugLate int64 // plug-in blocks late
}

func (t trouble) minus(u trouble) trouble {
	return trouble{t.dropouts - u.dropouts, t.late - u.late, t.plugLate - u.plugLate}
}

func (t trouble) plus(u trouble) trouble {
	return trouble{t.dropouts + u.dropouts, t.late + u.late, t.plugLate + u.plugLate}
}

// health is what the program holds at one moment.
type health struct {
	goroutines int
	heapMB     float64
	files      int     // -1: not known here
	helpers    int     // plug-in helper programs running
	rubyMB     float64 // Ruby's memory, which only grows: what it holds at most
}

// churn does the things churnOpts asks for, and keeps count.
type churn struct {
	o     churnOpts
	e     *engine.Engine
	seq   *live.Seq
	plugs *plughost.Session
	code  string
	p     *player
	rng   *rand.Rand
	act   sync.Mutex // one change to the mixer or the code at a time
	start time.Time

	mu       sync.Mutex
	excused  trouble       // in the moments after a switch or a crash, where it is expected
	machines trouble       // in seconds when the machine kept susynth-sonicpi off the processor (probe)
	gaps     time.Duration // time with no output, while switching
	problems []string
	samples  []health

	switching atomic.Bool
	excusing  atomic.Bool

	// the probe: a thread above the render's priority that only sleeps a
	// millisecond at a time. A long gap between two of its wakings is the
	// machine keeping susynth-sonicpi off the processor (a hypervisor taking the
	// time, the kernel throttling real-time threads): nothing susynth-sonicpi did.
	probeGap  atomic.Int64 // the longest gap since watch last looked, ns
	probeRT   atomic.Bool  // it has real-time priority: its gaps are the machine's
	stalls    int          // seconds with a gap over stallGap
	stallLong time.Duration

	acts      []act       // what was done, the latest last
	incidents []incident  // each second with trouble in it
	ruby      live.Timing // over the whole run

	// held is a mute, solo or closed filter made by the last mixer move,
	// undone by the next: the set keeps sounding as a whole.
	held func()

	// what was done
	reruns, stopped, mixedIn, moves, plugMoves, presets, crashes, switches int
	crashBack, switchLong, switchClose, switchOpen                         time.Duration
	recPath                                                                string
	recLen                                                                 time.Duration
	recErr                                                                 error
	recFrom                                                                int64 // blocks made when the recording started
}

// act is one thing the churn did, and when (from the start).
type act struct {
	at   time.Duration
	what string
}

// stallGap is how long off the processor counts as the machine's doing:
// longer than a block of sound, and than any pause of susynth-sonicpi's own.
const stallGap = 15 * time.Millisecond

// probe measures how long the machine keeps a thread that asks for
// nothing off the processor, until ctx ends.
func (c *churn) probe(ctx context.Context) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	restore, err := rt.Realtime(rt.Render + 1)
	defer restore()
	c.probeRT.Store(err == nil)
	last := time.Now()
	for ctx.Err() == nil {
		rt.SleepUntil(last.Add(time.Millisecond))
		now := time.Now()
		if gap := int64(now.Sub(last)); gap > c.probeGap.Load() {
			c.probeGap.Store(gap)
		}
		last = now
	}
}

// incident is a second with trouble in it: how much, what Ruby and the
// collector were doing, and what had been done just before.
type incident struct {
	plugs   string        // which plug-ins' blocks were late, and why
	machine time.Duration // the longest the machine kept susynth-sonicpi off the processor, then or the second before
	steal   int64         // processor time a hypervisor took in that second, in ticks (-1: not known)
	at      time.Duration
	d       trouble
	drops   [engine.DropOutput + 1]int
	ruby    live.Timing
	gcs     uint32
	before  []string
	excused bool // in the moments after a switch or crash
}

// did notes an action, for the incidents.
func (c *churn) did(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.acts = append(c.acts, act{time.Since(c.start), fmt.Sprintf(format, args...)})
	if len(c.acts) > 400 {
		c.acts = append(c.acts[:0], c.acts[200:]...)
	}
}

// actsSince are the actions in the last d, the oldest first (c.mu held).
func (c *churn) actsSince(now, d time.Duration) []string {
	var out []string
	for _, a := range c.acts {
		if a.at >= now-d && a.at <= now {
			out = append(out, fmt.Sprintf("%.1fs %s", a.at.Seconds(), a.what))
		}
	}
	return out
}

func (c *churn) problem(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	msg := fmt.Sprintf("%.0f s in: ", time.Since(c.start).Seconds()) + fmt.Sprintf(format, args...)
	c.problems = append(c.problems, msg)
}

func (c *churn) trouble() trouble {
	st := c.e.Stats()
	t := trouble{dropouts: st.Underruns, late: st.LateHits}
	if c.plugs != nil {
		_, t.plugLate = c.plugs.Stats()
	}
	return t
}

// excuse does fn, then waits settle, and counts the trouble in that time
// as expected (a switched output starts empty; a crashed plug-in is
// silent until it is back).
func (c *churn) excuse(settle time.Duration, fn func()) {
	c.excusing.Store(true)
	defer c.excusing.Store(false)
	before := c.trouble()
	fn()
	time.Sleep(settle)
	d := c.trouble().minus(before)
	c.mu.Lock()
	c.excused = c.excused.plus(d)
	c.mu.Unlock()
}

// run starts everything asked for; it all stops when ctx ends.
func (c *churn) run(ctx context.Context) {
	c.start = time.Now()
	if c.o.record {
		c.recPath = filepath.Join(os.TempDir(), fmt.Sprintf("susynth-sonicpi-soak-%d.wav", os.Getpid()))
		c.recFrom = c.e.Stats().Blocks
		if err := c.e.StartRecording(c.recPath); err != nil {
			c.problem("recording did not start: %v", err)
			c.recPath = ""
		}
	}
	every := func(d time.Duration, fn func()) {
		if d <= 0 {
			return
		}
		go func() {
			t := time.NewTicker(d)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					fn()
				}
			}
		}()
	}
	every(c.o.edit, func() { c.edit(ctx) })
	every(c.o.mix, c.mixMove)
	every(c.o.plugs, c.plugMove)
	// switches and crashes take turns, so their moments do not overlap
	if c.o.swap > 0 || c.o.crash > 0 {
		go c.disrupt(ctx)
	}
	go c.probe(ctx)
	go c.watch(ctx)
}

// finish stops the recording and undoes what is still held (a mute, a
// solo). It is called once the measuring is over.
func (c *churn) finish() {
	c.act.Lock()
	c.undoMix()
	c.act.Unlock()
	if c.recPath != "" {
		st := c.e.Stats()
		c.recLen, c.recErr = c.e.StopRecording()
		os.Remove(c.recPath)
		want := time.Duration(st.Blocks-c.recFrom) * st.Budget
		if c.recErr != nil {
			c.problem("the recording could not be finished: %v", c.recErr)
		} else if d := c.recLen - want; d < -time.Second || d > time.Second {
			c.problem("the recording is %.1f s long, the sound made %.1f s", c.recLen.Seconds(), want.Seconds())
		}
	}
}

// ---- the code -------------------------------------------------------------

// edit does what a player does to the code: runs it again (^E, Alt+Enter),
// stops one loop and brings it back (Alt+k, then the code again), or mixes
// the set in beside itself and fades the old one out (Alt+i, Alt+o).
func (c *churn) edit(ctx context.Context) {
	c.act.Lock()
	defer c.act.Unlock()
	switch r := c.rng.Intn(6); {
	case r == 0:
		loops := c.loops()
		if len(loops) == 0 {
			break
		}
		name := loops[c.rng.Intn(len(loops))]
		if err := c.seq.StopOne(name); err != nil {
			c.problem("stopping :%s: %v", name, err)
			return
		}
		c.stopped++
		c.did("stopped :%s", name)
		c.act.Unlock()
		sleepCtx(ctx, c.o.edit/2)
		c.act.Lock()
	case r == 1 && !c.e.HasOld():
		if _, err := c.seq.MixIn(c.code); err != nil {
			c.problem("mixing the set in: %v", err)
			return
		}
		c.mixedIn++
		c.did("mixed the set in")
		// the new loops start on the next bar, muted: bring them in, fade
		// the old ones out over two bars, and stop them when it has
		c.act.Unlock()
		sleepCtx(ctx, c.barTime()+200*time.Millisecond)
		c.act.Lock()
		for _, t := range c.e.Snapshot().Tracks {
			if t.Mute && !strings.HasPrefix(t.Name, "old/") {
				c.e.ToggleMute(t.ID)
			}
		}
		c.e.FadeOld(2 * c.barTime().Seconds())
		c.did("brought the new set in, fading the old")
		c.act.Unlock()
		deadline := time.Now().Add(4*c.barTime() + 5*time.Second)
		faded := false // FadeDone says so once only
		for !faded && time.Now().Before(deadline) && ctx.Err() == nil {
			sleepCtx(ctx, 100*time.Millisecond)
			faded = c.e.FadeDone()
		}
		c.act.Lock()
		if ctx.Err() != nil {
			return
		}
		if !faded {
			c.problem("the old set did not finish fading out")
		}
		c.seq.StopOld()
		c.did("stopped the old set")
		return
	}
	c.seq.Run(c.code, 0)
	c.reruns++
	c.did("ran the code again")
}

func (c *churn) barTime() time.Duration {
	bpm := c.e.BPM()
	if bpm <= 0 {
		bpm = 120
	}
	return time.Duration(float64(engine.BeatsPerCycle) * 60 / bpm * float64(time.Second))
}

// loops are the live_loops playing now (not an old set's).
func (c *churn) loops() []string {
	var out []string
	for _, t := range c.e.Snapshot().Tracks {
		if t.Loop && !strings.HasPrefix(t.Name, "old/") {
			out = append(out, t.Name)
		}
	}
	return out
}

// ---- the mixer ------------------------------------------------------------

// mixMove is one move on the Mixer: a level nudged, a track muted or
// soloed for a moment, its filter closed a step, the master volume.
func (c *churn) mixMove() {
	c.act.Lock()
	defer c.act.Unlock()
	c.undoMix()
	tracks := c.e.Snapshot().Tracks
	if len(tracks) == 0 {
		return
	}
	t := tracks[c.rng.Intn(len(tracks))]
	c.moves++
	lastMove := "master volume"
	defer func() { c.did("mixer: %s", lastMove) }()
	switch r := c.rng.Intn(8); {
	case r < 4:
		d := 0.05
		if t.Level > 1.05 || (t.Level > 0.55 && c.rng.Intn(2) == 0) {
			d = -d
		}
		c.e.AdjustLevel(t.ID, d)
		lastMove = "level of " + t.Name
	case r == 4:
		c.e.ToggleMute(t.ID)
		lastMove = "muted " + t.Name
		id := t.ID
		c.held = func() { c.e.ToggleMute(id) }
	case r == 5:
		c.e.SetSolo(t.ID)
		lastMove = "solo " + t.Name
		c.held = func() { c.e.SetSolo(0) }
	case r == 6:
		c.e.AdjustFilter(t.ID, -1)
		lastMove = "filter of " + t.Name
		id := t.ID
		c.held = func() { c.e.AdjustFilter(id, 1) }
	default:
		c.e.SetMixer(engine.MixerSet{"amp": 0.8 + 0.2*c.rng.Float64()})
	}
}

func (c *churn) undoMix() {
	if c.held != nil {
		c.held()
		c.held = nil
	}
}

// ---- plug-ins -------------------------------------------------------------

// plugMove turns one control of a plug-in that is playing, within a
// quarter of its range either side of where it starts, as a knob is turned
// live; one move in ten loads one of its presets instead.
func (c *churn) plugMove() {
	if c.plugs == nil {
		return
	}
	var ready []string
	for _, v := range c.plugs.Plugs() {
		if v.State == "ready" {
			ready = append(ready, v.Name)
		}
	}
	if len(ready) == 0 {
		return
	}
	name := ready[c.rng.Intn(len(ready))]
	if c.rng.Intn(10) == 0 {
		if list, ok := c.plugs.Presets(name); ok && len(list) > 0 {
			pr := list[c.rng.Intn(len(list))].Name
			c.plugs.Preset(name, pr)
			c.presets++
			c.did("%s: preset %q", name, pr)
			return
		}
	}
	var ps []string
	var lo, hi, def []float64
	for _, p := range c.plugs.Params(name) {
		n := strings.ToLower(p.Name)
		if p.Max <= p.Min || strings.Contains(n, "bypass") || strings.Contains(n, "power") {
			continue
		}
		ps, lo, hi, def = append(ps, p.Name), append(lo, p.Min), append(hi, p.Max), append(def, p.Default)
	}
	if len(ps) == 0 {
		return
	}
	i := c.rng.Intn(len(ps))
	span := hi[i] - lo[i]
	v := def[i] + (c.rng.Float64()-0.5)*span/2
	c.plugs.Set(name, ps[i], max(lo[i], min(hi[i], v)), 0)
	c.plugMoves++
	c.did("%s: %s", name, ps[i])
}

// ---- switches and crashes -------------------------------------------------

func (c *churn) disrupt(ctx context.Context) {
	nextSwap, nextCrash := time.Now().Add(c.o.swap), time.Now().Add(c.o.crash)
	for ctx.Err() == nil {
		sleepCtx(ctx, 200*time.Millisecond)
		now := time.Now()
		if c.o.swap > 0 && now.After(nextSwap) {
			if !c.switchOutput() {
				return // the sound froze: nothing more can be measured
			}
			nextSwap = time.Now().Add(c.o.swap)
		}
		if c.o.crash > 0 && now.After(nextCrash) {
			gap := c.crashOne(ctx)
			nextCrash = time.Now().Add(max(c.o.crash, gap))
		}
	}
}

// switchOutput closes the output and opens it again, as Alt+a does.
func (c *churn) switchOutput() bool {
	ok := true
	c.excuse(time.Second, func() {
		c.switching.Store(true)
		defer c.switching.Store(false)
		c.did("switched the output")
		t0 := time.Now()
		if err := c.p.stop(5 * time.Second); err != nil {
			c.problem("switching the output: %v", err)
			ok = false
			return
		}
		closed := time.Now()
		if err := c.p.start(); err != nil {
			c.problem("the output would not open again: %v", err)
			ok = false
			return
		}
		d := time.Since(t0)
		c.mu.Lock()
		c.gaps += d
		c.switches++
		if d > c.switchLong {
			c.switchLong, c.switchClose, c.switchOpen = d, closed.Sub(t0), time.Since(closed)
		}
		c.mu.Unlock()
	})
	return ok
}

// crashOne kills one plug-in's helper program, as a plug-in that crashes
// does, and waits for every plug-in that was playing to be playing again.
// It returns how long to wait before the next: a plug-in that crashes
// three times in a minute is given up on, so with few plug-ins the crashes
// are spread out.
func (c *churn) crashOne(ctx context.Context) time.Duration {
	if c.plugs == nil {
		return time.Hour
	}
	pids := plugHelpers()
	if len(pids) == 0 {
		return c.o.crash
	}
	before := map[string]int64{}
	for _, v := range c.plugs.Plugs() {
		if v.State == "ready" {
			before[v.Name] = v.Crashes
		}
	}
	var back time.Duration
	c.excuse(0, func() {
		pid := pids[c.rng.Intn(len(pids))]
		c.did("crashed a plug-in helper")
		if err := killHelper(pid); err != nil {
			c.problem("could not stop a plug-in's helper: %v", err)
			return
		}
		t0 := time.Now()
		deadline := t0.Add(15 * time.Second)
		for ctx.Err() == nil {
			sleepCtx(ctx, 50*time.Millisecond)
			var notBack []string
			for _, v := range c.plugs.Plugs() {
				if _, was := before[v.Name]; was && v.State != "ready" {
					notBack = append(notBack, v.Name+" ("+v.State+")")
				}
			}
			if len(notBack) == 0 {
				back = time.Since(t0)
				// a plug-in started again plays late for a moment while it
				// warms up: that too is the crash's
				c.warmUp(ctx)
				break
			}
			if time.Now().After(deadline) {
				c.problem("after a plug-in crashed, %s did not come back within 15 s", strings.Join(notBack, ", "))
				back = time.Since(t0)
				break
			}
		}
	})
	c.mu.Lock()
	c.crashes++
	c.crashBack = max(c.crashBack, back)
	c.mu.Unlock()
	return 30 * time.Second / time.Duration(max(1, len(pids)))
}

// lateByPlug is each plug-in's late blocks so far, by why.
func (c *churn) lateByPlug() map[string][3]int64 {
	out := map[string][3]int64{}
	if c.plugs == nil {
		return out
	}
	for _, v := range c.plugs.Plugs() {
		out[v.Name] = [3]int64{v.LateBusy, v.LateOwed, v.LateSlow}
	}
	return out
}

// warmUp waits out a restarted plug-in's warming up: until a whole second
// passes with no late block, or 5 s.
func (c *churn) warmUp(ctx context.Context) {
	if c.plugs == nil {
		return
	}
	deadline := time.Now().Add(5 * time.Second)
	_, late := c.plugs.Stats()
	for time.Now().Before(deadline) && ctx.Err() == nil {
		sleepCtx(ctx, time.Second)
		_, now := c.plugs.Stats()
		if now == late {
			return
		}
		late = now
	}
}

// ---- watching -------------------------------------------------------------

// watch notices the sound stopping (the engine made nothing for 3 s,
// outside a switch) and keeps what the program holds every 5 s.
func (c *churn) watch(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	st0 := c.e.Stats()
	last, lastAt, dumped := st0.Blocks, time.Now(), false
	prevT, prevSt := c.trouble(), st0
	if c.seq != nil {
		c.seq.TakeTiming()
	}
	c.probeGap.Store(0)
	prevGap, prevSteal := time.Duration(0), stolen()
	prevLate := c.lateByPlug()
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		st, tr := c.e.Stats(), c.trouble()
		var rt live.Timing
		if c.seq != nil {
			rt = c.seq.TakeTiming()
		}
		gap, steal := time.Duration(c.probeGap.Swap(0)), stolen()
		c.mu.Lock()
		if gap > stallGap {
			c.stalls++
			c.stallLong = max(c.stallLong, gap)
		}
		c.ruby.Steps += rt.Steps
		c.ruby.Behind += rt.Behind
		c.ruby.StepMax = max(c.ruby.StepMax, rt.StepMax)
		c.ruby.LockWaitMax = max(c.ruby.LockWaitMax, rt.LockWaitMax)
		if d := tr.minus(prevT); d != (trouble{}) {
			in := incident{at: time.Since(c.start), d: d, ruby: rt, gcs: st.GCs - prevSt.GCs, excused: c.excusing.Load(),
				machine: max(gap, prevGap), steal: -1}
			if steal >= 0 && prevSteal >= 0 {
				in.steal = steal - prevSteal
			}
			if d.plugLate > 0 {
				now := c.lateByPlug()
				busy := map[string]string{}
				for _, v := range c.plugs.Plugs() {
					busy[v.Name] = fmt.Sprintf("%s, asked %s before", v.BusyWith, round(v.BusyFor))
				}
				var which []string
				for name, n := range now {
					was := prevLate[name]
					if n[0]+n[1]+n[2] == was[0]+was[1]+was[2] {
						continue
					}
					var why []string
					for i, w := range []string{"asked something else", "still on an earlier block", "no answer in time"} {
						if k := n[i] - was[i]; k > 0 {
							why = append(why, fmt.Sprintf("%d %s", k, w))
						}
					}
					if n[0] > was[0] {
						why[0] += " (" + busy[name] + ")"
					}
					which = append(which, name+": "+strings.Join(why, ", "))
				}
				sort.Strings(which)
				in.plugs = strings.Join(which, "; ")
				prevLate = now
			}
			// trouble while the machine kept susynth-sonicpi off the processor is
			// the machine's (told apart only by a probe above the render:
			// at ordinary priority its gaps could be susynth-sonicpi's own work)
			if !in.excused && in.machine > stallGap && c.probeRT.Load() {
				c.machines = c.machines.plus(d)
			}
			for i := range in.drops {
				in.drops[i] = st.DropsBy[i] - prevSt.DropsBy[i]
			}
			in.before = c.actsSince(in.at, 3*time.Second)
			c.incidents = append(c.incidents, in)
		}
		c.mu.Unlock()
		prevT, prevSt, prevGap, prevSteal = tr, st, gap, steal
		if b := st.Blocks; b != last || c.switching.Load() {
			last, lastAt = b, time.Now()
		} else if since := time.Since(lastAt); since > 3*time.Second && !dumped {
			c.problem("the engine made no sound for %.0f s", since.Seconds())
			fmt.Fprintln(os.Stderr, "susynth-sonicpi: the sound stopped; what every part of susynth-sonicpi was doing:")
			pprof.Lookup("goroutine").WriteTo(os.Stderr, 1)
			dumped = true
		}
		if n%5 == 0 {
			h := c.health()
			c.mu.Lock()
			c.samples = append(c.samples, h)
			c.mu.Unlock()
		}
	}
}

// sampleHealth reads what the program holds. Memory is what the last
// collection found still in use: the heap also holds what is no longer
// used until the next collection, which susynth-sonicpi makes rare (for the
// sound's sake), so it would look like growth.
func (c *churn) health() health {
	h := sampleHealth()
	if c.seq != nil && c.seq.VM != nil {
		h.rubyMB = float64(c.seq.VM.Memory()) / (1 << 20)
	}
	return h
}

func sampleHealth() health {
	m := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(m)
	live := 0.0
	if m[0].Value.Kind() == metrics.KindUint64 {
		live = float64(m[0].Value.Uint64()) / (1 << 20)
	}
	return health{goroutines: runtime.NumGoroutine(), heapMB: live, files: openFiles(), helpers: len(plugHelpers())}
}

// growth is the health in the second, third and last quarters of the run
// (once everything has started): the least of the samples in each. A
// program that holds more and more grows from each to the next; one that
// loads something once and keeps it, or only rises and falls, does not.
func growth(s []health) (q [3]health, ok bool) {
	if len(s) < 8 {
		return q, false
	}
	least := func(part []health) health {
		h := part[0]
		for _, x := range part[1:] {
			h.goroutines = min(h.goroutines, x.goroutines)
			h.heapMB = min(h.heapMB, x.heapMB)
			h.files = min(h.files, x.files)
			h.helpers = min(h.helpers, x.helpers)
			h.rubyMB = min(h.rubyMB, x.rubyMB)
		}
		return h
	}
	n := len(s) / 4
	return [3]health{least(s[n : 2*n]), least(s[2*n : 3*n]), least(s[len(s)-n:])}, true
}

// climbs reports a steady climb: more than limit in all, and a good part
// of it in each half.
func climbs(a, b, c, limit float64) bool {
	return c-a > limit && b-a > limit/4 && c-b > limit/4
}

// leaks are what kept growing, beyond a program's ordinary ups and downs.
func leaks(q [3]health) []string {
	var out []string
	a, b, c := q[0], q[1], q[2]
	if climbs(float64(a.goroutines), float64(b.goroutines), float64(c.goroutines), 25) {
		out = append(out, fmt.Sprintf("goroutines kept growing: %d, %d, %d", a.goroutines, b.goroutines, c.goroutines))
	}
	if a.files >= 0 && climbs(float64(a.files), float64(b.files), float64(c.files), 16) {
		out = append(out, fmt.Sprintf("open files kept growing: %d, %d, %d", a.files, b.files, c.files))
	}
	if climbs(a.heapMB, b.heapMB, c.heapMB, 64) {
		out = append(out, fmt.Sprintf("memory in use kept growing: %.0f, %.0f, %.0f MB", a.heapMB, b.heapMB, c.heapMB))
	}
	if climbs(a.rubyMB, b.rubyMB, c.rubyMB, 32) {
		out = append(out, fmt.Sprintf("Ruby's memory kept growing: %.0f, %.0f, %.0f MB", a.rubyMB, b.rubyMB, c.rubyMB))
	}
	if c.helpers > b.helpers && b.helpers > a.helpers {
		out = append(out, fmt.Sprintf("plug-in helper programs kept growing: %d, %d, %d", a.helpers, b.helpers, c.helpers))
	}
	return out
}

// ---- reports --------------------------------------------------------------

// line is the figures since the last line, for -every.
func (c *churn) line(at time.Duration, st, prev engine.Stats, t, tPrev trouble, gaps time.Duration) string {
	h := c.health()
	made := float64(st.Blocks-prev.Blocks) * st.Budget.Seconds() / max((c.o.every-gaps).Seconds(), 0.001)
	d := t.minus(tPrev)
	return fmt.Sprintf("%6.0fs  made %3.0f%%  load %3.0f%%  dropouts %d  late %d  plug-late %d  goroutines %d  live heap %.0f MB  Ruby %.0f MB  helpers %d",
		at.Seconds(), 100*min(made, 9.99), 100*st.Load, d.dropouts, d.late, d.plugLate, h.goroutines, h.heapMB, h.rubyMB, h.helpers)
}

func (c *churn) report() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.o.edit > 0 {
		fmt.Printf("  the code        run again %d times · %d loops stopped and brought back · mixed in beside itself and faded %d times\n",
			c.reruns, c.stopped, c.mixedIn)
	}
	if c.o.mix > 0 {
		fmt.Printf("  the mixer       %d moves: levels, mutes, solos, filters, the master\n", c.moves)
	}
	if c.o.plugs > 0 {
		fmt.Printf("  plug-ins        %d controls turned · %d presets loaded\n", c.plugMoves, c.presets)
	}
	if c.o.crash > 0 {
		fmt.Printf("  crashes         %d plug-in helpers stopped; all were playing again within %s\n", c.crashes, round(c.crashBack))
	}
	if c.o.swap > 0 {
		fmt.Printf("  output          switched %d times, the longest taking %s (closing %s, opening %s)\n",
			c.switches, round(c.switchLong), round(c.switchClose), round(c.switchOpen))
	}
	if c.recPath != "" && c.recErr == nil {
		fmt.Printf("  recording       %.1f s written\n", c.recLen.Seconds())
	}
	if c.excused != (trouble{}) {
		fmt.Printf("  expected        %d dropouts, %d late notes, %d late plug-in blocks: in the moments after a switch or a crash\n",
			c.excused.dropouts, c.excused.late, c.excused.plugLate)
	}
	if c.machines != (trouble{}) {
		fmt.Printf("  the machine's   %d dropouts, %d late notes, %d late plug-in blocks: in seconds when it kept susynth-sonicpi off the processor\n",
			c.machines.dropouts, c.machines.late, c.machines.plugLate)
	}
	if c.stalls > 0 {
		how := "a thread above the render's priority that only sleeps"
		if !c.probeRT.Load() {
			how = "a thread that only sleeps, at ordinary priority (so it may have been susynth-sonicpi's own work)"
		}
		fmt.Printf("  the machine     kept susynth-sonicpi off the processor for over %d ms in %d seconds, the longest %s (measured by %s)\n",
			stallGap.Milliseconds(), c.stalls, round(c.stallLong), how)
	}
	if c.ruby.Steps > 0 {
		fmt.Printf("  Ruby            %d steps of its clock, the longest %s · behind the audio %d times · waited for a run up to %s\n",
			c.ruby.Steps, round(c.ruby.StepMax), c.ruby.Behind, round(c.ruby.LockWaitMax))
	}
	if len(c.incidents) > 0 {
		fmt.Printf("  trouble         %d seconds had some; each with what Ruby, the collector and the churn were doing:\n", len(c.incidents))
		for i, in := range c.incidents {
			if i == 40 {
				fmt.Printf("                  … and %d more\n", len(c.incidents)-40)
				break
			}
			fmt.Println("    " + in.String())
		}
	}
	if q, ok := growth(c.samples); ok {
		files := ""
		if q[0].files >= 0 {
			files = fmt.Sprintf(" · open files %d, %d, %d", q[0].files, q[1].files, q[2].files)
		}
		fmt.Printf("  held            through the run: goroutines %d, %d, %d · memory %.0f, %.0f, %.0f MB · Ruby's %.0f, %.0f, %.0f MB%s · plug-in helpers %d, %d, %d\n",
			q[0].goroutines, q[1].goroutines, q[2].goroutines, q[0].heapMB, q[1].heapMB, q[2].heapMB,
			q[0].rubyMB, q[1].rubyMB, q[2].rubyMB, files, q[0].helpers, q[1].helpers, q[2].helpers)
	}
}

// brief is the churn's part of the one-line report.
func (c *churn) brief() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := fmt.Sprintf("  churn rerun %d stop %d mixin %d moves %d plug %d preset %d crash %d switch %d excused %d/%d/%d",
		c.reruns, c.stopped, c.mixedIn, c.moves, c.plugMoves, c.presets, c.crashes, c.switches,
		c.excused.dropouts, c.excused.late, c.excused.plugLate)
	s += fmt.Sprintf(" machine %d/%d/%d stalls %d", c.machines.dropouts, c.machines.late, c.machines.plugLate, c.stalls)
	if q, ok := growth(c.samples); ok {
		s += fmt.Sprintf("  goroutines %d,%d,%d heap %.0f,%.0f,%.0f MB ruby %.0f,%.0f,%.0f MB", q[0].goroutines, q[1].goroutines, q[2].goroutines,
			q[0].heapMB, q[1].heapMB, q[2].heapMB, q[0].rubyMB, q[1].rubyMB, q[2].rubyMB)
	}
	return s
}

// failures are the problems met, and anything that grew too much.
func (c *churn) failures(measured time.Duration) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := append([]string(nil), c.problems...)
	// a short run cannot tell a leak from warming up
	if measured >= 2*time.Minute {
		if q, ok := growth(c.samples); ok {
			out = append(out, leaks(q)...)
		}
	}
	return out
}

func round(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func (in incident) String() string {
	var parts []string
	if in.d.late > 0 {
		parts = append(parts, fmt.Sprintf("%d late notes", in.d.late))
	}
	if in.d.dropouts > 0 {
		var why []string
		for i, n := range in.drops {
			if n > 0 {
				why = append(why, fmt.Sprintf("%s %d", engine.DropCause(i).Short(), n))
			}
		}
		parts = append(parts, fmt.Sprintf("%d dropouts (%s)", in.d.dropouts, strings.Join(why, ", ")))
	}
	if in.d.plugLate > 0 {
		p := fmt.Sprintf("%d late plug-in blocks", in.d.plugLate)
		if in.plugs != "" {
			p += " (" + in.plugs + ")"
		}
		parts = append(parts, p)
	}
	s := fmt.Sprintf("%5.0fs  %s", in.at.Seconds(), strings.Join(parts, ", "))
	if in.excused {
		s += " [expected]"
	}
	if in.machine <= stallGap && in.d.plugLate > 0 {
		s += fmt.Sprintf(" · longest the machine kept susynth-sonicpi off the processor: %s", round(in.machine))
	}
	if in.machine > stallGap {
		s += fmt.Sprintf(" · THE MACHINE kept susynth-sonicpi off the processor %s", round(in.machine))
		if in.steal > 0 {
			s += fmt.Sprintf(" (a hypervisor took %d ms)", in.steal*10)
		}
	}
	s += fmt.Sprintf(" · Ruby: longest step %s%s, waited %s, behind %d", round(in.ruby.StepMax), stepWhy(in.ruby), round(in.ruby.LockWaitMax), in.ruby.Behind)
	if in.gcs > 0 {
		s += fmt.Sprintf(" · %d collections", in.gcs)
	}
	if len(in.before) > 0 {
		// the mixer and plug-in moves are many: the rest say more
		var keep []string
		moves := 0
		for _, b := range in.before {
			if strings.Contains(b, "mixer: ") || (strings.Contains(b, ": ") && !strings.Contains(b, "preset")) && !strings.Contains(b, "ran") && !strings.Contains(b, "stopped") && !strings.Contains(b, "mixed") {
				moves++
				continue
			}
			keep = append(keep, b)
		}
		if moves > 0 {
			keep = append(keep, fmt.Sprintf("%d mixer and plug-in moves", moves))
		}
		s += " · before: " + strings.Join(keep, "; ")
	}
	return s
}

// stepWhy says what the longest step was doing: Ruby collecting its
// garbage, or this program short of a processor.
func stepWhy(t live.Timing) string {
	if t.StepMax < 50*time.Millisecond {
		return ""
	}
	var w []string
	if t.StepGCs > 0 {
		w = append(w, fmt.Sprintf("%d of Ruby's collections, %d full", t.StepGCs, t.StepMajorGCs))
	}
	if t.StepCPU >= 0 {
		w = append(w, fmt.Sprintf("%s of processor for all of susynth-sonicpi", round(t.StepCPU)))
	}
	if len(w) == 0 {
		return ""
	}
	return " (" + strings.Join(w, "; ") + ")"
}
