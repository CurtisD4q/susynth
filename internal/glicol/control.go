package glicol

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A set can follow and steer a Link session, and be steered from a MIDI
// controller, by comments:
//
//	// bpm link                            the session's tempo, whatever it is
//	// link bpm 128                        the tempo for everyone, when this runs
//	// midi cc 74 sets ~cut 200 4000       a knob moves a number in the code
//	// midi cc 1 channel 2 sets ~f 1 0 0 1 node 1, its number 0, from 0 to 1
//	// midi note 36 next section           a pad moves the song on
//	// midi note 37 toggles pad            a pad mutes and unmutes a chain
//	// midi cc 20 level drums              a fader is a chain's level (100: as it is)
//	// midi cc 21 filter bass              a fader opens and closes a chain's filter
//	// midi cc 7 master                    a fader is the master volume (127: full)
//	// midi cc 74 plugin "Surge XT" "Cutoff"  a knob moves a plug-in's control, end to end
//	// midi notes play lead                the notes played are the chain's

var (
	bpmLinkLine  = regexp.MustCompile(`^\s*//\s*bpm\s+link\s*$`)
	linkBPMLine  = regexp.MustCompile(`^\s*//\s*link\s+bpm\s+([0-9]*\.?[0-9]+)\s*$`)
	midiPlayLine = regexp.MustCompile(`^\s*//\s*midi\s+notes\s+play\s+([a-z][a-z0-9_]*)\s*$`)
	midiPlugin   = regexp.MustCompile(`^plugin\s+"([^"]+)"\s+"([^"]+)"$`)
	midiLine     = regexp.MustCompile(`^\s*//\s*midi\s+(cc|note)\s+([0-9]+)(?:\s+channel\s+([0-9]+))?\s+(\S.*?)\s*$`)
)

// FollowsLink reports whether code says // bpm link: its tempo is the Link
// session's, and it sets none of its own.
func FollowsLink(code string) bool { return Parse(code).FollowsLink }

// LinkBPM is the tempo code sets for a Link session (// link bpm 128).
func LinkBPM(code string) (float64, bool) {
	s := Parse(code)
	return s.LinkTempo, s.LinkTempo != 0
}

// MidiMap is what one MIDI control change or note does.
type MidiMap struct {
	CC      bool // a control change; else a note
	Number  int
	Channel int // 1 to 16; 0: any
	// Do is "sets", "level", "filter", "next", "previous", "section",
	// "hold", "toggles", "master" or "plugin".
	Do          string
	Chain       string // sets, toggles
	Plug        string // plugin: the plug-in's name, and its control
	Control     string
	Node, Param int // sets
	From, To    float64
	Section     string
	Bad         string // what is wrong with the line
	Line        int
}

// MidiMaps are what code has MIDI do.
func MidiMaps(code string) []MidiMap { return slices.Clone(Parse(code).MidiMaps) }

// MidiPlay is a chain that plays the notes that come in by MIDI.
type MidiPlay struct {
	Chain string
	Line  int
}

// Text is what the map does, as its line says it after the note or cc.
func (m MidiMap) Text() string {
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	switch m.Do {
	case "sets":
		at := ""
		if m.Node != 0 || m.Param != 0 {
			at = " " + strconv.Itoa(m.Node)
			if m.Param != 0 {
				at += " " + strconv.Itoa(m.Param)
			}
		}
		return "sets " + m.Chain + at + " " + num(m.From) + " " + num(m.To)
	case "level", "filter", "toggles":
		return m.Do + " " + m.Chain
	case "next", "previous":
		return m.Do + " section"
	case "plugin":
		return `plugin "` + m.Plug + `" "` + m.Control + `"`
	case "section":
		return "section " + m.Section
	}
	return m.Do
}

