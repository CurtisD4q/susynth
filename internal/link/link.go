package link

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// Config says how a Link starts.
type Config struct {
	// Tempo is the tempo of the session this peer starts on its own, until
	// it meets another (0: 120).
	Tempo float64
	// Transport is the network (nil: UDP on every network this machine is
	// on, as other Link programs use).
	Transport Transport
	// Log, optional, hears what the person should know: joined a session,
	// left alone.
	Log func(string)
	// OnChange, optional, is called after the tempo, the timeline, the
	// number of peers or the transport changes. It must not block.
	OnChange func()
}

// State is what a Link knows at one moment.
type State struct {
	Peers   int     // other programs in the session
	Tempo   float64 // beats a minute
	Playing bool    // the session's transport, for programs that share it
	// PlayingSince is the session beat the transport started or stopped at.
	PlayingSince float64
}

// view is everything a reader needs, swapped in whole.
type view struct {
	tl        timeline
	intercept int64
	peers     int
	ss        startStop
}

// Link is this program's place in a Link session. Its methods are safe from
// any goroutine; BeatAt and TimeAt never wait, so the audio code can use
// them.
type Link struct {
	cfg   Config
	base  time.Time // host time 0: host times are microseconds since this
	node  *node
	view  atomic.Pointer[view]
	calls chan func(*node)
	done  chan struct{}
	wg    sync.WaitGroup
	once  sync.Once
}

// Start joins the network. Stop it when done.
func Start(cfg Config) (*Link, error) {
	if cfg.Tempo <= 0 {
		cfg.Tempo = 120
	}
	if cfg.Transport == nil {
		tr, err := NewUDP()
		if err != nil {
			return nil, err
		}
		cfg.Transport = tr
	}
	l := &Link{cfg: cfg, base: time.Now(), calls: make(chan func(*node), 64), done: make(chan struct{})}
	l.node = newNode(cfg.Transport, l.micros, cfg.Tempo)
	l.node.log = cfg.Log
	l.publish()
	l.wg.Add(1)
	go l.run()
	return l, nil
}

func (l *Link) micros() int64 { return time.Since(l.base).Microseconds() }

// host turns a time into this Link's host time.
func (l *Link) host(t time.Time) int64 { return t.Sub(l.base).Microseconds() }

func (l *Link) publish() {
	n := l.node
	l.view.Store(&view{tl: n.cur.timeline, intercept: n.cur.intercept, peers: n.sessionPeers(), ss: n.ss})
}

func (l *Link) run() {
	defer l.wg.Done()
	n := l.node
	t := time.NewTicker(tick * time.Microsecond)
	defer t.Stop()
	after := func() {
		if n.changed {
			n.changed = false
			l.publish()
			if l.cfg.OnChange != nil {
				l.cfg.OnChange()
			}
		}
	}
	n.timers()
	after()
	for {
		select {
		case <-l.done:
			n.goodbye()
			return
		case p, ok := <-l.cfg.Transport.Packets():
			if !ok {
				return
			}
			n.handle(p)
		case f := <-l.calls:
			f(n)
		case <-t.C:
			n.timers()
		}
		after()
	}
}

// Stop says goodbye to the peers and leaves the network.
func (l *Link) Stop() {
	l.once.Do(func() {
		close(l.done)
		l.wg.Wait()
		l.cfg.Transport.Close()
	})
}

func (l *Link) call(f func(*node)) {
	select {
	case l.calls <- f:
	case <-l.done:
	}
}

// State is the session as it is now.
func (l *Link) State() State {
	v := l.view.Load()
	return State{Peers: v.peers, Tempo: v.tl.bpm(), Playing: v.ss.playing, PlayingSince: float64(v.ss.beats) / 1e6}
}

// BeatAt is the session's beat at time t. Every peer in the session agrees
// on it, so beats that are whole multiples of a bar's length are bar lines
// for all of them.
func (l *Link) BeatAt(t time.Time) float64 {
	v := l.view.Load()
	return v.tl.beats(l.host(t) + v.intercept)
}

// TimeAt is when the session reaches a beat, at the tempo it has now.
func (l *Link) TimeAt(beat float64) time.Time {
	v := l.view.Load()
	return l.base.Add(time.Duration(v.tl.ghost(beat)-v.intercept) * time.Microsecond)
}

// NextBoundary is the first beat at or after beat that is a whole multiple
// of quantum (a bar's length in beats): where a peer joining in should
// start so its bars line up with everyone's.
func NextBoundary(beat, quantum float64) float64 {
	if quantum <= 0 {
		return beat
	}
	return math.Ceil(beat/quantum-1e-9) * quantum
}

// SetTempo changes the session's tempo for everyone, from time at.
func (l *Link) SetTempo(bpm float64, at time.Time) {
	h := l.host(at)
	l.call(func(n *node) { n.setTempo(bpm, h) })
}

// SetPlaying starts or stops the session's transport, for the programs
// that share theirs, from time at.
func (l *Link) SetPlaying(on bool, at time.Time) {
	h := l.host(at)
	l.call(func(n *node) { n.setPlaying(on, h) })
}
