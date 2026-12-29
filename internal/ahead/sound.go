package ahead

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// Source makes the sound of a language's notes: the voices a module brings
// (internal/voicehost), beside the thread that makes the program's sound. A
// Player has one of its own, and its clock is in frames from when the Player
// began, or was last told to Restart. A note's time (lang.Event.At) is on
// that clock too, in seconds.
//
// Give, Restart and Close wait for nothing: a source that hangs costs the
// rest of the sound nothing. They are called one at a time. Render, Rings,
// Sounds and Said may be called as they are.
type Source interface {
	// Sounds reports whether it makes this note's sound. It depends on the
	// names alone, so the same note always has the same answer.
	Sounds(ev lang.Event) bool
	// Give hands it notes it sounds, in the order the language gave them, and
	// among them the effects the code opens and ends, and the changes
	// (lang.EventEffect and the two after it): all of those, whoever's note a
	// change is. Every one before upTo has now been given. notes is its to keep.
	Give(notes []lang.Event, upTo float64)
	// Render writes each part's sound for the frames from the clock's frame
	// "from" on: stereo, one sample of each side in turn, 2*frames long,
	// written over and not added. Where the sound is not there in time it
	// writes silence and reports missed. It waits at most wait, and with 0
	// not at all.
	Render(from int64, frames int, parts []string, into [][]float32, wait time.Duration) (missed bool)
	// Rings reports whether a part still sounds, or has a note to come.
	Rings(part string) bool
	// Restart forgets every note and every sound. The clock is 0 again.
	Restart()
	// Said gives what went wrong since the last asking.
	Said() []lang.Event
	Close() error
}

// Named is a Source that says what it can sound by name: a set is told of
// them (lang.Run).
type Named interface {
	Names() (voices, samples []string)
}

// Keeper is a Source that sounds samples of the person's own too, once it has them.
type Keeper interface {
	// Own tells it which there are now, as a set is run, and gives those it sounds: the
	// rest are the program's. One whose file has changed is read again, and it waits for none.
	Own(names []string) map[string]bool
	// Ready has it get samples that a set names, or strikes. It waits at most wait until it has
	// them, and with 0 not at all.
	Ready(names []string, wait time.Duration)
}

// FileMaker is a Source that is told whether its sound is made for a file, before a set is run: it
// then has all that a note needs before the note is due, and takes the time for it.
type FileMaker interface {
	ForAFile(file bool)
}

// silentSaid is how many blocks of the voices' sound are missed before that is
// said: a set that starts, or changes, may miss a few.
const silentSaid = 10

// due is an event that waits for its moment.
type due struct {
	lang.Event
	sounded bool // the source has it, or it is one that nothing can sound
	owed    bool // it is the end of a note that the set sent
}

// named is what a set that is run now is told it can name. call is held.
func (p *Player) named(r lang.Run) lang.Run {
	var own []string
	are := int64(0)
	if p.o.Samples != nil {
		own = p.o.Samples()
	}
	if p.o.SamplesAre != nil {
		are = p.o.SamplesAre()
	}
	p.mu.Lock()
	p.samples = are
	p.mine = make(map[string]bool, len(own))
	for _, n := range own {
		p.mine[n] = true
	}
	unheard := p.unheard
	p.mu.Unlock()
	if k, ok := p.src.(Keeper); ok {
		theirs := k.Own(own)
		p.mu.Lock()
		p.theirs = theirs
		p.mu.Unlock()
		if len(theirs) > 0 && p.o.Uses != nil && r.Code != "" {
			k.Ready(p.o.Uses(r.Code), unheard)
		}
	}
	r.Samples = own
	if p.o.Lengths != nil && len(own) > 0 {
		r.Lengths = p.o.Lengths(own)
	}
	if n, ok := p.src.(Named); ok {
		voices, samples := n.Names()
		r.Voices, r.Samples = voices, slices.Concat(own, samples)
	}
	return r
}

// sounds reports whether a note is the source's to sound. One that names a
// sample of the person's own is the one they mean, and the source's only where it sounds
// those too (Keeper). p.mu is held.
func (p *Player) sounds(ev lang.Event) bool {
	if ev.Kind != lang.EventNote {
		return false
	}
	if ev.Drum != "" && p.mine[ev.Drum] {
		return p.theirs[ev.Drum]
	}
	if p.src == nil { // it did not open: the note is silent, and nothing stands in for it
		return p.noSrc != nil
	}
	return p.src.Sounds(ev)
}

// beyond reports whether an event is for what sounds the notes, and for nothing
// else here.
func beyond(ev lang.Event) bool {
	return ev.Kind == lang.EventEffect || ev.Kind == lang.EventEffectEnd || ev.Kind == lang.EventChange
}

// mostCopies has the numbers that what sounds the notes is given stay below 1<<53, which
// is whole in any language's JSON: those that a language gives are below 1<<40.
const mostCopies = 1 << 13