func (s *Set) readMidi() {
	for _, c := range s.Said(KindMidiPlay) {
		s.MidiPlays = append(s.MidiPlays, MidiPlay{Chain: c.m[1], Line: c.Line})
	}
	for _, c := range s.Said(KindMidi) {
		m := c.m
		mm := MidiMap{CC: m[1] == "cc", Line: c.Line}
		mm.Number, _ = strconv.Atoi(m[2])
		if m[3] != "" {
			mm.Channel, _ = strconv.Atoi(m[3])
		}
		f := strings.Fields(m[4])
		switch {
		case f[0] == "sets" && len(f) >= 4:
			mm.Do, mm.Chain = "sets", f[1]
			var nums []float64
			for _, w := range f[2:] {
				v, err := Number(w)
				if err != nil {
					mm.Bad = w + " is not a number"
					break
				}
				nums = append(nums, v)
			}
			switch len(nums) {
			case 2:
				mm.From, mm.To = nums[0], nums[1]
			case 3:
				mm.Node, mm.From, mm.To = int(nums[0]), nums[1], nums[2]
			case 4:
				mm.Node, mm.Param, mm.From, mm.To = int(nums[0]), int(nums[1]), nums[2], nums[3]
			default:
				if mm.Bad == "" {
					mm.Bad = "sets wants a chain, then from and to (node and number first, if not 0)"
				}
			}
		case len(f) == 2 && (f[0] == "next" || f[0] == "previous") && f[1] == "section":
			mm.Do = f[0]
		case len(f) == 2 && f[0] == "section":
			mm.Do, mm.Section = "section", f[1]
		case len(f) == 1 && f[0] == "hold":
			mm.Do = "hold"
		case len(f) == 2 && f[0] == "toggles":
			mm.Do, mm.Chain = "toggles", f[1]
		case len(f) == 2 && (f[0] == "level" || f[0] == "filter"):
			mm.Do, mm.Chain = f[0], f[1]
			if !mm.CC {
				mm.Bad = "a " + f[0] + " is moved by a cc (a fader or a knob), not by a note"
			}
		case len(f) == 1 && f[0] == "master":
			mm.Do = "master"
			if !mm.CC {
				mm.Bad = "the master volume is moved by a cc (a fader or a knob), not by a note"
			}
		case f[0] == "plugin":
			if pm := midiPlugin.FindStringSubmatch(m[4]); pm == nil {
				mm.Bad = `a plug-in's control is named in quotes: plugin "PLUG-IN" "CONTROL"`
			} else if mm.Do, mm.Plug, mm.Control = "plugin", pm[1], pm[2]; !mm.CC {
				mm.Bad = "a plug-in's control is moved by a cc (a fader or a knob), not by a note"
			}
		default:
			mm.Bad = "after the note or cc: sets ~chain FROM TO, level CHAIN, filter CHAIN, master, plugin \"PLUG-IN\" \"CONTROL\", next section, previous section, section NAME, hold, or toggles CHAIN"
		}
		if mm.Channel < 0 || mm.Channel > 16 {
			mm.Bad = "a MIDI channel is 1 to 16"
		}
		if mm.Number > 127 {
			mm.Bad = "a MIDI note or control is 0 to 127"
		}
		s.MidiMaps = append(s.MidiMaps, mm)
	}
}

func (s *Set) controlMistakes() []Mistake {
	var out []Mistake
	for _, m := range s.MidiMaps {
		switch {
		case m.Bad != "":
			out = append(out, Mistake{m.Line, "midi: " + m.Bad})
		case m.Do == "sets" && !s.has(m.Chain) && !s.has("~"+m.Chain):
			out = append(out, Mistake{m.Line, "midi: no chain called " + m.Chain + " to set"})
		case (m.Do == "toggles" || m.Do == "level" || m.Do == "filter") && !s.Hears(m.Chain):
			out = append(out, Mistake{m.Line, "midi: " + chainMissing(m.Chain)})
		case m.Do == "section" && s.Song.Index(m.Section) < 0:
			out = append(out, Mistake{m.Line, "midi: the song has no section called " + m.Section})
		}
	}
	for _, p := range s.MidiPlays {
		if !s.Hears(p.Chain) {
			out = append(out, Mistake{p.Line, "midi: " + chainMissing(p.Chain)})
		}
	}
	return out
}

