package engine

import "time"

// DropCause is why the sound last dropped out, as far as the engine can
// tell at that moment.
type DropCause int

const (
	DropNone DropCause = iota
	// DropBusy: rendering took longer than the sound lasts; the set is
	// more than this machine can play
	DropBusy
	// DropWaitedNoRT: the render woke late, and runs at ordinary
	// priority, so other programs went first
	DropWaitedNoRT
	// DropWaited: the render woke late although it runs at real-time
	// priority: the system held it up
	DropWaited
	// DropOutput: the output ran dry with sound ready for it: its
	// buffer is smaller than this machine keeps up with
	DropOutput
	// DropEffect: an effect that runs beside susynth did not answer, and
	// was waited for in vain
	DropEffect

	dropCauses // how many there are
)

// moment is one look of Run's at how far it has got: what it did since
// the look before.
type moment struct {
	work time.Duration // how long it rendered, less what others had of that
	made time.Duration // how much sound that made
	wait time.Duration // how long it waited for susynth's own lock
	gave time.Duration // how long it waited for effects that did not answer
	// held is how long it was held up: the time that went by past the
	// moment it was to look, or past the end of its work where that was
	// later, and the time within it that other programs had the processor.
	// A set that is too big looks late because it was rendering, and that
	// is not being held up; nor is the wait for the lock.
	held time.Duration
}

// stopped takes from the work a single stop part-way through a block, for
// off: the system gave the processor to something else. It is the system's
// when it is long, and longer than all else that was done. A set that waits
// for its effects or for the other cores does so a little in every block,
// and that is its own time.
func (m *moment) stopped(off, ahead time.Duration) {
	if off > ahead/2 && off > m.work-off {
		m.work -= off
		m.held += off
	}
}

// dropCauseOf tells why written fell short of heard, or the output ran
// dry (not fellBehind), from the look that found it. ahead is how far
// ahead it renders, last the cause of the dropout the look before found, if
// it found one.
func dropCauseOf(fellBehind bool, m moment, ahead time.Duration, realtime bool, last DropCause) DropCause {
	waited := DropWaitedNoRT
	if realtime {
		waited = DropWaited
	}
	own := m.work + m.wait
	switch {
	case m.gave > ahead/2:
		return DropEffect // whatever that wait is counted as below
	case !fellBehind && m.work > ahead/2:
		return DropBusy // the render kept the output waiting
	case !fellBehind && m.work+m.held > ahead/2:
		return waited // so did what held it up
	case !fellBehind:
		return DropOutput
	case m.work-m.made > ahead/2:
		return DropBusy // whatever else held it up, this is enough by itself
	case m.held > own, own < m.made && own+m.held > m.made:
		return waited // the second: by itself it would have kept up
	case m.work < m.made && last != DropNone:
		// it makes sound faster than it is heard, and has not caught up
		// yet with what it lost before
		return last
	}
	return DropBusy
}

// recent is what Run did at its last looks.
type recent struct {
	at   [64]moment
	next int
}

func (r *recent) add(m moment) {
	r.at[r.next%len(r.at)] = m
	r.next++
}

// load is the share of real time the rendering took over the last looks
// that made as much sound as over: 1 is as much as it can do. It is of
// this moment, not of the time since the program started (Stats.Load).
func (r *recent) load(over time.Duration) float64 {
	var work, made time.Duration
	for i := 1; i <= min(r.next, len(r.at)) && made < over; i++ {
		m := r.at[(r.next-i)%len(r.at)]
		work, made = work+m.work, made+m.made
	}
	if made == 0 {
		return 0
	}
	return float64(work) / float64(made)
}

// Realtime says whether the render runs at real-time priority, and when
// not, why; live is false until it has started playing to an output.
func (e *Engine) Realtime() (on bool, why string, live bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.stat.realtime, e.stat.rtWhy, e.live
}

// Short names the cause in a word or two.
func (c DropCause) Short() string {
	return [...]string{"", "busy", "waited", "held up", "output", "effect"}[c]
}
