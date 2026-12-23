package songmodel

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

// A set says its tempo and its time signature in comments, where its
// language has no words for them; it can follow and steer a Link session,
// and be steered from a MIDI controller, the same way:
//
//	bpm 140                             the tempo
//	time 3/4                            the time signature
//	bpm link                            the session's tempo, whatever it is
//	link bpm 128                        the tempo for everyone, when this runs
//	midi cc 74 sets ~cut 200 4000       a knob moves a number in the code
//	midi note 36 next section           a pad moves the song on
//	midi note 37 toggles pad            a pad mutes and unmutes a part
//	midi cc 20 level drums              a fader is a part's level (100: as it is)
//	midi cc 21 filter bass              a fader opens and closes a part's filter
//	midi cc 7 master                    a fader is the master volume (127: full)
//	midi cc 74 plugin "Surge XT" "Cutoff"  a knob moves a plug-in's control, end to end
//	midi notes play lead                the notes played are the part's
var (
	bpmLine      = regexp.MustCompile(`^bpm:?\s*([0-9]+(?:\.[0-9]+)?)$`)
	timeLine     = regexp.MustCompile(`^time\s+([0-9]+)/([0-9]+)$`)
	bpmLinkLine  = regexp.MustCompile(`^bpm\s+link$`)
	linkBPMLine  = regexp.MustCompile(`^link\s+bpm\s+([0-9]*\.?[0-9]+)$`)
	midiPlayLine = regexp.MustCompile(`^midi\s+notes\s+play\s+([a-z][a-z0-9_]*)$`)
	midiPlugin   = regexp.MustCompile(`^plugin\s+"([^"]+)"\s+"([^"]+)"$`)
	midiLine     = regexp.MustCompile(`^midi\s+(cc|note)\s+([0-9]+)(?:\s+channel\s+([0-9]+))?\s+(\S.*?)$`)
)

// The fields of each of these lines; nil when text is not one.
func BPMFields(text string) []string      { return bpmLine.FindStringSubmatch(text) }
func TimeFields(text string) []string     { return timeLine.FindStringSubmatch(text) }
func BPMLinkFields(text string) []string  { return bpmLinkLine.FindStringSubmatch(text) }
func LinkBPMFields(text string) []string  { return linkBPMLine.FindStringSubmatch(text) }
func MidiFields(text string) []string     { return midiLine.FindStringSubmatch(text) }
func MidiPlayFields(text string) []string { return midiPlayLine.FindStringSubmatch(text) }

// The tempos a set can ask for.
const MinBPM, MaxBPM = 20, 999

// ReadBPM reads a tempo a set may ask for.
func ReadBPM(w string) (float64, bool) {
	v, err := Number(w)
	return v, err == nil && v >= MinBPM && v <= MaxBPM
}

// Tempo is the tempo the bpm lines among lines ask for: the last one's,
// or 0 when there is none or it is not a tempo a set can have.
func Tempo(lines []score.Line) float64 {
	last := ""
	for _, l := range lines {
		if m := BPMFields(l.Text); m != nil {
			last = m[1]
		}
	}
	if v, ok := ReadBPM(last); ok {
		return v
	}
	return 0
}

// Link is what the lines say of a Link session: whether the set follows
// its tempo (bpm link), and the tempo it gives it (link bpm 128; 0: none,
// and of several the first that is a tempo).
func Link(lines []score.Line) (follows bool, tempo float64) {
	for _, l := range lines {
		if BPMLinkFields(l.Text) != nil {
			follows = true
		} else if m := LinkBPMFields(l.Text); m != nil && tempo == 0 {
			if v, ok := ReadBPM(m[1]); ok {
				tempo = v
			}
		}
	}
	return follows, tempo
}

// Time is the time signature the time lines among lines give: the last
// good one's, or 4/4.
func Time(lines []score.Line) (num, den int) {
	num, den = 4, 4
	for _, l := range lines {
		m := TimeFields(l.Text)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		d, _ := strconv.Atoi(m[2])
		if score.GoodTime(n, d) == nil {
			num, den = n, d
		}
	}
	return num, den
}

