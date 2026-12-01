package engine

import "math"

// A piano roll that fits itself to only the notes in view jumps about: a
// high note scrolling out re-fits the whole grid, and a crash that hits
// once a bar adds a lane and takes it away again. So each loop keeps what
// it has played (its lowest and highest notes, the drums it has used), and
// the roll is laid out from what the loops still playing have played. It
// grows when a loop goes somewhere new; it shrinks only when a loop stops
// or the set is run again as a whole (ResetRollSpans).

// RollSpan is what has been played: a range of pitches, and drums.
type RollSpan struct {
	Pitched bool // Lo and Hi are set
	Lo, Hi  int  // MIDI notes
	Drums   map[string]bool
}

// Add takes in one note.
func (s *RollSpan) Add(n RollNote) {
	if n.rest() {
		return
	}
	if n.Drum != "" {
		if s.Drums == nil {
			s.Drums = map[string]bool{}
		}
		s.Drums[n.Drum] = true
		return
	}
	p := int(math.Round(n.Note))
	if !s.Pitched {
		s.Pitched, s.Lo, s.Hi = true, p, p
		return
	}
	s.Lo, s.Hi = min(s.Lo, p), max(s.Hi, p)
}

// Merge takes in what another span holds.
func (s *RollSpan) Merge(o RollSpan) {
	if o.Pitched {
		if !s.Pitched {
			s.Pitched, s.Lo, s.Hi = true, o.Lo, o.Hi
		} else {
			s.Lo, s.Hi = min(s.Lo, o.Lo), max(s.Hi, o.Hi)
		}
	}
	for d := range o.Drums {
		if s.Drums == nil {
			s.Drums = map[string]bool{}
		}
		s.Drums[d] = true
	}
}

// Empty reports whether nothing has been played.
func (s RollSpan) Empty() bool { return !s.Pitched && len(s.Drums) == 0 }

// ResetRollSpans starts each loop's record again from the notes it is
// sounding now and has still to play, so the roll fits the set as it is
// after it has been run as a whole, then grows as it plays.
func (e *Engine) ResetRollSpans() {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.samples - e.lead
	for _, t := range e.tracks {
		t.span = RollSpan{}
	}
	for _, n := range e.roll {
		if n.End >= now {
			if t := e.tracks[n.Name]; t != nil {
				t.span.Add(n)
			}
		}
	}
}

// rest reports whether n is a rest (:r, or a note with no pitch): it has
// no place on the roll, and must not stretch the range down to note 0.
func (n RollNote) rest() bool { return n.Drum == "" && n.Note <= 0 }
