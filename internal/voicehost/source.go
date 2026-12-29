package voicehost

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// view is a source's player and its parts at a moment. It is not changed.
type view struct {
	p             *voicehelp.Player
	begun, closed bool
	slots         map[string]int
	last          map[string]int64
}

// show has the thread that renders go by what there is now. mu is held.
func (s *source) show() {
	s.view.Store(&view{s.p, s.begun, s.closed, maps.Clone(s.slots), maps.Clone(s.last)})
}

// source is the voices of one set that plays (ahead.Source): a player in the
// helper, or in the one that was started in its place. The player is opened with
// the first note, as a set is tried on an engine nobody hears before it plays.
type source struct {
	h    *Host
	rate int
	gave chan struct{} // more has been given

	// turn is held by who gives, starts again or lets go, over all of it: the
	// lines go in order. It is taken before mu, and never by the thread that
	// renders (Render and Rings, which wait for no lock).
	turn    sync.Mutex
	notes   []voicehelp.Note // those to come, for a helper started again; turn's
	effects []*effect        // and the effects that are open, in the order they opened; turn's
	till    float64          // and how far all are given, in seconds; turn's

	file     bool            // it is made for a file (ForAFile); turn's
	began    map[int]float64 // when a note began last in each slot, of such a set; turn's
	unroomed map[string]bool // the samples that were said to be silent in this run; turn's
	loading  atomic.Bool     // a sample is waited for, for a file

	mu    sync.Mutex
	p     *voicehelp.Player
	begun bool             // it has had a player
	slots map[string]int   // the parts', in the player's memory
	last  map[string]int64 // the frame each part's last note starts at

	// what the thread that renders goes by, which waits for no lock: view is a
	// copy of the above, made anew with each change
	view atomic.Pointer[view]
	upTo atomic.Int64 // the frame that all is given before
	at   atomic.Int64 // the frame that all before has been heard
	lost atomic.Bool  // it had a player and lost it, with the sound it had

	full   bool            // that there are too many parts has been said
	why    string          // why the helper before this one ended
	own    map[string]bool // the samples of the person's own that the helper sounds
	said   []lang.Event
	idx    []int // Render's own
	closed bool
}

var _ interface {
	ahead.Source
	ahead.Named
	ahead.Keeper
	ahead.FileMaker
} = (*source)(nil)

// mostNotes is the most notes kept for a helper started again.
const mostNotes = voicehelp.MostNotes

func (s *source) Names() (voices, samples []string) {
	n := s.h.Names()
	return n.Voices, n.Samples
}

func (s *source) Sounds(ev lang.Event) bool {
	n := s.h.Names()
	if ev.Drum != "" {
		return slices.Contains(n.Samples, ev.Drum)
	}
	return slices.Contains(n.Voices, ev.Voice)
}

func (s *source) player() *voicehelp.Player {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.p
}

func (s *source) frame(at float64) int64 { return int64(math.Round(at * float64(s.rate))) }

// slot is the part's in the memory, or -1 where there is none to be had. s.mu is
// held.
func (s *source) slot(part string) int {
	if i, ok := s.slots[part]; ok {
		return i
	}
	// one that nobody has had comes first. A part that is silent keeps its own while
	// there is another: an effect in it may sound on, too low to be said to, and
	// when it is over is not to go by when a note happened to be given
	now := view{p: s.p, slots: s.slots, last: s.last}
	for turn := range 2 {
		used := [voicehelp.Slots]bool{}
		for _, i := range s.slots {
			used[i] = true
		}
		if i := slices.Index(used[:], false); i >= 0 {
			s.slots[part] = i
			return i
		}
		for p := range s.slots {
			if turn == 0 && !now.rings(p, s.at.Load()) {
				delete(s.slots, p) // it is over, and gets one again with its next note
			}
		}
	}
	if !s.full {
		s.full = true
		s.say(0, fmt.Sprintf("more than %d parts sound at once, and the rest are silent", voicehelp.Slots))
	}
	return -1
}

func (s *source) say(line int, text string) {
	if len(s.said) < 256 {
		s.said = append(s.said, lang.Event{Kind: lang.EventMistake, Line: line, Text: text})
	}
}

// have is what Give and open need of what Render writes.
func (s *source) have() (p *voicehelp.Player, at int64, begun, closed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.p, s.at.Load(), s.begun, s.closed
}

