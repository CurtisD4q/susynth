package live

import (
	"strconv"
	"time"

	"github.com/susynth/susynth-glicol/internal/glicol"
)

// useControl takes in what code says of Link (// bpm link, // link bpm)
// and of MIDI (// midi …) as it runs.
func (s *Seq) useControl(code string) {
	maps := glicol.MidiMaps(code)
	l, _ := s.session()
	s.mu.Lock()
	s.midiMaps = maps
	last := s.linkBPMSet
	s.mu.Unlock()
	if glicol.FollowsLink(code) && l == nil {
		s.note(Note{Kind: "log", Warn: true, Text: "bpm link: Link is off (Settings), so the tempo stays as it is"})
	}
	if v, ok := glicol.LinkBPM(code); ok && v != last {
		s.mu.Lock()
		s.linkBPMSet = v
		s.mu.Unlock()
		if l != nil {
			l.SetTempo(v, time.Now()) // for everyone; the engine follows the session
		} else {
			s.Eng.SetBPM(v)
			s.feed.setBPM(v)
			s.note(Note{Kind: "log", Text: "link bpm: Link is off (Settings), so the tempo is " + strconv.FormatFloat(v, 'g', -1, 64) + " here only"})
		}
	}
}

// MidiIn does what the code has a MIDI message do (// midi …): kind is
// midi.Message's (note_on, control_change…), channel 1-16.
func (s *Seq) MidiIn(kind string, ch int, vals []int) {
	if len(vals) != 2 {
		return
	}
	cc := kind == "control_change"
	if !cc && (kind != "note_on" || vals[1] == 0) {
		return // a note's end, and anything else, does nothing
	}
	s.mu.Lock()
	maps := s.midiMaps
	s.mu.Unlock()
	for _, m := range maps {
		if m.Bad != "" || m.CC != cc || m.Number != vals[0] || (m.Channel != 0 && m.Channel != ch) {
			continue
		}
		switch m.Do {
		case "sets":
			v := m.From + (m.To-m.From)*float64(vals[1])/127
			s.feed.send(send{chain: m.Chain, node: m.Node, param: m.Param, value: v})
		case "next", "previous":
			s.midiSaid(m, s.GotoSection(m.Do, false))
		case "section":
			s.midiSaid(m, s.GotoSection(m.Section, false))
		case "hold":
			s.midiSaid(m, s.HoldSection())
		case "toggles":
			for _, t := range s.Eng.Snapshot().Tracks {
				if t.Name == m.Chain {
					s.Eng.ToggleMute(t.ID)
				}
			}
		}
	}
}

// midiSaid says why what a MIDI note or control asked of the song was not
// done.
func (s *Seq) midiSaid(m glicol.MidiMap, err error) {
	if err != nil {
		s.note(Note{Kind: "log", Warn: true, Line: m.Line, Text: "midi: " + err.Error()})
	}
}
