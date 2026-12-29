package voicehelp

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// The effects a set's code opens round some of its notes (lang.EventEffect). Each
// has a number, may lie in another, and is changed and ended as the code goes on.
// The code does not say which parts will play into it, and a loop that is inside
// one goes on when its block is over. So an effect that was opened is only known;
// each part that plays into it has one of its own (unit), made as its first note
// into it comes.

// Effects is Voices that put notes through the effects the code opens. Without
// it a note plays as if there were none, and that is said once.
type Effects interface {
	// Effect makes the effect that ev opens, for one part, whose first note
	// into it comes so many frames after it was opened: one that moves by
	// itself (a tremolo) is then where it would be. It is called on a thread of
	// its own, ahead of time. An error is why there is none: what plays into it
	// goes by it, and the person is told.
	Effect(ev lang.Event, after int64) (Effect, error)
}

// Effect is an effect as it runs, for one part. It is asked on the thread that
// makes the sound, for no more than Block frames at once.
type Effect interface {
	// Process turns what plays into it, in x, into what comes out of it: all of
	// it, with what goes round the effect. Stereo, one sample of each side in
	// turn, at the level a Voice's sound has.
	Process(x []float32)
	// Change has options of it change from the next frame on, as an
	// lang.EventChange says them.
	Change(options []lang.Option)
	// Rings is how long it may sound after the last sound into it, in seconds.
	Rings() float64
}

// Changer is a Voice that can be changed as it sounds: its options go on from
// its next frame as an lang.EventChange says them.
type Changer interface {
	Change(options []lang.Option)
}

const (
	// Block is how many frames an effect is given at once, at the most. A
	// player that has effects makes its sound in steps that end where an era's
	// count is a multiple of it, so that it does not depend on when it is asked.
	Block = 128
	// MostDeep is how many effects may lie in each other, and MostEffects how
	// many a player's parts may have together. What is past either goes by.
	MostDeep, MostEffects = 32, 1024
)

// opened is an effect the code opened, and has not ended or that still rings.
type opened struct {
	ev      lang.Event
	at      int64
	in      *opened // the effect it lies in; nil: none
	deep    int
	by      bool // it lies too deep, and what plays into it goes by it
	ended   bool
	killed  bool
	changes int                // how often it has been changed
	now     map[string]float64 // and what those left its options at
	units   map[int]*unit      // by slot
}

// unit is a part's own of an effect.
type unit struct {
	of    *opened
	slot  int
	in    *unit // nil: it sounds in the part itself
	made  chan struct{}
	fx    Effect // set as made is closed; nil: what plays into it goes by it
	wrong string // why

	begun   bool // something has played into it
	quiet   bool // nothing does now, and it has rung out
	gone    bool
	from    int64 // the frame it runs from
	busy    int64 // the end of the last frames something may have played into it
	buf     [2 * Block]float32
	changes []change // of the frames that are being made
}

// change is options that change, at a frame.
type change struct {
	at      int64
	options []lang.Option
}

// graph is a player's effects. All of it but what a unit's own thread makes is
// the thread's that makes the sound.
type graph struct {
	makes   Effects // nil: these voices have none
	rate    int
	effects map[int64]*opened
	units   []*unit // the deepest first; of those as deep, in the order they were asked for
	wrong   func(line int, text string)
}

func newGraph(v Voices, rate int, wrong func(int, string)) *graph {
	makes, _ := v.(Effects)
	return &graph{makes: makes, rate: rate, wrong: wrong, effects: map[int64]*opened{}}
}

func (g *graph) forget() {
	clear(g.effects)
	g.units = nil
}