func (s *source) Give(notes []lang.Event, upTo float64) {
	s.turn.Lock()
	defer s.turn.Unlock()
	_, at, _, closed := s.have()
	if closed {
		return
	}
	// each part's last note, and then a slot for each: all that needs mu
	last := map[string]int64{}
	for i := range notes {
		if notes[i].Kind != lang.EventNote {
			continue
		}
		last[notes[i].Part] = max(last[notes[i].Part], s.frame(notes[i].At))
	}
	slots := make(map[string]int, len(last))
	s.mu.Lock()
	for i := range notes { // in the order they come, for the slots there are
		part := notes[i].Part
		if _, had := slots[part]; had || notes[i].Kind != lang.EventNote {
			continue
		}
		if slots[part] = s.slot(part); slots[part] >= 0 {
			s.last[part] = max(s.last[part], last[part])
		}
		if len(slots) == len(last) {
			break
		}
	}
	own := s.own
	s.show()
	s.mu.Unlock()
	s.gone(at)
	given := make([]voicehelp.Note, 0, len(notes))
	for i := range notes {
		if notes[i].Kind != lang.EventNote { // of every part that plays into it, or whose note it is
			given = append(given, voicehelp.Note{Slot: -1, Event: notes[i]})
			continue
		}
		if slot := slots[notes[i].Part]; slot >= 0 {
			given = append(given, voicehelp.Note{Slot: slot, Own: own[notes[i].Drum], Event: notes[i]})
		}
	}
	if s.file {
		s.giveForAFile(given, upTo)
		return
	}
	room := mostNotes - len(s.notes)
	for _, n := range given {
		if n.Kind != lang.EventNote || room > 0 {
			s.notes = append(s.notes, n)
			room--
		}
	}
	if names := struck(given); len(names) > 0 {
		s.h.own.readyFor(s.h.now(), names, true, s.at.Load() > int64(s.rate)) // one that is only tried plays a moment
		if none := s.h.own.silent(names); none != nil {
			given = slices.DeleteFunc(given, func(n voicehelp.Note) bool { return n.Own && none[n.Drum] })
		}
	}
	s.pass(given, upTo)
}

// pass has the helper's player have notes, which s.notes has too, and opens one with the first of them. turn is held.
func (s *source) pass(given []voicehelp.Note, upTo float64) {
	p, _, begun, _ := s.have()
	if p != nil {
		s.give(p, given, upTo)
	}
	s.till = upTo
	if p == nil && !begun && len(given) > 0 {
		s.open(s.h.now())
	}
	s.upTo.Store(s.frame(upTo)) // once there is a player: a file that is made waits for this
	select {
	case s.gave <- struct{}{}:
	default:
	}
}

// give is written as it is given, which takes a moment for many notes: turn is
// held, and mu is not.
func (s *source) give(p *voicehelp.Player, notes []voicehelp.Note, upTo float64) {
	if err := p.Give(notes, upTo); err != nil {
		s.mu.Lock()
		s.say(0, "a note cannot be given to the voices: "+err.Error())
		s.mu.Unlock()
	}
}

// open opens a player in the helper of l, from the frame that has come, and gives
// it what is to come. turn is held, and mu is not.
func (s *source) open(l *voicehelp.Line) {
	var p *voicehelp.Player
	err := voicehelp.ErrGone
	if l != nil {
		p, err = l.Open(s.rate)
	}
	s.mu.Lock()
	s.begun = true
	at := s.at.Load()
	if err != nil {
		s.lost.Store(true)                      // one that comes is told of this set (Host.goOn)
		if !errors.Is(err, voicehelp.ErrGone) { // which is said by the host
			s.say(0, "the voices do not play this set: "+err.Error())
		}
		s.show()
		s.mu.Unlock()
		return
	}
	if at > 0 {
		p.Restart(at)
	}
	s.p = p
	s.show()
	s.mu.Unlock()
	s.gone(at)
	s.h.own.ready(l, struck(s.notes), true) // one that was started again has none of them
	s.give(p, slices.Concat(s.opened(), s.notes), s.till)
}

// effect is an effect that is open, and what it has been changed to.
type effect struct {
	voicehelp.Note
	now []lang.Option
	at  float64
}

// gone lets go of the notes before a frame. The effects opened before it are kept,
// as they were left, until they end. turn is held.
func (s *source) gone(frame int64) {
	s.notes = slices.DeleteFunc(s.notes, func(n voicehelp.Note) bool {
		if s.frame(n.At) >= frame {
			return false
		}
		switch n.Kind {
		case lang.EventEffect:
			s.effects = append(s.effects, &effect{Note: n})
		case lang.EventEffectEnd:
			s.effects = slices.DeleteFunc(s.effects, func(e *effect) bool { return e.ID == n.ID })
		case lang.EventChange:
			for _, e := range s.effects {
				if e.ID != n.ID {
					continue
				}
				e.at = n.At
				for _, o := range n.Options {
					if i := slices.IndexFunc(e.now, func(x lang.Option) bool { return x.Name == o.Name }); i >= 0 {
						e.now[i] = o
					} else {
						e.now = append(e.now, o)
					}
				}
			}
		}
		return true
	})
}

// opened is what a helper that is started again is told of the effects that are
// open: that they opened when they did, and what they were changed to since. turn is
// held.
func (s *source) opened() (out []voicehelp.Note) {
	for _, e := range s.effects {
		out = append(out, e.Note)
		if len(e.now) > 0 {
			out = append(out, voicehelp.Note{Slot: -1, Event: lang.Event{At: e.at, Kind: lang.EventChange, Part: e.Part, Line: e.Line, ID: e.ID, Options: slices.Clone(e.now)}})
		}
	}
	return out
}

