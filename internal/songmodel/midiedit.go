package songmodel

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// HowMidi is how a midi line is written, for a line that is not one.
func (s *Set) HowMidi() string {
	m, p, up := s.In.Mark, s.In.Part, strings.ToUpper(s.In.Part)
	return m + " midi cc NUMBER or " + m + " midi note NUMBER (then channel 1 to 16, if only one), then sets ~" + p + " FROM TO, level " + up + ", filter " + up + ", master, plugin \"PLUG-IN\" \"CONTROL\", next section, previous section, section NAME, hold, or toggles " + up + " · " + m + " midi notes play " + up
}

// settable reports whether a midi line may set a number of name.
func (s *Set) settable(name string) bool {
	if s.Settable != nil {
		return s.Settable(name)
	}
	_, ok := s.Part(name)
	return ok
}

// MidiMistake is what is wrong with a midi line as this set stands: what
// the line itself has wrong, a part it names that is not there or not
// heard, or a section the song has not. "" for a line that can be done.
func (s *Set) MidiMistake(m MidiMap) string {
	switch {
	case m.Bad != "":
		return "midi: " + m.Bad
	case m.Do == "sets" && !s.settable(m.Part):
		return "midi: no " + s.In.Part + " called " + m.Part + " to set"
	case (m.Do == "toggles" || m.Do == "level" || m.Do == "filter") && !s.Hears(m.Part):
		return "midi: " + s.missing(m.Part)
	case m.Do == "section" && s.Song.Index(m.Section) < 0:
		return "midi: the song has no section called " + m.Section
	}
	return ""
}

// SetMidi has a MIDI note or control do something, in a line of its own:
// "level drums", "next section", "sets ~cut 200 4000" and so on, as a midi
// line has it. The line that says what it did before is written over; a
// new one goes under the set's last midi line, or at its end. what ""
// takes the line out.
func (s *Set) SetMidi(cc bool, number int, what string) (*Rewrite, error) {
	kind := "note"
	if cc {
		kind = "cc"
	}
	text := "midi " + kind + " " + strconv.Itoa(number) + " " + strings.TrimSpace(what)
	line := s.In.Mark + " " + text
	r := s.Rewrite()
	at, last := 0, 0
	for _, m := range s.MidiMaps {
		last = max(last, m.Line)
		if m.CC == cc && m.Number == number && m.Channel == 0 && at == 0 {
			at = m.Line
		}
	}
	if strings.TrimSpace(what) == "" {
		if at > 0 {
			r.Delete(at)
		}
		return r, nil
	}
	got := MidiMaps([]score.Line{{No: 1, Text: text}}, s.In)
	if len(got)+len(s.MidiMaps) == 0 {
		return nil, fmt.Errorf("%s", s.HowMidi())
	}
	for _, m := range got {
		if why := s.MidiMistake(m); why != "" {
			return nil, fmt.Errorf("%s", why)
		}
	}
	for _, p := range s.MidiPlays {
		last = max(last, p.Line)
	}
	switch {
	case at > 0:
		r.SetLine(at, line)
	case last > 0:
		r.After(last, line)
	default:
		r.Append(true, line)
	}
	return r, nil
}

// SetMidiPlay has the part called name play the notes that come in by
// MIDI, in a line above it; on false it takes that line out.
func (s *Set) SetMidiPlay(name string, on bool) (*Rewrite, error) {
	if !s.Hears(name) {
		return nil, fmt.Errorf("%s", s.missing(name))
	}
	r := s.Rewrite()
	for _, p := range s.MidiPlays {
		if p.Part == name {
			if !on {
				r.Delete(p.Line)
			}
			return r, nil
		}
	}
	if on {
		r.AbovePart(name, s.In.Mark+" midi notes play "+name)
	}
	return r, nil
}