// open knows an effect that the code opens. It is told as the effect comes, and
// not at its moment, so that what plays into it can be made ready.
func (g *graph) open(ev lang.Event, at int64) {
	if g.makes == nil {
		g.wrong(ev.Line, "these voices play no effects in the code: "+ev.Voice+" is not heard, and what is in it plays without it")
		return
	}
	if ev.ID == 0 || g.effects[ev.ID] != nil {
		return
	}
	e := &opened{ev: ev, at: at, in: g.effects[ev.Into], units: map[int]*unit{}}
	if e.in != nil {
		e.deep = e.in.deep + 1
	}
	if e.deep >= MostDeep {
		g.wrong(ev.Line, fmt.Sprintf("more than %d effects lie in each other, and the innermost are left out", MostDeep))
		e.by, e.deep = true, e.in.deep
	}
	g.effects[ev.ID] = e
}

// into is the part's own of an effect, for a note that starts at a frame: it is
// made where there is none yet. nil is no effect.
func (g *graph) into(id int64, slot int, at int64) *unit {
	if id == 0 {
		return nil
	}
	return g.unit(g.effects[id], slot, at)
}

func (g *graph) unit(e *opened, slot int, at int64) *unit {
	for e != nil && e.by {
		e = e.in
	}
	if e == nil {
		return nil
	}
	if u := e.units[slot]; u != nil {
		return u
	}
	if len(g.units) >= MostEffects {
		g.wrong(e.ev.Line, fmt.Sprintf("more than %d effects at once, and the rest are left out", MostEffects))
		return g.unit(e.in, slot, at)
	}
	u := &unit{of: e, slot: slot, in: g.unit(e.in, slot, at), made: make(chan struct{})}
	e.units[slot] = u
	i := slices.IndexFunc(g.units, func(x *unit) bool { return x.of.deep < e.deep })
	if i < 0 {
		i = len(g.units)
	}
	g.units = slices.Insert(g.units, i, u)
	ev, after, makes := e.ev, max(0, at-e.at), g.makes
	go func() {
		defer close(u.made)
		defer func() {
			if why := recover(); why != nil {
				u.fx, u.wrong = nil, fmt.Sprintf("%s failed as it was made: %v", ev.Voice, why)
			}
		}()
		fx, err := makes.Effect(ev, after)
		if err != nil {
			u.wrong = err.Error()
			return
		}
		u.fx = fx
	}()
	return u
}

// change has an effect change at a frame, in every part that has one, and reports
// whether there is an effect of that number.
func (g *graph) change(id, at int64, options []lang.Option) bool {
	e := g.effects[id]
	if e == nil {
		return false
	}
	if e.now == nil {
		e.now = map[string]float64{}
	}
	e.changes++
	for _, o := range options {
		if o.Name == "kill" && o.Value != 0 {
			e.killed = true
		}
		e.now[o.Name] = o.Value
	}
	for _, u := range e.units {
		if u.begun {
			u.changes = append(u.changes, change{at, options})
		}
	}
	return true
}

func (g *graph) end(id int64) {
	if e := g.effects[id]; e != nil {
		e.ended = true
	}
}

// begin has a unit, and those it lies in, run from a frame on, where they do not.
func (u *unit) begin(at int64, wrong func(int, string)) {
	for ; u != nil && !u.begun; u = u.in {
		<-u.made
		u.begun, u.from, u.busy = true, at, at
		if u.wrong != "" {
			wrong(u.of.ev.Line, u.wrong+": what is in it plays without it")
		}
		if u.fx != nil && u.of.changes > 0 { // what was changed before anything played into it
			var now, slides []lang.Option // where they are, and then how long the next change of each takes
			for _, name := range sorted(u.of.now) {
				o := lang.Option{Name: name, Value: u.of.now[name]}
				if strings.HasSuffix(name, lang.Slide) {
					slides = append(slides, o)
				} else {
					now = append(now, o)
				}
			}
			for _, options := range [][]lang.Option{now, slides} {
				if u.fx != nil && len(options) > 0 {
					u.change(options, wrong)
				}
			}
		}
	}
}

func sorted(m map[string]float64) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

func (u *unit) change(options []lang.Option, wrong func(int, string)) {
	defer u.failed("changed", wrong)
	u.fx.Change(options)
}

