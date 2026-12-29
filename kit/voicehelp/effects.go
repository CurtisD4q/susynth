package voicehelp

import (
	"fmt"
	"maps"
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

// Sized is Effects that may hold only so much memory, all of a player's together.
// Which are left out, where a set asks for more, goes by the frame each begins on
// and the order of the notes there, and by nothing else: so a set sounds the same
// each time.
type Sized interface {
	Effects
	// Holds is how many bytes the effect that ev opens holds, for one part. It is asked again
	// with the options as they are, for one that is changed: it may hold more then.
	Holds(ev lang.Event) int64
	// Most is how many all of a player's may hold, and what a person can do who has asked for more, as a sentence.
	Most() (bytes int64, advice string)
}

// Releaser is an Effect that is told when it is done with: it is not asked anything after
// that, and what it holds can be used for another. It is told on the thread that makes the
// sound, or, for one that was never heard, on another.
type Releaser interface {
	Effect
	Release()
}

// An Effect can have a method Skip(frames int) too, as a Skipper has: options that slide, and what
// moves by itself, are then in time after a while that was not made.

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
	closed  bool // its end has been given, though it may be to come: no note after that is in it
	ended   bool
	killed  bool
	changes int                    // how often it has been changed
	now     map[string]lang.Option // and what those left its options at
	units   map[int]*unit          // by slot
}

// unit is a part's own of an effect.
type unit struct {
	of   *opened
	slot int
	in   *unit          // nil: it sounds in the part itself
	make func() *making // begins to make it, on a thread of its own
	made *making        // nil: that has not begun
	fx   Effect         // set as it begins; nil: what plays into it goes by it
	room room           // Sized: what it holds, and whether that is counted yet

	begun   bool // something has played into it
	quiet   bool // nothing does now, and it has rung out
	gone    bool
	from    int64 // the frame it runs from
	busy    int64 // the end of the last frames something may have played into it
	buf     [2 * Block]float32
	changes []change // of the frames that are being made
}

// making is an effect that is being made.
type making struct {
	done  chan struct{}
	fx    Effect // set as done is closed
	wrong string // why there is none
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
	sized   Sized   // nil: they may hold what they like
	most    int64
	advice  string
	held    int64 // by those that have begun
	early   int64 // by those that are made ahead of their time, as there is room now
	wrong   func(line int, text string)
}

func newGraph(v Voices, rate int, wrong func(int, string)) *graph {
	makes, _ := v.(Effects)
	g := &graph{makes: makes, rate: rate, wrong: wrong, effects: map[int64]*opened{}}
	if g.sized, _ = v.(Sized); g.sized != nil {
		g.most, g.advice = g.sized.Most()
	}
	return g
}

// room is a unit's part of what they may hold.
type room struct {
	bytes int64
	of    *int64 // held, or early, of the graph; nil: it is counted in neither
}

// move has a room counted in another place, or in none (nil).
func (r *room) move(to *int64) {
	if r.of != nil {
		*r.of -= r.bytes
	}
	if r.of = to; to != nil {
		*to += r.bytes
	}
}

// ahead is the part of what the effects may hold, over it, for those that are made before their
// moment, of which some may turn out to have no room.
const ahead = 4

// fits reports whether a unit can be made before its moment.
func (g *graph) fits(u *unit) bool {
	return u.room.bytes <= g.most+g.most/ahead-g.held-g.early
}

// bytes is how many bytes a unit's effect holds with its options as they are now, and those given
// too. It is never said to hold less than it did.
func (g *graph) bytes(u *unit, more ...lang.Option) int64 {
	ev := u.of.ev
	ev.Options = slices.Clone(ev.Options)
	for _, name := range sorted(u.of.now) {
		ev.Options = append(ev.Options, u.of.now[name])
	}
	ev.Options = append(ev.Options, more...)
	return max(u.room.bytes, g.sized.Holds(ev))
}

// skip has the effects that run be where they are so many frames on, where they can.
func (g *graph) skip(frames int, wrong func(int, string)) {
	for _, u := range g.units {
		if s, ok := u.fx.(interface{ Skip(frames int) }); ok && u.begun {
			func() {
				defer u.failed("taken on", wrong)
				s.Skip(frames)
			}()
		}
	}
}

// letGo is for a unit that is done with.
func (u *unit) letGo() {
	if r, ok := u.fx.(Releaser); ok {
		r.Release()
	}
	u.fx = nil
	if m := u.made; m != nil { // it was not heard, and may be being made yet
		u.made = nil
		go func() {
			<-m.done
			if r, ok := m.fx.(Releaser); ok {
				r.Release()
			}
		}()
	}
}