// MidiAimless are the midi lines that are read, and aimed at nothing the
// set has: a plug-in no line of the set plays or goes through, and a move
// between sections in a set with none. The set plays all the same, so
// these are for a warning. (A chain or a named section the set lacks is a
// mistake, said with the others; a control its plug-in lacks is for
// whoever can ask the plug-in.)
func MidiAimless(code string) []Mistake { return Parse(code).midiAimless() }

func (s *Set) midiAimless() []Mistake {
	named := map[string]bool{}
	var names []string
	for _, u := range s.Plugs {
		if k := strings.ToLower(strings.TrimSpace(u.Name)); !u.Builtin && !u.SFZ && !named[k] {
			named[k] = true
			names = append(names, u.Name)
		}
	}
	for _, b := range s.Buses {
		if k := strings.ToLower(strings.TrimSpace(b.Plugin)); b.Plugin != "" && !named[k] {
			named[k] = true
			names = append(names, b.Plugin)
		}
	}
	var out []Mistake
	for _, m := range s.MidiMaps {
		switch {
		case m.Bad != "":
		case m.Do == "plugin" && !named[strings.ToLower(strings.TrimSpace(m.Plug))]:
			text := fmt.Sprintf("midi: no line in the set plays or goes through a plug-in called %q, so this %s moves nothing", m.Plug, m.what())
			if near := nearestName(m.Plug, names); near != "" {
				text += fmt.Sprintf("; did you mean %q?", near)
			} else if len(names) > 0 {
				text += "; the set's plug-ins are " + strings.Join(names, ", ")
			}
			out = append(out, Mistake{m.Line, text})
		case (m.Do == "next" || m.Do == "previous" || m.Do == "hold") && len(s.Song.Sections) == 0:
			out = append(out, Mistake{m.Line, fmt.Sprintf("midi: the set has no sections (// section NAME 4 bars: CHAINS), so this %s (%s) does nothing", m.what(), m.Text())})
		}
	}
	return out
}

// what is the control or note a map is for: "cc 21", "note 36".
func (m MidiMap) what() string {
	if m.CC {
		return "cc " + strconv.Itoa(m.Number)
	}
	return "note " + strconv.Itoa(m.Number)
}

// SetMidi has a MIDI note or control do something, in a line of its own:
// "level drums", "next section", "sets ~cut 200 4000" and so on, as a
// // midi line has it. The line that says what it did before is written
// over; a new one goes under the set's last midi line, or at its end.
// what "" takes the line out.
func (s *Set) SetMidi(cc bool, number int, what string) (*Rewrite, error) {
	kind := "note"
	if cc {
		kind = "cc"
	}
	line := "// midi " + kind + " " + strconv.Itoa(number) + " " + strings.TrimSpace(what)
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
	got := Parse(line + "\n" + strings.Join(s.Lines, "\n"))
	if len(got.MidiMaps) == 0 {
		return nil, fmt.Errorf("%s", howMidi)
	}
	for _, ms := range got.controlMistakes() {
		if ms.Line == 1 {
			return nil, fmt.Errorf("%s", ms.Text)
		}
	}
	for _, p := range s.MidiPlays {
		last = max(last, p.Line)
	}
	switch {
	case at > 0:
		r.SetLine(at, line)
	case last > 0:
		r.after(last, line)
	default:
		r.Append(true, line)
	}
	return r, nil
}

// SetMidiPlay has the chain called name play the notes that come in by
// MIDI, in a line above it; on false it takes that line out.
func (s *Set) SetMidiPlay(name string, on bool) (*Rewrite, error) {
	if !s.Hears(name) {
		return nil, fmt.Errorf("%s", chainMissing(name))
	}
	r := s.Rewrite()
	for _, p := range s.MidiPlays {
		if p.Chain == name {
			if !on {
				r.Delete(p.Line)
			}
			return r, nil
		}
	}
	if on {
		r.AboveChain(name, "// midi notes play "+name)
	}
	return r, nil
}
