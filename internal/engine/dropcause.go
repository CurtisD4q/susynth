package engine

import "time"

// DropCause is why the sound last dropped out, as far as the engine can
// tell at that moment.
type DropCause int

const (
	DropNone DropCause = iota
	// DropBusy: rendering took the time the sound lasted; the set is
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
)

// dropCauseOf tells why written fell short of heard (or the output ran
// dry): work is how long the blocks before took to render, late how late
// the render woke for this look, ahead how far ahead it renders.
func dropCauseOf(fellBehind bool, work, late, ahead time.Duration, realtime bool) DropCause {
	switch {
	case !fellBehind && work > ahead/2:
		return DropBusy // the render kept the output waiting
	case !fellBehind:
		return DropOutput
	case work >= late:
		return DropBusy
	case !realtime:
		return DropWaitedNoRT
	}
	return DropWaited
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
	return [...]string{"", "busy", "waited", "held up", "output"}[c]
}