// TimeMistakes say the time lines that give no time signature, and those
// after the first.
func TimeMistakes(lines []score.Line, w Words) []lang.Mistake {
	var out []lang.Mistake
	seen := 0
	for _, l := range lines {
		m := TimeFields(l.Text)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		d, _ := strconv.Atoi(m[2])
		if err := score.GoodTime(n, d); err != nil {
			out = append(out, lang.Mistake{Line: l.No, Text: w.Mark + " " + l.Text + ": " + err.Error()})
		} else if seen > 0 {
			out = append(out, lang.Mistake{Line: l.No, Text: w.Mark + " " + l.Text + ": the set has its time signature already; the last is the one"})
		}
		seen++
	}
	return out
}

// MidiMap is what one MIDI control change or note does.
type MidiMap struct {
	CC      bool // a control change; else a note
	Number  int
	Channel int // 1 to 16; 0: any
	// Do is "sets", "level", "filter", "next", "previous", "section",
	// "hold", "toggles", "master" or "plugin".
	Do          string
	Part        string // sets, toggles, level, filter
	Plug        string // plugin: the plug-in's name, and its control
	Control     string
	Node, Param int // sets
	From, To    float64
	Section     string
	Bad         string // what is wrong with the line
	Line        int
}

// MidiPlay is a part that plays the notes that come in by MIDI.
type MidiPlay struct {
	Part string
	Line int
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
		return "sets " + m.Part + at + " " + num(m.From) + " " + num(m.To)
	case "level", "filter", "toggles":
		return m.Do + " " + m.Part
	case "next", "previous":
		return m.Do + " section"
	case "plugin":
		return `plugin "` + m.Plug + `" "` + m.Control + `"`
	case "section":
		return "section " + m.Section
	}
	return m.Do
}

// MidiPlays reads the midi notes play lines among lines.
func MidiPlays(lines []score.Line) []MidiPlay {
	var out []MidiPlay
	for _, l := range lines {
		if m := MidiPlayFields(l.Text); m != nil {
			out = append(out, MidiPlay{Part: m[1], Line: l.No})
		}
	}
	return out
}

// MidiMaps reads the midi cc and midi note lines among lines. A line
// that begins as one and does not go on as one is read with what is wrong
// in its Bad.
func MidiMaps(lines []score.Line, w Words) []MidiMap {
	var out []MidiMap
	for _, l := range lines {
		m := MidiFields(l.Text)
		if m == nil {
			continue
		}
		mm := MidiMap{CC: m[1] == "cc", Line: l.No}
		mm.Number, _ = strconv.Atoi(m[2])
		if m[3] != "" {
			mm.Channel, _ = strconv.Atoi(m[3])
		}
		f := strings.Fields(m[4])
		switch {
		case f[0] == "sets" && len(f) >= 4:
			mm.Do, mm.Part = "sets", f[1]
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
					mm.Bad = "sets wants a " + w.Part + ", then from and to (node and number first, if not 0)"
				}
			}
		case len(f) == 2 && (f[0] == "next" || f[0] == "previous") && f[1] == "section":
			mm.Do = f[0]
		case len(f) == 2 && f[0] == "section":
			mm.Do, mm.Section = "section", f[1]
		case len(f) == 1 && f[0] == "hold":
			mm.Do = "hold"
		case len(f) == 2 && f[0] == "toggles":
			mm.Do, mm.Part = "toggles", f[1]
		case len(f) == 2 && (f[0] == "level" || f[0] == "filter"):
			mm.Do, mm.Part = f[0], f[1]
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
			up := strings.ToUpper(w.Part)
			mm.Bad = "after the note or cc: sets ~" + w.Part + " FROM TO, level " + up + ", filter " + up + ", master, plugin \"PLUG-IN\" \"CONTROL\", next section, previous section, section NAME, hold, or toggles " + up
		}
		if mm.Channel < 0 || mm.Channel > 16 {
			mm.Bad = "a MIDI channel is 1 to 16"
		}
		if mm.Number > 127 {
			mm.Bad = "a MIDI note or control is 0 to 127"
		}
		out = append(out, mm)
	}
	return out
}

// What is the control or note a map is for: "cc 21", "note 36".
func (m MidiMap) What() string {
	if m.CC {
		return "cc " + strconv.Itoa(m.Number)
	}
	return "note " + strconv.Itoa(m.Number)
}
