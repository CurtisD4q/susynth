package live

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/runner"
)

// Events plays code offline for seconds, as the editor would, and tells
// what happens before they are over, a line each, with the sample of the engine's clock it
// happens on: the chains heard whenever they change, every note (its
// chain, MIDI note, what plays it, how long it sounds, and where in the
// code it lights), a song's sections as they start, and what the set
// says in the log. With then, that set is run halfway through, as when it
// is opened and Alt+Enter runs it.
func Events(eng *engine.Engine, cacheDir, code string, seconds float64, then string) ([]string, error) {
	return EventsIn(chosen.Runner(), eng, cacheDir, code, seconds, then)
}

// EventsIn is Events for a set in the language l.
func EventsIn(l runner.Runner, eng *engine.Engine, cacheDir, code string, seconds float64, then string) ([]string, error) {
	s := NewIn(l, eng, cacheDir)
	defer s.Close()
	<-s.ready
	if err := s.Err(); err != nil {
		return nil, err
	}
	s.feed.forAFile()
	var out []string
	end := int64(seconds * engine.SampleRate)
	add := func(at int64, format string, a ...any) {
		if at >= end { // the sound is made a little further, for the limiter to look ahead
			return
		}
		out = append(out, fmt.Sprintf("%d ", at)+fmt.Sprintf(format, a...))
	}
	s.feed.mu.Lock()
	s.feed.record = func(at int64, ns []engine.ChainNote) {
		for _, n := range ns {
			line := fmt.Sprintf("note %s %.2f %s", n.Chain, n.Note, n.Voice)
			if n.Length > 0 {
				line += fmt.Sprintf(" %.3fs", n.Length)
			}
			if n.Level > 0 {
				line += fmt.Sprintf(" level %.2f", n.Level)
			}
			if n.Line > 0 {
				line += fmt.Sprintf(" lights %d:%d-%d %s", n.Line, n.From, n.To, n.Text)
			}
			add(at+int64(n.Frame), "%s", line)
		}
	}
	s.feed.mu.Unlock()
	said := 0
	tell := func(at int64) {
		notes := s.Notes()
		for _, n := range notes[min(said, len(notes)):] {
			switch {
			case n.Kind == "ran":
				add(at, "ran lines %d-%d", n.First, n.Last)
			case n.Kind == "err":
				add(at, "refused line %d: %s", n.Line, n.Text)
			case n.Text != "":
				where := ""
				if n.Line > 0 {
					where = fmt.Sprintf(" line %d", n.Line)
				}
				add(at, "log%s: %s", where, n.Text)
			}
		}
		said = len(notes)
	}
	s.OfSet(1)
	s.Run(code, 1)
	tell(0)
	var chains []string
	section := ""
	half := seconds / 2
	err := eng.RenderOffline(seconds, func(until float64) error {
		s.tick()
		at := eng.Rendered()
		if then != "" && until >= half {
			s.OfSet(2)
			s.Run(then, 2)
			then = ""
		}
		tell(at)
		var now []string
		for _, t := range eng.Snapshot().Tracks {
			if t.Loop {
				now = append(now, t.Name)
			}
		}
		if !slices.Equal(now, chains) {
			chains = now
			add(at, "chains %s", strings.Join(now, " "))
		}
		if sg := s.Song(); sg.Current != section {
			section = sg.Current
			if section != "" {
				add(at, "section %s", section)
			}
		}
		if err := s.feed.takeErr(); err != nil {
			return fmt.Errorf("%s itself failed: %s", s.in().title(), firstLine(err.Error()))
		}
		return nil
	}, func([]float32) error { return nil })
	if err == nil { // it failed in the very last of it
		if ferr := s.feed.takeErr(); ferr != nil {
			err = fmt.Errorf("%s itself failed: %s", s.in().title(), firstLine(ferr.Error()))
		}
	}
	tell(min(eng.Rendered(), end-1)) // what was said last is told, whenever it came
	slices.SortStableFunc(out, func(a, b string) int {
		var x, y int64
		fmt.Sscan(a, &x)
		fmt.Sscan(b, &y)
		return cmp.Compare(x, y) // not x - y, which overflows an int far apart
	})
	return out, err
}
