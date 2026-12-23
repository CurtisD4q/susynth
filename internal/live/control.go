package live

import (
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/susynth/susynth-glicol/internal/engine"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// useControl takes in what code says of Link (// bpm link, // link bpm)
// and of MIDI (// midi …) as it runs.
func (s *Seq) useControl(code string) {
	maps := glicol.MidiMaps(code)
	var plays []string
	for _, p := range glicol.Parse(code).MidiPlays {
		plays = append(plays, p.Part)
	}
	l, _ := s.session()
	s.mu.Lock()
	s.midiMaps, s.midiPlays = maps, plays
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
			s.feed.setBPM(v, s.Eng.Bar())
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
	maps, plays, beats := s.midiMaps, s.midiPlays, s.liveBeats
	s.mu.Unlock()
	// a note plays the chains that play what comes in (// midi notes play
	// CHAIN), but for the drum channel's, which are pads
	if !cc && ch != DrumChannel {
		if beats <= 0 {
			beats = 0.5
		}
		for _, chain := range plays {
			s.Eng.LiveNote(chain, float64(vals[0]), float64(vals[1])/127, beats*60/s.Eng.BPM())
		}
		// and on Glicol's own synths, the voices the code was given
		s.mu.Lock()
		voiced := s.given != nil && len(s.given.voices) > 0
		s.mu.Unlock()
		if voiced {
			s.feed.liveNote(float64(vals[0]), float64(vals[1])/127)
		}
	}
	for _, m := range maps {
		if m.Bad != "" || m.CC != cc || m.Number != vals[0] || (m.Channel != 0 && m.Channel != ch) {
			continue
		}
		switch m.Do {
		case "sets":
			v := m.From + (m.To-m.From)*float64(vals[1])/127
			s.feed.send(send{chain: m.Part, node: m.Node, param: m.Param, value: v})
		case "level": // 100 is the chain as it is
			s.Eng.Schedule(engine.Hit{At: s.Eng.Rendered(), TrackCtl: &engine.TrackCtl{Name: m.Part, Op: "level", Value: float64(vals[1]) / 100}})
		case "filter": // 127 is open; below it, from 20 kHz down to 100 Hz
			hz := 0.0
			if vals[1] < 127 {
				hz = 100 * math.Pow(200, float64(vals[1])/126)
			}
			s.Eng.Schedule(engine.Hit{At: s.Eng.Rendered(), TrackCtl: &engine.TrackCtl{Name: m.Part, Op: "filter", Value: hz}})
		case "master": // 127 is full: the master tops out at unity
			s.Eng.SetMixer(engine.MixerSet{"volume": math.Round(float64(vals[1])/127*100) / 100})
		case "plugin": // from one end of the control to the other
			host := s.Eng.Plugins()
			ranged, ok := host.(interface{ Params(string) []plugin.Param })
			if !ok {
				continue
			}
			for _, p := range ranged.Params(m.Plug) {
				if p.Name == m.Control {
					host.Set(m.Plug, m.Control, p.Min+float64(vals[1])/127*(p.Max-p.Min), 0)
				}
			}
		case "next", "previous":
			s.midiSaid(m, s.GotoSection(m.Do, false))
		case "section":
			s.midiSaid(m, s.GotoSection(m.Section, false))
		case "hold":
			s.midiSaid(m, s.HoldSection())
		case "toggles":
			for _, t := range s.Eng.Snapshot().Tracks {
				if t.Name == m.Part {
					s.Eng.ToggleMute(t.ID)
				}
			}
		}
	}
}

// MidiBinds reports whether the code that runs has a line for this MIDI
// control (cc) or note on channel ch: what is learnt for every song then
// leaves it alone, since the song's own line wins.
func (s *Seq) MidiBinds(cc bool, number, ch int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.midiMaps {
		if m.Bad == "" && m.CC == cc && m.Number == number && (m.Channel == 0 || m.Channel == ch) {
			return true
		}
	}
	return false
}

// DrumChannel is the MIDI channel of pads and drums: its notes do what
// the set's // midi note lines say, and are not played as notes.
const DrumChannel = 10

// SetLiveLength says how long a note played by hand is held, in beats: a
// terminal's keys say when they go down and not when they come up.
func (s *Seq) SetLiveLength(beats float64) {
	s.mu.Lock()
	s.liveBeats = beats
	s.mu.Unlock()
}

// LiveWait is how long the last note played by hand on Glicol's own
// synths waited for the engine to take it.
func (s *Seq) LiveWait() time.Duration { return s.feed.liveWait() }

// Voiced reports whether the chain was given voices for the notes played
// by hand when the code last ran: Glicol's own synth sounds them.
func (s *Seq) Voiced(chain string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.given != nil && slices.Contains(s.given.voices, chain)
}

// midiSaid says why what a MIDI note or control asked of the song was not
// done.
func (s *Seq) midiSaid(m songmodel.MidiMap, err error) {
	if err != nil {
		s.note(Note{Kind: "log", Warn: true, Line: m.Line, Text: "midi: " + err.Error()})
	}
}
