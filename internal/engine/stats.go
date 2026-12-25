package engine

import (
	"math/bits"
	"runtime"
	"time"
)

// What the engine measures about itself while it runs, so "is the sound
// safe?" is a number and not a feeling: how long each block took to
// render against the time it had, how long the render waited for the
// engine's lock, how late the scheduler woke, how close notes came to
// arriving after their moment, and what the garbage collector did.
// Measuring costs two clock readings a block and no memory.

// Stats is a report of those measurements since ResetStats (or New).
type Stats struct {
	Blocks      int64         // blocks rendered
	BlockFrames int           // frames in a block (the last one's)
	Budget      time.Duration // the time a block of sound lasts: a render must take less

	Render50, Render99, Render999, RenderMax time.Duration
	OverBudget                               int64 // blocks that took longer than they last
	// StallMax is the longest a render was off the processor part-way
	// through a block: not working, waiting for the system to run it
	// again (measured on Linux)
	StallMax time.Duration
	// SetupMax is the longest a block spent starting notes and effects
	// before it made any sound: work that is not rendering
	SetupMax time.Duration
	// Load is the share of real time spent rendering: 0.25 is a quarter
	// of one processor core, 1 is as much sound as one core can make. It
	// is the mean since ResetStats, silence and all: what it was as the
	// sound dropped out is View.DropLoad
	Load float64

	// Realtime says the render thread runs at real-time priority, ahead of
	// ordinary programs; when not, RealtimeWhy says why (live only)
	Realtime    bool
	RealtimeWhy string

	// DeviceClock says the engine keeps time by what the sound device has
	// taken, not by the computer's clock; Drift is how much faster than
	// the computer's clock the device runs, in parts in a million, once
	// DriftKnown (live only)
	// Threads is how many threads made the sound: 1 when the render did
	// not share its work over the cores
	Threads int

	DeviceClock bool
	Drift       float64
	DriftKnown  bool

	LockWaitMax time.Duration       // the longest a render waited for the engine's lock
	WakeLateMax time.Duration       // the latest the scheduler woke after its time (live only)
	Underruns   int                 // times the output had caught up with the render (live only)
	DropsBy     [DropOutput + 1]int // of them, how many for each cause (DropCause)

	Hits       int64         // notes and other events started
	LateHits   int64         // of them, those that arrived after their moment
	LateWorst  time.Duration // and by how much, at worst
	MarginMin  time.Duration // the least time an event arrived ahead of its moment
	VoicesPeak int

	GCs            uint32        // garbage collections
	GCPauseMax     time.Duration // the longest of them stopped the program for
	AllocsPerBlock float64       // memory allocations per block, program-wide
}

// renderBuckets is a histogram of render times: bucket i counts renders
// of at least 2^(i-1) and less than 2^i microseconds (bucket 0: under 1).
const renderBuckets = 24

type statState struct {
	blocks     int64
	frames     int
	hist       [renderBuckets]int64
	renderMax  time.Duration
	renderSum  time.Duration
	setupMax   time.Duration
	stallMax   time.Duration
	over       int64
	lockMax    time.Duration
	wakeMax    time.Duration
	underBase  int
	dropsBy    [DropOutput + 1]int
	hits, late int64
	lateWorst  int64 // frames
	marginMin  int64 // frames
	marginSet  bool
	voicesPeak int
	gcBase     uint32
	mallocBase uint64
	realtime   bool
	rtWhy      string
	threads    int
	devClock   bool
	drift      float64
	driftOK    bool
}

// ResetStats starts the measurements again from nothing.
func (e *Engine) ResetStats() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	e.mu.Lock()
	e.stat = statState{underBase: e.underruns, gcBase: m.NumGC, mallocBase: m.Mallocs,
		realtime: e.stat.realtime, rtWhy: e.stat.rtWhy,
		devClock: e.stat.devClock, drift: e.stat.drift, driftOK: e.stat.driftOK}
	e.mu.Unlock()
}

