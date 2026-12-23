package live

import (
	"fmt"
	"hash/fnv"
	"math"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// A set's lfo lines (glicol.LFOs) have plug-ins' controls move by
// themselves. Each block of sound the engine asks modulate, with the beat
// the block starts on, and modulate sets every such control through the
// plug-in host: so an lfo keeps the engine's time, a section's own tempo
// included, and a render makes the same sound each time.

// How far an lfo line has come.
const (
	lfoWaits  = iota // its plug-in has not said what controls it has
	lfoMoves         // it moves its control
	lfoFailed        // it cannot: no such plug-in or control (said once)
)

// lfo is one control that moves by itself.
type lfo struct {
	songmodel.LFO
	names  []string // the plug-in, and the copies a group line made of it
	state  int
	lo, hi float64 // the control's range
	// centre is the value it swings about: what a set line in the code
	// gives the control (coded), else where the control stood when the
	// plug-in was first asked.
	centre float64
	coded  bool
	asked  int    // times its plug-in was asked where the control stands
	seed   uint64 // random's, from the plug-in's and the control's names
}

// lfoSet is the lfos that play: replaced whole when they change, so the
// audio thread reads one without waiting. last is the audio thread's own:
// the value each last sent.
type lfoSet struct {
	host plugin.Host
	list []lfo
	last []float64
}

func lfoKey(plug, control string) string {
	return strings.ToLower(strings.TrimSpace(plug)) + "\x00" + plugin.ParamKey(control)
}

// setLFOs takes the code's lfo lines as the ones that play. One the code
// had before keeps what it found of its control; a control whose line has
// gone is put back where it swung about.
func (s *Seq) setLFOs(code string, host plugin.Host) {
	s.presetMu.Lock()
	want := glicol.LFOs(code)
	old := s.lfos.Load()
	if len(want) == 0 && old == nil {
		s.presetMu.Unlock()
		return
	}
	had := map[string]lfo{}
	if old != nil {
		for _, l := range old.list {
			had[lfoKey(l.Plug, l.Control)] = l
		}
	}
	coded := map[string]float64{}
	for _, ps := range glicol.PlugSets(code) {
		coded[lfoKey(ps.Plug, ps.Control)] = ps.Value
	}
	copies := glicol.PlugCopies(code)
	next := &lfoSet{host: host}
	for _, w := range want {
		k := lfoKey(w.Plug, w.Control)
		l := lfo{LFO: w, names: append([]string{w.Plug}, copies[strings.ToLower(w.Plug)]...)}
		h := fnv.New64a()
		h.Write([]byte(k))
		l.seed = h.Sum64()
		if o, ok := had[k]; ok && o.state != lfoWaits {
			l.state, l.lo, l.hi, l.centre = o.state, o.lo, o.hi, o.centre
		}
		if v, ok := coded[k]; ok {
			l.centre, l.coded = v, true
			if l.state == lfoMoves {
				l.centre = max(l.lo, min(l.hi, v))
			}
		}
		delete(had, k)
		next.list = append(next.list, l)
	}
	if host != nil {
		for _, o := range had { // its line has gone: the control stands where it swung about
			if o.state == lfoMoves {
				for _, name := range o.names {
					host.Set(name, o.Control, o.centre, 0)
				}
			}
		}
	}
	s.storeLFOs(next)
	s.presetMu.Unlock()
	s.findLFOs()
}

// storeLFOs has the audio thread play set from its next block.
// s.presetMu is held.
func (s *Seq) storeLFOs(set *lfoSet) {
	if len(set.list) == 0 {
		s.lfos.Store(nil)
		s.Eng.SetModulator(nil)
		return
	}
	set.last = make([]float64, len(set.list))
	for i := range set.last {
		set.last[i] = math.NaN()
	}
	s.lfos.Store(set)
	s.Eng.SetModulator(s.modulate)
}

// lfoParams is a host that lists a plug-in's controls, and lfoValues one
// that says what a set has set them to.
type (
	lfoParams interface {
		Params(name string) []plugin.Param
	}
	lfoValues interface {
		Values(name string) map[uint32]float64
	}
	// lfoNow says where a plug-in's controls stand: nil until it has been
	// asked and has answered.
	lfoNow interface {
		Now(name string) map[uint32]float64
	}
)

// lfoNowTries is how many times an lfo waits for its plug-in to say where
// its control stands before it takes the control's default.
const lfoNowTries = 200

// findLFOs asks the plug-ins that are ready by now for the controls the
// waiting lfo lines name: each control's range, and where it stands. A
// control the plug-in does not have is said once, with the names near it.
// It is called as the code runs and, while any line waits, as the set
// plays (a plug-in loads beside the music); never on the audio thread.
func (s *Seq) findLFOs() {
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	cur := s.lfos.Load()
	if cur == nil {
		return
	}
	var next *lfoSet
	for i, l := range cur.list {
		if l.state != lfoWaits {
			continue
		}
		got, why := findLFO(l, cur.host)
		if got.state == lfoWaits {
			if got.asked != l.asked { // it asked where its control stands: the count is kept
				if next == nil {
					next = &lfoSet{host: cur.host, list: append([]lfo(nil), cur.list...)}
				}
				next.list[i] = got
			}
			continue
		}
		if why != "" {
			s.note(Note{Kind: "log", Warn: true, Line: l.Line, Text: why})
		}
		if next == nil {
			next = &lfoSet{host: cur.host, list: append([]lfo(nil), cur.list...)}
		}
		next.list[i] = got
	}
	if next != nil {
		s.storeLFOs(next)
	}
}

// findLFO is l with its control found on host, or failed (why says what to
// tell the person, if anything), or still waiting.
func findLFO(l lfo, host plugin.Host) (lfo, string) {
	fail := func(why string) (lfo, string) {
		l.state = lfoFailed
		return l, why
	}
	if host == nil {
		return fail("") // plug-ins cannot run here: said where the plug-in is named
	}
	switch host.Status(l.Plug) {
	case plugin.Pending:
		return l, ""
	case plugin.Failed:
		return fail("") // not loaded: said by the host
	}
	ph, ok := host.(lfoParams)
	if !ok {
		return fail("lfo: " + l.Plug + "'s controls cannot be read here, so " + strconv.Quote(l.Control) + " does not move")
	}
	p, why := LFOControl(l.Plug, l.Control, ph.Params(l.Plug))
	if why != "" {
		return fail(why)
	}
	l.lo, l.hi = p.Min, p.Max
	if !l.coded {
		// where the control stands: what the set gave it, else what the
		// plug-in has it at (a preset's value, or its patch's), and its
		// default only if the plug-in does not say
		l.centre = p.Default
		found := false
		if vh, ok := host.(lfoValues); ok {
			if v, set := vh.Values(l.Plug)[p.ID]; set {
				l.centre, found = v, true
			}
		}
		if nh, ok := host.(lfoNow); ok && !found {
			now := nh.Now(l.Plug)
			if now == nil && l.asked < lfoNowTries {
				l.asked++
				return l, "" // not answered yet: asked again
			}
			if v, has := now[p.ID]; has {
				l.centre = v
			}
		}
	}
	l.centre = max(l.lo, min(l.hi, l.centre))
	l.state = lfoMoves
	return l, ""
}

// LFOControl is the control of plug that an lfo line names, among the
// controls the plug-in lists; why says, for the person, that the plug-in
// has no such control (with the names near it) or that it cannot move.
func LFOControl(plug, control string, ps []plugin.Param) (p plugin.Param, why string) {
	return PlugControl("lfo", plug, control, ps)
}

// PlugControl is the control of plug that a line of kind (lfo, midi)
// names, among the controls the plug-in lists; why says, for the person
// and beginning with the kind, that the plug-in has no such control (with
// the names near it) or that it cannot move.
func PlugControl(kind, plug, control string, ps []plugin.Param) (p plugin.Param, why string) {
	want := plugin.ParamKey(control)
	var like []string
	for _, p := range ps {
		k := plugin.ParamKey(p.Name)
		if k != want {
			if want != "" && strings.Contains(k, want) && len(like) < 6 {
				like = append(like, strconv.Quote(p.Name))
			}
			continue
		}
		if p.Max > p.Min {
			return p, ""
		}
		return p, fmt.Sprintf("%s: %s's %q has no range to move over", kind, plug, p.Name)
	}
	hint := "susynth-glicol plugins " + strconv.Quote(plug) + " lists its controls"
	if len(like) > 0 {
		hint = "did you mean " + strings.Join(like, ", ") + "?"
	}
	return p, fmt.Sprintf("%s: plug-in %s has no control named %q, so nothing moves; %s", kind, plug, control, hint)
}

// lfoWave is a shape's height, -1 to 1, at beat: every shape but random
// starts a cycle at the middle or the bottom of its swing, on a beat that
// is a whole number of cycles from the set's first.
func lfoWave(l *lfo, beat float64) float64 {
	c := beat / l.Beats
	p := c - math.Floor(c)
	switch l.Shape {
	case "triangle":
		q := p + 0.75
		return 4*math.Abs(q-math.Floor(q)-0.5) - 1
	case "saw":
		return 2*p - 1
	case "square":
		if p < 0.5 {
			return 1
		}
		return -1
	case "random": // a new height each cycle, the same each time the set plays
		x := l.seed + uint64(int64(math.Floor(c)))*0x9E3779B97F4A7C15
		x ^= x >> 30
		x *= 0xBF58476D1CE4E5B9
		x ^= x >> 27
		x *= 0x94D049BB133111EB
		x ^= x >> 31
		return float64(x>>11)/float64(1<<52) - 1
	}
	return math.Sin(2 * math.Pi * p)
}

// lfoValue is where l has its control at beat.
func lfoValue(l *lfo, beat float64) float64 {
	return max(l.lo, min(l.hi, l.centre+lfoWave(l, beat)*l.Depth*(l.hi-l.lo)/2))
}

// modulate is the engine's modulator (engine.SetModulator): on the audio
// thread, before each block, it sets every lfo's control to where the
// block's first beat has it. It makes nothing and waits for nothing.
func (s *Seq) modulate(beat float64) {
	set := s.lfos.Load()
	if set == nil || set.host == nil {
		return
	}
	for i := range set.list {
		l := &set.list[i]
		if l.state != lfoMoves {
			continue
		}
		v := lfoValue(l, beat)
		if v == set.last[i] {
			continue
		}
		set.last[i] = v
		for _, name := range l.names {
			set.host.Set(name, l.Control, v, 0)
		}
	}
}

// lfosWait says whether any lfo line still waits for its plug-in.
func (s *Seq) lfosWait() bool {
	set := s.lfos.Load()
	if set == nil {
		return false
	}
	for i := range set.list {
		if set.list[i].state == lfoWaits {
			return true
		}
	}
	return false
}
