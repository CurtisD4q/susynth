package glicol

import (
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

var (
	bpmLinkLine = regexp.MustCompile(`^\s*//\s*bpm\s+link\s*$`)
	linkBPMLine = regexp.MustCompile(`^\s*//\s*link\s+bpm\s+([0-9]*\.?[0-9]+)\s*$`)
	midiLine    = regexp.MustCompile(`^\s*//\s*midi\s+(cc|note)\s+([0-9]+)(?:\s+channel\s+([0-9]+))?\s+(\S.*?)\s*$`)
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
	// Do is "sets", "next", "previous", "section", "hold" or "toggles".
	Do          string
	Chain       string // sets, toggles
	Node, Param int    // sets
	From, To    float64
	Section     string
	Bad         string // what is wrong with the line
	Line        int
}

// MidiMaps are what code has MIDI do.
func MidiMaps(code string) []MidiMap { return slices.Clone(Parse(code).MidiMaps) }

func (s *Set) readMidi() {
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
				v, err := strconv.ParseFloat(w, 64)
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
		default:
			mm.Bad = "after the note or cc: sets ~chain FROM TO, next section, previous section, section NAME, hold, or toggles CHAIN"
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
		case m.Do == "toggles" && !s.Hears(m.Chain):
			out = append(out, Mistake{m.Line, "midi: " + chainMissing(m.Chain)})
		case m.Do == "section" && s.Song.Index(m.Section) < 0:
			out = append(out, Mistake{m.Line, "midi: the song has no section called " + m.Section})
		}
	}
	return out
}