// numbered is an event with its numbers made this Player's own: each copy of the
// language counts from 1, and what one opened may ring on under the next. An
// effect that opens is known until it ends (endAll). p.mu is held.
func (p *Player) numbered(ev lang.Event) lang.Event {
	if ev.ID > 0 {
		ev.ID += p.copies << 40
	}
	if ev.Into > 0 {
		ev.Into += p.copies << 40
	}
	switch ev.Kind {
	case lang.EventEffect:
		p.effects[ev.ID] = ev.Part
	case lang.EventEffectEnd:
		delete(p.effects, ev.ID)
	}
	return ev
}

// endAll ends the effects that a copy of the language opened, as it is let go: it
// will not say so. What it gave plays into them yet. call is held.
func (p *Player) endAll() {
	p.mu.Lock()
	var ends []lang.Event
	at := max(p.now(), p.upTo)
	for id, part := range p.effects {
		ends = append(ends, lang.Event{At: at, Kind: lang.EventEffectEnd, Part: part, ID: id})
	}
	clear(p.effects)
	p.owe()
	p.copies = (p.copies + 1) % mostCopies // long gone is what the first of them opened
	era := p.era
	p.mu.Unlock()
	if len(ends) > 0 {
		slices.SortFunc(ends, func(a, b lang.Event) int { return cmp.Compare(a.ID, b.ID) })
		p.give(ends, at, era)
	}
}

// dry says that a note goes by the effect that it is in, once for its line: a
// sample of the person's own that the source does not sound is sounded here. p.mu is held.
func (p *Player) dry(ev lang.Event) {
	if ev.Kind != lang.EventNote || ev.Into == 0 || p.src == nil || !p.mine[ev.Drum] || p.theirs[ev.Drum] || p.dried[ev.Line] || len(p.said) >= saidKept {
		return
	}
	if p.dried == nil {
		p.dried = map[int]bool{}
	}
	p.dried[ev.Line] = true
	p.said = append(p.said, lang.Event{At: ev.At, Kind: lang.EventMistake, Line: ev.Line,
		Text: ev.Drum + " is a sample of your own, and plays without the effect it is in"})
}

// give hands the source the notes that are its, unless the clock was started
// again since era. p.mu is not held.
func (p *Player) give(notes []lang.Event, upTo float64, era int) {
	if p.src == nil {
		return
	}
	p.order.Lock()
	defer p.order.Unlock()
	p.mu.Lock()
	base, now := float64(p.base)/p.rate, p.era
	p.mu.Unlock()
	if now != era {
		return
	}
	for i := range notes {
		notes[i].At -= base
	}
	p.src.Give(notes, upTo-base)
	p.mu.Lock()
	p.gave = upTo // Restart waits for order, so it is of now yet
	p.came.Broadcast()
	p.mu.Unlock()
}

// forget has the source forget every note, and its clock begin at the frame
// the Player's is at. p.mu is not held.
func (p *Player) forget(change func()) {
	p.order.Lock()
	defer p.order.Unlock()
	p.mu.Lock()
	change()
	// a note it has no more is not shown as one that sounds
	p.queue = slices.DeleteFunc(p.queue, func(d due) bool { return d.sounded })
	p.base, p.leaving, p.gave = p.clock, nil, p.now()
	p.era++
	clear(p.effects)
	clear(p.on)
	p.mu.Unlock()
	if p.src != nil {
		p.src.Restart()
	}
}

// partsNow are the parts to be given in this block: the set's, and any it had
// before that still sound. p.mu is held.
func (p *Player) partsNow() []string {
	if p.src == nil {
		return p.parts
	}
	p.leaving = slices.DeleteFunc(p.leaving, func(part string) bool {
		return slices.Contains(p.parts, part) || !p.src.Rings(part)
	})
	if len(p.leaving) == 0 {
		return p.parts
	}
	return slices.Concat(p.parts, p.leaving)
}

// silence gives each of the block's parts silence for its sound. It is Render's.
func (p *Player) silence(blk *lang.Block, frames int) {
	if len(blk.Parts) == 0 {
		return
	}
	for len(p.bufs) < len(blk.Parts) {
		p.bufs = append(p.bufs, nil)
	}
	for i := range blk.Parts {
		if cap(p.bufs[i]) < 2*frames {
			p.bufs[i] = make([]float32, 2*frames)
		}
		p.bufs[i] = p.bufs[i][:2*frames]
	}
	blk.Sound = p.bufs[:len(blk.Parts)]
	for _, b := range blk.Sound {
		clear(b)
	}
}

// sound fills in the block's sound, from the source where there is one.
// p.mu is not held: a file waits here, and the notes are given meanwhile.
func (p *Player) sound(blk *lang.Block, from int64, frames int, wait time.Duration) error {
	if p.silence(blk, frames); len(blk.Parts) == 0 || p.src == nil {
		return nil
	}
	missed := p.src.Render(from, frames, blk.Parts, blk.Sound, wait)
	if !missed {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.counts.Silent++
	if p.unheard > 0 && !p.closed { // a file is not to have a hole in it that nobody is told of
		why := "the voices did not answer"
		if s, ok := p.src.(interface{ Stopped() string }); ok && s.Stopped() != "" {
			why = "the voices stopped: " + s.Stopped()
		}
		p.broke = fmt.Errorf("%s, %.1f seconds into the set", why, float64(p.clock-int64(frames))/p.rate)
		return p.broke
	}
	return nil
}
