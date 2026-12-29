// Package aheadtest has a source of sound for the tests of what plays a
// language of notes: one whose every sample is known. A note it sounds is a
// step, as high as its level, from its own frame for as long as it is held.
package aheadtest

import (
	"math"
	"slices"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Rate is the frames a second it makes.
const Rate = 48000

// Steps is a source of sound. Its fields are set before it is used.
type Steps struct {
	Voices, Samples []string

	mu    sync.Mutex
	notes []lang.Event
	other []lang.Event // the effects of the code, and the changes
	upTo  float64
	late  bool // it makes nothing in time
	said  []lang.Event
	Began int // how often it was told to forget
}

// Open gives s, as ahead.Options.Sound does.
func (s *Steps) Open(lang.Options) (ahead.Source, error) { return s, nil }

// Hang has it make nothing from now on, or go on.
func (s *Steps) Hang(late bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.late = late
}

// Say has it say that something went wrong.
func (s *Steps) Say(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.said = append(s.said, lang.Event{Kind: lang.EventMistake, Text: text})
}

// Given are the notes it was given.
func (s *Steps) Given() []lang.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.notes)
}

func (s *Steps) Names() (voices, samples []string) { return s.Voices, s.Samples }

func (s *Steps) Sounds(ev lang.Event) bool {
	if ev.Drum != "" {
		return slices.Contains(s.Samples, ev.Drum)
	}
	return slices.Contains(s.Voices, ev.Voice)
}

func (s *Steps) Give(notes []lang.Event, upTo float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ev := range notes {
		if ev.Kind == lang.EventNote {
			s.notes = append(s.notes, ev)
		} else {
			s.other = append(s.other, ev)
		}
	}
	s.upTo = upTo
}

// Other is what it was given beside the notes. It makes nothing of it.
func (s *Steps) Other() []lang.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.other)
}

// span is the frames a note sounds in, and how high it is.
func span(ev lang.Event) (from, to int64, high float32) {
	from = int64(math.Round(ev.At * Rate))
	length, level := ev.Length, ev.Level
	if length == 0 {
		length = 0.1
	}
	if level == 0 {
		level = 0.5
	}
	return from, from + int64(math.Round(length*Rate)), float32(level)
}

func (s *Steps) Render(from int64, frames int, parts []string, into [][]float32, wait time.Duration) (missed bool) {
	to := from + int64(frames)
	ready := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return !s.late && s.upTo*Rate >= float64(to)-1e-6
	}
	for until := time.Now().Add(wait); !ready(); time.Sleep(time.Millisecond) {
		if !time.Now().Before(until) {
			for _, b := range into {
				clear(b)
			}
			return true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, part := range parts {
		clear(into[i])
		for _, ev := range s.notes {
			if ev.Part != part {
				continue
			}
			first, last, high := span(ev)
			for f := max(first, from); f < min(last, to); f++ {
				into[i][2*(f-from)] += high
				into[i][2*(f-from)+1] += high
			}
		}
	}
	s.notes = slices.DeleteFunc(s.notes, func(ev lang.Event) bool {
		_, last, _ := span(ev)
		return last <= to
	})
	return false
}

func (s *Steps) Rings(part string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.notes, func(ev lang.Event) bool { return ev.Part == part })
}

func (s *Steps) Restart() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notes, s.upTo = nil, 0
	s.Began++
}

func (s *Steps) Said() []lang.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	said := s.said
	s.said = nil
	return said
}

func (s *Steps) Close() error { return nil }