func (g *graph) forget() {
	for _, u := range g.units {
		u.letGo()
	}
	clear(g.effects)
	g.held, g.early = 0, 0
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
	if e.in != nil && e.in.closed {
		e.in = nil
	}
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
// made where there is none yet. nil is no effect: also for a note that comes after the
// effect's end, whether what played into it is still there as the note is given or not.
func (g *graph) into(id int64, slot int, at int64) *unit {
	e := g.effects[id]
	if id == 0 || e == nil || e.closed {
		return nil
	}
	return g.unit(e, slot, at)
}

// close has no note that is given from here on play into an effect. Its end is told of with
// the notes, in the order of their times, and may come long before its moment.
func (g *graph) close(id int64) {
	if e := g.effects[id]; e != nil {
		e.closed = true
	}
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
	u := &unit{of: e, slot: slot, in: g.unit(e.in, slot, at)}
	e.units[slot] = u
	i := slices.IndexFunc(g.units, func(x *unit) bool { return x.of.deep < e.deep })
	if i < 0 {
		i = len(g.units)
	}
	g.units = slices.Insert(g.units, i, u)
	ev, after, makes := e.ev, max(0, at-e.at), g.makes
	u.make = func() *making {
		m := &making{done: make(chan struct{})}
		go func() {
			defer close(m.done)
			defer func() {
				if why := recover(); why != nil {
					m.fx, m.wrong = nil, fmt.Sprintf("%s failed as it was made: %v", ev.Voice, why)
				}
			}()
			fx, err := makes.Effect(ev, after)
			if err != nil {
				m.wrong = err.Error()
				return
			}
			m.fx = fx
		}()
		return m
	}
	if g.sized != nil {
		if u.room.bytes = max(0, g.sized.Holds(ev)); !g.fits(u) {
			return u // it is made when there is room (run), or as it begins
		}
		u.room.move(&g.early)
	}
	u.made = u.make()
	return u
}

// place finds room for a unit as it begins, and reports whether there is any.
func (g *graph) place(u *unit) bool {
	if g.sized == nil {
		return true
	}
	if u.of.changes > 0 {
		was := u.room.of
		u.room.move(nil)
		u.room.bytes = g.bytes(u)
		u.room.move(was)
	}
	if u.room.bytes > g.most-g.held {
		u.room.move(nil)
		return false
	}
	u.room.move(&g.held)
	return true
}

// change has an effect change at a frame, in every part that has one, and reports
// whether there is an effect of that number.
func (g *graph) change(id, at int64, options []lang.Option) bool {
	e := g.effects[id]
	if e == nil {
		return false
	}
	if e.now == nil {
		e.now = map[string]lang.Option{}
	}
	var full []*unit // those that would hold more, for which there is no room
	if g.sized != nil {
		for _, slot := range slices.Sorted(maps.Keys(e.units)) {
			u := e.units[slot]
			if !u.begun || u.room.of == nil {
				continue
			}
			to := g.bytes(u, options...)
			if to-u.room.bytes > g.most-g.held {
				full = append(full, u)
				g.wrong(e.ev.Line, fmt.Sprintf("there is no room for what the effect :%s is changed to: a set's effects may hold %d MB, and it stays as it was. %s", e.ev.Voice, g.most>>20, g.advice))
				continue
			}
			g.held += to - u.room.bytes
			u.room.bytes = to
		}
	}
	e.changes++
	for _, o := range options {
		if x, ok := o.Number(); ok && o.Name == "kill" && x != 0 {
			e.killed = true
		}
		e.now[o.Name] = o
	}
	for _, u := range e.units {
		if u.begun && !slices.Contains(full, u) {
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
func (g *graph) begin(u *unit, at int64, wrong func(int, string)) {
	for ; u != nil && !u.begun; u = u.in {
		why := ""
		if g.place(u) {
			if u.made == nil {
				u.made = u.make()
			}
			<-u.made.done
			u.fx, why = u.made.fx, u.made.wrong
		} else {
			u.letGo()
			why = fmt.Sprintf("there is no room for the effect :%s: a set's effects may hold %d MB. %s", u.of.ev.Voice, g.most>>20, g.advice)
		}
		u.made, u.make = nil, nil
		u.begun, u.from, u.busy = true, at, at
		if why != "" {
			wrong(u.of.ev.Line, why+": what is in it plays without it")
		}
		if u.fx != nil && u.of.changes > 0 { // what was changed before anything played into it
			var now, slides []lang.Option // where they are, and then how long the next change of each takes
			for _, name := range sorted(u.of.now) {
				o := u.of.now[name]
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

func sorted(m map[string]lang.Option) []string {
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
			u.room.move(nil)
			u.letGo()
		}
	}
	g.units = slices.DeleteFunc(g.units, func(u *unit) bool { return u.gone })
	for _, u := range g.units { // what had no room before its moment may have it now
		if g.sized != nil && u.make != nil && u.made == nil && g.fits(u) {
			u.room.move(&g.early)
			u.made = u.make()
		}
	}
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