// noteRender records one block: lock waited for, then rendered in took.
// The caller holds the lock.
func (e *Engine) noteRender(frames int, waited, took time.Duration) {
	s := &e.stat
	s.blocks++
	s.frames = frames
	us := uint64(took / time.Microsecond)
	s.hist[min(bits.Len64(us), renderBuckets-1)]++
	s.renderSum += took
	e.tickWork += took
	e.tickWait += waited
	e.tickMade += time.Duration(frames) * time.Second / SampleRate
	if took > s.renderMax {
		s.renderMax = took
	}
	if took > time.Duration(frames)*time.Second/SampleRate {
		s.over++
	}
	if waited > s.lockMax {
		s.lockMax = waited
	}
	s.threads = 1
	if e.voiceJob.shared {
		s.threads = workPool.workers + 1
	}
	if len(e.voices) > s.voicesPeak {
		s.voicesPeak = len(e.voices)
	}
}

// noteHit records an event starting at frame at, as block [now, …) begins.
func (e *Engine) noteHit(at int64) {
	s := &e.stat
	s.hits++
	if late := e.samples - at; late > 0 {
		s.late++
		if late > s.lateWorst {
			s.lateWorst = late
		}
	}
}

// noteMargin records how far ahead of the render an event arrived.
func (e *Engine) noteMargin(at int64) {
	s := &e.stat
	if m := at - e.samples; !s.marginSet || m < s.marginMin {
		s.marginMin, s.marginSet = m, true
	}
}

// Stats reports the measurements so far.
func (e *Engine) Stats() Stats {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	e.mu.Lock()
	defer e.mu.Unlock()
	s := &e.stat
	frames := func(n int64) time.Duration { return time.Duration(n) * time.Second / SampleRate }
	out := Stats{
		Blocks: s.blocks, BlockFrames: s.frames, Budget: frames(int64(s.frames)),
		RenderMax: s.renderMax, OverBudget: s.over, SetupMax: s.setupMax, StallMax: s.stallMax,
		LockWaitMax: s.lockMax, WakeLateMax: s.wakeMax, Underruns: e.underruns - s.underBase, DropsBy: s.dropsBy,
		Hits: s.hits, LateHits: s.late, LateWorst: frames(s.lateWorst),
		VoicesPeak: s.voicesPeak, GCs: m.NumGC - s.gcBase,
		Realtime: s.realtime, RealtimeWhy: s.rtWhy,
		Threads: max(1, s.threads), DeviceClock: s.devClock, Drift: s.drift, DriftKnown: s.driftOK,
	}
	if s.marginSet {
		out.MarginMin = frames(s.marginMin)
	}
	out.Render50, out.Render99, out.Render999 = s.quantile(0.5), s.quantile(0.99), s.quantile(0.999)
	// the collector keeps its last 256 pauses
	for i := uint32(0); i < min(out.GCs, 256); i++ {
		if p := time.Duration(m.PauseNs[(m.NumGC-i+255)%256]); p > out.GCPauseMax {
			out.GCPauseMax = p
		}
	}
	if s.blocks > 0 && s.frames > 0 {
		out.Load = float64(s.renderSum) / float64(frames(s.blocks*int64(s.frames)))
	}
	if s.blocks > 0 {
		out.AllocsPerBlock = float64(m.Mallocs-s.mallocBase) / float64(s.blocks)
	}
	return out
}

// quantile is the upper edge of the bucket the q-th render falls in (so
// it never flatters), capped at the longest render seen.
func (s *statState) quantile(q float64) time.Duration {
	if s.blocks == 0 {
		return 0
	}
	want := int64(q*float64(s.blocks)) + 1
	var seen int64
	for i, n := range s.hist {
		if seen += n; seen >= want {
			return min(time.Duration(uint64(1)<<i)*time.Microsecond, s.renderMax)
		}
	}
	return s.renderMax
}
