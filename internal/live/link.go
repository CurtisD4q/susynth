package live

import (
	"math"
	"strconv"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/link"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
)

// Session is a Link session as the sequencer needs it (a *link.Link).
type Session interface {
	BeatAt(time.Time) float64
	TimeAt(beat float64) time.Time
	State() link.State
	SetTempo(bpm float64, at time.Time)
}

// linkTolerance is how far, in beats, the engine's grid may be from the
// session's before it is moved: about a third of a millisecond at 120 bpm.
// Smaller differences are the two clocks' rounding, not a change.
const linkTolerance = 0.0007

// SetLink has the sequencer follow a Link session (nil: stop following).
// quantum is a bar's length in beats: susynth-sonicpi's bar lines fall where the
// session's do, and the first run starts on one.
//
// Following means the engine's beat grid is the session's: its tempo, and
// its beats less a whole number of bars (so susynth-sonicpi still counts its own
// bars from 1). Code that keeps to the grid (use_bpm :link) is then in time
// with every peer; code with a tempo of its own (use_bpm 120) is not, as in
// Sonic Pi.
func (s *Seq) SetLink(l Session, quantum float64) {
	if quantum <= 0 {
		quantum = engine.BeatsPerCycle
	}
	s.mu.Lock()
	s.link, s.quantum, s.linkOff = l, quantum, 0
	s.mu.Unlock()
}

// SetLinkOffset moves susynth-sonicpi against the Link session by d: positive when
// susynth-sonicpi is heard late beside the other programs (its sound takes longer
// to reach the speakers than it knows), negative when it is early.
func (s *Seq) SetLinkOffset(d time.Duration) {
	s.mu.Lock()
	s.linkShift = d
	s.mu.Unlock()
}

// StartsIn is how long until the first run begins, while it waits for the
// Link session's bar line (0 when nothing is waiting).
func (s *Seq) StartsIn() time.Duration {
	s.mu.Lock()
	at, linked, running := s.startAt, s.link != nil, s.running
	s.mu.Unlock()
	if !linked || !running || at == 0 {
		return 0
	}
	// what is heard now is what was rendered a moment ago
	if d := at - s.Eng.Heard(); d > 0.02 {
		return time.Duration(d * float64(time.Second))
	}
	return 0
}

// Linked reports whether a Link session is being followed.
func (s *Seq) Linked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.link != nil
}

func (s *Seq) session() (Session, float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.link, s.quantum
}

// linkStart picks when a first run starts while following a session: on the
// session's next bar line at or after notBefore, which becomes beat 0 of
// susynth-sonicpi's grid. ok is false when no session is followed, or the engine is
// not playing to a device.
func (s *Seq) linkStart(notBefore float64) (at float64, ok bool) {
	l, q := s.link, s.quantum // s.mu is held by the caller
	if l == nil {
		return 0, false
	}
	wall, ok := s.Eng.WallAt(notBefore)
	if !ok {
		return 0, false
	}
	bar := link.NextBoundary(l.BeatAt(wall.Add(s.linkShift)), q)
	at, ok = s.Eng.SecAt(l.TimeAt(bar).Add(-s.linkShift))
	if !ok || at < notBefore {
		return 0, false
	}
	s.linkOff, s.startAt = bar, at
	s.Eng.SetGrid(engine.Grid{At: at, Beat: 0, BPM: l.State().Tempo})
	return at, true
}

// follow keeps the engine's grid on the session's. It is called often; it
// only moves the grid when the session has moved: a tempo change, a jump to
// another session's beat, or the clocks drifting past the tolerance.
func (s *Seq) follow() {
	l, q := s.session()
	if l == nil {
		return
	}
	now := s.Eng.Now()
	wall, ok := s.Eng.WallAt(now)
	if !ok {
		return
	}
	bpm := l.State().Tempo
	g := s.Eng.Grid()
	s.mu.Lock()
	running, off := s.running, s.linkOff
	wall = wall.Add(s.linkShift)
	s.mu.Unlock()
	if !running { // nothing to keep in time yet: just show the session's tempo
		if math.Abs(g.BPM-bpm) > 1e-6 {
			s.Eng.SetBPM(bpm)
		}
		return
	}
	want := l.BeatAt(wall) - off
	d := want - g.BeatAt(now)
	if math.Abs(d) >= q/2 {
		// the session's beat jumped (another session was joined): keep
		// susynth-sonicpi's own bar count as near as it was, and the bar lines true
		off += math.Round(d/q) * q
		want = l.BeatAt(wall) - off
		d = want - g.BeatAt(now)
		s.mu.Lock()
		s.linkOff = off
		s.mu.Unlock()
	}
	if math.Abs(d) > linkTolerance || math.Abs(g.BPM-bpm) > 1e-6 {
		s.Eng.SetGrid(engine.Grid{At: now, Beat: want, BPM: bpm})
	}
}

// sendGrid tells Ruby the engine's grid when it has changed since Ruby was
// last told (always, when force is set). The caller holds s.vm.
func (s *Seq) sendGrid(force bool) []rubyvm.Msg {
	g := s.Eng.Grid()
	s.mu.Lock()
	same := g == s.gridSent
	s.mu.Unlock()
	if (same && !force) || !s.VM.IsReady() {
		return nil
	}
	ms, err := s.VM.Grid(g.At, g.Beat, g.BPM)
	if err == nil {
		// only a grid Ruby has taken counts as told: one sent while it was
		// starting, or that failed, goes again on the next tick
		s.mu.Lock()
		s.gridSent = g
		s.mu.Unlock()
	}
	return ms
}

// linkTempo is set_link_bpm! from code: the session's tempo when one is
// followed, susynth-sonicpi's own otherwise, from time t of the code.
func (s *Seq) linkTempo(m rubyvm.Msg) {
	bpm, err := strconv.ParseFloat(m.Arg(0), 64)
	if err != nil || bpm <= 0 {
		return
	}
	t, _ := strconv.ParseFloat(m.Arg(1), 64)
	if l, _ := s.session(); l != nil {
		if wall, ok := s.Eng.WallAt(t); ok {
			s.mu.Lock()
			wall = wall.Add(s.linkShift)
			s.mu.Unlock()
			l.SetTempo(bpm, wall)
			return
		}
	}
	s.Eng.SetBPMAt(bpm, t)
}
