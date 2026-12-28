package voicehost

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// source is the voices of one set that plays (ahead.Source): a player in the
// helper, or in the one that was started in its place. The player is opened with
// the first note, as a set is tried on an engine nobody hears before it plays.
type source struct {
	h    *Host
	rate int
	gave chan struct{} // more has been given

	mu     sync.Mutex // held over nothing that waits
	p      *voicehelp.Player
	begun  bool             // it has had a player
	lost   bool             // and lost it, with the sound it had
	slots  map[string]int   // the parts', in the player's memory
	last   map[string]int64 // the frame each part's last note starts at
	notes  []voicehelp.Note // those to come, for a helper started again
	upTo   float64
	at     int64 // the frame that all before has been heard
	full   bool  // that there are too many parts has been said
	said   []lang.Event
	idx    []int // Render's own
	closed bool
}

var _ interface {
	ahead.Source
	ahead.Named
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
	used := [voicehelp.Slots]bool{}
	for p, i := range s.slots {
		if s.rings(p) {
			used[i] = true
		} else {
			delete(s.slots, p) // it is over, and gets one again with its next note
		}
	}
	for i, u := range used {
		if !u {
			s.slots[part] = i
			return i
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

func (s *source) Give(notes []lang.Event, upTo float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.notes = slices.DeleteFunc(s.notes, func(n voicehelp.Note) bool { return s.frame(n.At) < s.at })
	given := make([]voicehelp.Note, 0, len(notes))
	for _, ev := range notes {
		slot := s.slot(ev.Part)
		if slot < 0 {
			continue
		}
		s.last[ev.Part] = max(s.last[ev.Part], s.frame(ev.At))
		given = append(given, voicehelp.Note{Slot: slot, Event: ev})
	}
	if room := mostNotes - len(s.notes); room > 0 {
		s.notes = append(s.notes, given[:min(room, len(given))]...)
	}
	s.upTo = upTo
	switch {
	case s.p != nil:
		s.give(given)
	case !s.begun && len(given) > 0:
		s.open(s.h.now())
	}
	select {
	case s.gave <- struct{}{}:
	default:
	}
}

func (s *source) give(notes []voicehelp.Note) {
	if err := s.p.Give(notes, s.upTo); err != nil {
		s.say(0, "a note cannot be given to the voices: "+err.Error())
	}
}

// open opens a player in the helper of l, from the frame that has come, and gives
// it what is to come. s.mu is held.
func (s *source) open(l *voicehelp.Line) {
	s.begun = true
	if l == nil {
		s.lost = true // one that comes is told of this set (Host.goOn)
		return
	}
	p, err := l.Open(s.rate)
	if err != nil {
		if s.lost = true; !errors.Is(err, voicehelp.ErrGone) { // which is said by the host
			s.say(0, "the voices do not play this set: "+err.Error())
		}
		return
	}
	if s.p = p; s.at > 0 {
		p.Restart(s.at)
	}
	s.give(slices.DeleteFunc(slices.Clone(s.notes), func(n voicehelp.Note) bool { return s.frame(n.At) < s.at }))
}

// goOn has the set play on in a helper that was started in the place of one that
// is gone.
func (s *source) goOn(l *voicehelp.Line) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.begun {
		return
	}
	if s.p != nil {
		// the notes it was at as it ended are not given to the next: one of them
		// may be what ended it
		past := s.p.Made() + voicehelp.Chunk
		s.notes = slices.DeleteFunc(s.notes, func(n voicehelp.Note) bool { return s.frame(n.At) < past })
		s.p.Close()
		s.p = nil
	}
	s.lost = s.at > 0 || len(s.last) > 0
	s.open(l)
}

func (s *source) Render(from int64, frames int, parts []string, into [][]float32, wait time.Duration) (missed bool) {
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
			}
			break
		}
	}
	s.mu.Lock()
	p, lost, given := s.p, s.lost, s.frame(s.upTo) >= to
	begun := s.begun
	s.lost = false
	s.at = from
	defer func() { // what it has read is over, and not what it reads now
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.at == from { // and not begun again meanwhile
			s.at = to
		}
	}()
	s.idx = s.idx[:0]
	for _, part := range parts {
		slot, ok := s.slots[part]
		if !ok {
			slot = -1
		}
		s.idx = append(s.idx, slot)
	}
	s.mu.Unlock()
	if p == nil || p.Stopped() {
		for _, x := range into {
			clear(x)
		}
		// one who hears it has been told that the helper stopped
		return wait > 0 && (begun || !given)
	}
	made := p.Render(from, frames, s.idx, into, max(0, time.Until(until)))
	if wait > 0 { // for a file, what was lost is a hole
		return !made || lost
	}
	return !made && given && !lost
}

func (s *source) givenTo(frame int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed || s.frame(s.upTo) >= frame
}

// rings reports whether a part sounds, or has a note to come. s.mu is held.
func (s *source) rings(part string) bool {
	yet := s.at
	if s.p != nil && !s.p.Stopped() {
		yet = min(yet, s.p.Made()) // a helper that is late has not begun it, though its moment is past
	}
	if last, ok := s.last[part]; ok && last >= yet {
		return true
	}
	slot, ok := s.slots[part]
	return ok && s.p != nil && s.p.Rings(slot, s.at)
}

func (s *source) Rings(part string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rings(part)
}

func (s *source) forget() {
	s.slots, s.last, s.notes = map[string]int{}, map[string]int64{}, nil
	s.upTo, s.at, s.full, s.lost = 0, 0, false, false
}

func (s *source) Restart() {
	s.mu.Lock()
	s.forget()
	if s.p != nil {
		s.p.Restart(0)
	} else {
		s.begun = false // the next note opens one, if the helper runs then
	}
	s.mu.Unlock()
	s.h.try()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.p != nil {
		s.p.Close()
		s.p = nil
	}
	select {
	case s.gave <- struct{}{}:
	default:
	}
	return nil
}