// failed is deferred: an effect that fails is left out from then on.
func (u *unit) failed(as string, wrong func(int, string)) {
	if why := recover(); why != nil {
		u.fx = nil
		wrong(u.of.ev.Line, fmt.Sprintf("%s failed as it was %s: %v: what is in it plays without it", u.of.ev.Voice, as, why))
	}
}

// process makes what comes out of a unit for the frames of a block, which is in
// its buf from the block's first frame on.
func (u *unit) process(block int64, frames int, wrong func(int, string)) {
	from := max(u.from, block)
	to := block + int64(frames)
	cut := func(end int64) {
		if u.fx == nil || end <= from {
			return
		}
		defer u.failed("played", wrong)
		x := u.buf[2*(from-block) : 2*(end-block)]
		u.fx.Process(x)
		for _, v := range x {
			if v != v || math.IsInf(float64(v), 0) {
				clear(x)
				u.fx = nil
				wrong(u.of.ev.Line, u.of.ev.Voice+" gave what is not sound, and is left out")
				return
			}
		}
		from = end
	}
	for _, c := range u.changes {
		cut(min(max(c.at, from), to))
		if u.fx != nil {
			u.change(c.options, wrong)
		}
	}
	u.changes = u.changes[:0]
	cut(to)
}

// run puts what the voices have played into the units through them, the deepest
// first, and adds what comes out to the parts. playing are the units that a voice
// plays into, and coming those of a note that is still to come.
func (g *graph) run(block int64, frames int, playing, coming func(*unit) bool, part func(slot int) []float32, wrong func(int, string)) {
	to := block + int64(frames)
	for _, u := range g.units {
		if !u.begun {
			continue
		}
		u.process(block, frames, wrong)
		out := part(u.slot)
		if u.in != nil {
			out = u.in.buf[:]
			if !u.quiet {
				u.in.busy = to
			}
		}
		if !u.of.killed {
			for i, v := range u.buf[:2*frames] {
				out[i] += v
			}
		}
		clear(u.buf[:])
	}
	// what is over is let go, the deepest first
	for _, u := range g.units {
		if coming(u) || playing(u) || slices.ContainsFunc(g.units, func(x *unit) bool { return x.in == u && !x.gone && !x.quiet }) {
			u.quiet = false
			continue
		}
		rings := 0.0
		if u.begun && u.fx != nil && !u.of.killed { // one that is not begun may be being made
			rings = u.rings(wrong)
		}
		u.quiet = float64(to-u.busy) >= rings*float64(g.rate)
		inner := slices.ContainsFunc(g.units, func(x *unit) bool { return x.in == u && !x.gone })
		if u.gone = u.quiet && !inner && (u.of.killed || u.of.ended && !g.holds(u.of)); u.gone {
			delete(u.of.units, u.slot)
		}
	}
	g.units = slices.DeleteFunc(g.units, func(u *unit) bool { return u.gone })
	for id, e := range g.effects {
		if e.ended && len(e.units) == 0 {
			delete(g.effects, id)
		}
	}
}

// holds reports whether an effect that is open lies in e, so that a note may play
// into e yet. It is not to go by whether that note has been given already: e
// would be made anew for it, without what it held.
func (g *graph) holds(e *opened) bool {
	for _, x := range g.effects {
		if !x.ended && !x.killed && x.lies(e) {
			return true
		}
	}
	return false
}

// lies reports whether e lies in another, at any depth.
func (e *opened) lies(in *opened) bool {
	for e = e.in; e != nil; e = e.in {
		if e == in {
			return true
		}
	}
	return false
}

func (u *unit) rings(wrong func(int, string)) float64 {
	defer u.failed("asked how long it rings", wrong)
	return u.fx.Rings()
}

// sounds reports whether an effect of a part may sound yet.
func (g *graph) sounds(slot int) bool {
	return slices.ContainsFunc(g.units, func(u *unit) bool { return u.slot == slot && u.begun && !u.quiet })
}