// goOn has the set play on in a helper that was started in the place of one that
// is gone.
func (s *source) goOn(l *voicehelp.Line) {
	s.turn.Lock()
	defer s.turn.Unlock()
	was, _, begun, closed := s.have()
	if closed || !begun {
		return
	}
	if was != nil {
		// the notes it was at as it ended are not given to the next: one of them
		// may be what ended it
		past := was.Made() + voicehelp.Chunk
		s.gone(past)
	}
	s.mu.Lock()
	s.p = nil
	s.lost.Store(s.at.Load() > 0 || len(s.last) > 0)
	s.show()
	s.mu.Unlock()
	if was != nil {
		was.Close()
	}
	s.open(l)
}

func (s *source) Render(from int64, frames int, parts []string, into [][]float32, wait time.Duration) (missed bool) {
	if wait > 0 && frames > voicehelp.MostFrames { // for a file: what comes later may wait for what this reads (giveForAFile)
		some := make([][]float32, len(into))
		for off := 0; off < frames; off += voicehelp.MostFrames {
			n := min(frames-off, voicehelp.MostFrames)
			for i, x := range into {
				some[i] = x[2*off : 2*(off+n)]
			}
			missed = s.Render(from+int64(off), n, parts, some, wait) || missed
		}
		return missed
	}
	to := from + int64(frames)
	until := time.Now().Add(wait)
	if wait > 0 { // all that starts before the end of it is to have been given
		for !s.givenTo(to) {
			t := time.NewTimer(time.Until(until))
			select {
			case <-s.gave:
				t.Stop()
				continue
			case <-t.C:
				if s.loading.Load() { // it is at work: a long sample takes its time
					until = time.Now().Add(wait)
					continue
				}
			}
			break
		}
	}
	s.at.Store(from)
	defer s.at.CompareAndSwap(from, to) // what it has read is over, and not what it reads now; nor if it is begun again meanwhile
	v, lost, given := s.view.Load(), s.lost.Swap(false), s.upTo.Load() >= to
	p, begun := v.p, v.begun
	s.idx = s.idx[:0]
	for _, part := range parts {
		slot, ok := v.slots[part]
		if !ok {
			slot = -1
		}
		s.idx = append(s.idx, slot)
	}
	if p == nil || p.Stopped() {
		for _, x := range into {
			clear(x)
		}
		// one who hears it has been told that the helper stopped
		return wait > 0 && (begun || !given || lost)
	}
	made := p.Render(from, frames, s.idx, into, max(0, time.Until(until)))
	if wait > 0 { // for a file, what was lost is a hole
		return !made || lost
	}
	return !made && given && !lost
}

func (s *source) givenTo(frame int64) bool {
	return s.view.Load().closed || s.upTo.Load() >= frame
}

func (s *source) Rings(part string) bool { return s.view.Load().rings(part, s.at.Load()) }

// rings reports whether a part sounds at a frame or after it, or has a note to
// come.
func (v *view) rings(part string, at int64) bool {
	yet := at
	if v.p != nil && !v.p.Stopped() {
		yet = min(yet, v.p.Made()) // a helper that is late has not begun it, though its moment is past
	}
	if last, ok := v.last[part]; ok && last >= yet {
		return true
	}
	slot, ok := v.slots[part]
	return ok && v.p != nil && v.p.Rings(slot, at)
}

// forget has nothing given. turn and mu are held.
func (s *source) forget() {
	s.slots, s.last, s.notes, s.effects = map[string]int{}, map[string]int64{}, nil, nil
	s.full = false
	s.till = 0
	s.upTo.Store(0)
	s.at.Store(0)
	s.lost.Store(false)
	s.show()
}

func (s *source) Restart() {
	s.turn.Lock()
	defer s.h.try() // once turn is free, as it may give what plays again
	defer s.turn.Unlock()
	s.mu.Lock()
	s.forget()
	if s.p != nil {
		s.p.Restart(0)
	} else {
		s.begun = false // the next note opens one, if the helper runs then
		s.show()
	}
	s.mu.Unlock()
}

// Stopped is why the helper ended that sounded this set last; "" where none did.
func (s *source) Stopped() string {
	s.h.mu.Lock()
	l := s.h.line
	s.h.mu.Unlock()
	if l != nil && l.Err() != nil {
		return reason(l.Err())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.why
}

func (s *source) Said() []lang.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	said := s.said
	s.said = nil
	if s.p != nil {
		wrong, late := s.p.Said()
		for _, w := range wrong {
			said = append(said, lang.Event{Kind: lang.EventMistake, Line: w.Line, Text: w.Text})
		}
		if late > 0 {
			text := fmt.Sprintf("%d notes came too late for the voices, and were left out", late)
			if late == 1 {
				text = "1 note came too late for the voices, and was left out"
			}
			said = append(said, lang.Event{Kind: lang.EventMistake, Text: text})
		}
	}
	return said
}

func (s *source) Close() error {
	s.h.mu.Lock()
	delete(s.h.sources, s)
	s.h.mu.Unlock()
	s.turn.Lock()
	defer s.turn.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.file {
		s.h.own.done()
	}
	if s.p != nil {
		s.p.Close()
		s.p = nil
	}
	s.show()
	select {
	case s.gave <- struct{}{}:
	default:
	}
	return nil
}
