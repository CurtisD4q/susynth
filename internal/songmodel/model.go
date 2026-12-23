package songmodel

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// Kind is what a comment says.
type Kind string

// The kinds of comment the song model has. A language may add its own to
// the list it has Sort go by.
const (
	KindBPM        Kind = "bpm"
	KindBPMLink    Kind = "bpm link"
	KindLinkBPM    Kind = "link bpm"
	KindTime       Kind = "time"
	KindSection    Kind = "section"
	KindSongRepeat Kind = "song repeat"
	KindBus        Kind = "bus"
	KindSend       Kind = "sends"
	KindDuck       Kind = "ducks"
	KindPlug       Kind = "plug-in" // plays, through
	KindPlugSet    Kind = "set"
	KindMove       Kind = "move"
	KindRecord     Kind = "record"
	KindFit        Kind = "fit"
	KindMidi       Kind = "midi"
	KindMaster     Kind = "master"
	KindSwing      Kind = "swing"
	KindHumanise   Kind = "humanise"
	KindVel        Kind = "vel"
	KindLen        Kind = "len"
	KindSecTempo   Kind = "sectempo"
	KindMidiPlay   Kind = "midiplay"
	KindTag        Kind = "tag"
	KindSecKey     Kind = "seckey"
	KindSecLevel   Kind = "seclevel"
	KindLevel      Kind = "level"
	KindLFO        Kind = "lfo"
	KindGain       Kind = "gain"
	KindScore      Kind = "score" // internal/score's: chords, follows, arp, strum, pattern, in, sings, drummer
)

// Said is one whole-line comment: its line, from 1, what it says after
// its mark, the kind it reads as ("" for one that says nothing to the
// program), and the fields its kind found in it: the part it names first,
// where it names one, which readers of every kind go by.
type Said struct {
	Line   int
	Kind   Kind
	Text   string
	Fields []string
}

// KindOf is how a kind is known: Find gives the fields of a comment's
// text that is of the kind, and nil for any other.
type KindOf struct {
	Kind Kind
	Find func(text string) []string
}

// Kinds are the song model's kinds, in the order a comment is tried
// against them. A comment may read as more than one (a part called bus
// makes "bus sends 0.3 to hall" both a send and a bus).
func Kinds() []KindOf {
	return []KindOf{
		{KindBPM, BPMFields},
		{KindBPMLink, BPMLinkFields},
		{KindLinkBPM, LinkBPMFields},
		{KindTime, TimeFields},
		{KindSection, SectionFields},
		{KindSongRepeat, SongRepeatFields},
		{KindBus, BusFields},
		{KindSend, SendFields},
		{KindDuck, DuckFields},
		{KindPlug, PlugFields},
		{KindPlugSet, PlugSetFields},
		{KindMove, MoveFields},
		{KindRecord, RecordFields},
		{KindFit, FitFields},
		{KindMidi, MidiFields},
		{KindMaster, MasterFields},
		{KindSwing, SwingFields},
		{KindHumanise, HumaniseFields},
		{KindVel, VelFields},
		{KindLen, LenFields},
		{KindSecTempo, SecTempoFields},
		{KindMidiPlay, MidiPlayFields},
		{KindTag, TagFields},
		{KindSecKey, SecKeyFields},
		{KindSecLevel, SecLevelFields},
		{KindLevel, LevelFields},
		{KindLFO, LFOFields},
		{KindGain, GainFields},
	}
}

// spaces are what a line's pattern takes for space (\s).
const spaces = " \t\n\f\r"

// Sort reads every whole-line comment of lines (score.Comments gives
// them): said are those that say something, one for each of kinds a line
// reads as; words are the rest.
//
// A line that says nothing as it is, and names several parts before what
// it says (c1 c2 c3 sends 0.3 to hall), is read as a line for each of
// them: names are the parts and buses it may name, and isFX says which
// names are built-in effects.
func Sort(lines []score.Line, kinds []KindOf, names map[string]bool, isFX func(name string) bool) (said, words []Said) {
	for _, l := range lines {
		if r, ok := score.ReadLine(l); ok && r.Err == "" {
			said = append(said, Said{Line: l.No, Kind: KindScore, Text: l.Text})
			continue
		}
		is := false
		text := strings.Trim(l.Text, spaces)
		for _, k := range kinds {
			if m := k.Find(text); m != nil {
				said = append(said, Said{Line: l.No, Kind: k.Kind, Text: l.Text, Fields: m})
				is = true
			}
		}
		if !is {
			for _, one := range Ungroup(l.Text, names, isFX) {
				text := strings.Trim(one, spaces)
				for _, k := range kinds {
					if m := k.Find(text); m != nil {
						said = append(said, Said{Line: l.No, Kind: k.Kind, Text: strings.TrimSpace(one), Fields: m})
						is = true
					}
				}
			}
		}
		if !is {
			words = append(words, Said{Line: l.No, Text: l.Text})
		}
	}
	return said, words
}

// groupLine is a comment that names several parts before what it says of
// each: a chord's parts, which would else each need the line.
var groupLine = regexp.MustCompile(`^((?:~?[a-z][a-z0-9_]*\s+){2,}?)(sends|ducks|plays|through|vel|len|level|gain|swing|humani[sz]e)\b(.*)$`)

// GroupNames are the names a comment gives before what it says of each,
// and the rest of it; none for a comment that is not written so.
func GroupNames(text string) (group []string, rest string) {
	m := groupLine.FindStringSubmatch(text)
	if m == nil {
		return nil, ""
	}
	return strings.Fields(m[1]), m[2] + m[3]
}

// Ungroup is a comment that names several parts as a comment for each
// (c1 c2 sends 0.3 to hall: c1 sends 0.3 to hall, c2 sends 0.3 to hall),
// or nil for one that is not such a line. Every name has to be one of
// names: a line of words (the bass plays loud) is left as it is.
func Ungroup(text string, names map[string]bool, isFX func(name string) bool) []string {
	group, rest := GroupNames(text)
	if len(group) < 2 {
		return nil
	}
	for _, n := range group {
		if !names[n] {
			return nil
		}
	}
	out := make([]string, 0, len(group))
	for i, n := range group {
		out = append(out, n+" "+copyOf(rest, i+1, isFX))
	}
	return out
}

// copyOf is what follows a group line's names for its kth part: a plug-in
// they play or go through is a copy of its own for each part after the
// first (Kars, Kars#2, Kars#3), as a chord's notes each want one; an SFZ
// instrument and a built-in effect are as written, as every part has its
// own already.
func copyOf(rest string, k int, isFX func(name string) bool) string {
	verb, arg, _ := strings.Cut(rest, " ")
	arg = strings.TrimSpace(arg)
	if k < 2 || (verb != "plays" && verb != "through") || arg == "" || strings.HasPrefix(arg, "sfz ") {
		return rest
	}
	if f := strings.Fields(arg); verb == "through" && isFX(f[0]) {
		return rest
	}
	name, key := arg, ""
	if verb == "through" {
		name, key = SplitKey(arg)
	}
	name, preset, hasPreset := strings.Cut(name, " preset ")
	out := verb + " " + strings.TrimSpace(name) + "#" + strconv.Itoa(k)
	if hasPreset {
		out += " preset " + strings.TrimSpace(preset)
	}
	if key != "" {
		out += " sidechain " + key
	}
	return out
}

// Model is the song a set's comments make, whatever language the set is
// in: its tempo and time, its sections, its mix, its plug-ins and what
// moves them, its takes, and what MIDI does.
type Model struct {
	Comments []Said // the comments that say something, in order
	Words    []Said // the whole-line comments that say nothing

	Tempo       float64 // bpm 140; 0: the set names none
	FollowsLink bool    // bpm link
	Num, Den    int     // time 3/4; 4/4 for a set that does not say
	LinkTempo   float64 // link bpm 128; 0: none

	Song      Song
	Buses     []Bus
	Sends     []Send
	Ducks     []Duck
	Plugs     []PlugUse
	PlugSets  []PlugSet
	LFOs      []LFO // controls that move by themselves
	Moves     []Move
	Takes     []Take
	Fits      []score.Fit
	BadFits   []int // lines that begin as a fit and are not one
	MidiMaps  []MidiMap
	MidiPlays []MidiPlay // the parts that play the notes that come in by MIDI
	Master    *Mastering // master -14 lufs; nil: the set names no loudness
	// Vels and Lens are how hard each note of a part is played (above 0,
	// up to 1) and how long it is held (beats), in turn, by the part's
	// name. A 0 leaves a note as it is.
	Vels, Lens map[string][]float64
	Grooves    Grooves // swing and humanise: "" for every part, and by a part's name

	Prose  []int               // lines that read as plays or through but end as a sentence does
	Copies map[string][]string // copies group lines make of a plug-in, by its name lowered
}

// Of are the model's comments of kinds, in the order of their lines.
func (m *Model) Of(kinds ...Kind) []score.Line {
	var out []score.Line
	for _, c := range m.Comments {
		if slices.Contains(kinds, c.Kind) {
			out = append(out, score.Line{No: c.Line, Text: c.Text})
		}
	}
	return out
}

// The kinds that make the song, and the groove.
var (
	SongKinds   = []Kind{KindSection, KindSongRepeat, KindSecTempo, KindSecLevel, KindSecKey}
	GrooveKinds = []Kind{KindSwing, KindHumanise, KindVel, KindLen}
)

// Read makes the model of comments Sort has sorted. w is how the set's
// language marks a comment and what it calls a part; isFX says which
// names are built-in effects.
func Read(said, words []Said, w Words, isFX func(name string) bool) Model {
	m := Model{Comments: said, Words: words}
	m.Num, m.Den = Time(m.Of(KindTime))
	m.Tempo = Tempo(m.Of(KindBPM))
	m.FollowsLink, m.LinkTempo = Link(m.Of(KindBPMLink, KindLinkBPM))
	m.Song = ReadSong(m.Of(SongKinds...))
	m.Song.Bar = score.BarBeats(m.Num, m.Den)
	m.Buses = Buses(m.Of(KindBus), isFX)
	m.Sends = Sends(m.Of(KindSend))
	m.Ducks = Ducks(m.Of(KindDuck))
	m.Plugs, m.Prose, m.Copies = Plugs(m.Of(KindPlug), isFX)
	m.PlugSets = PlugSets(m.Of(KindPlugSet))
	m.LFOs = LFOs(m.Of(KindLFO))
	m.Moves = Moves(m.Of(KindMove, KindLevel))
	m.Takes = Takes(m.Of(KindRecord))
	m.Fits, m.BadFits = Fits(m.Of(KindFit))
	m.MidiPlays = MidiPlays(m.Of(KindMidiPlay))
	m.MidiMaps = MidiMaps(m.Of(KindMidi), w)
	m.Master, _ = Master(m.Of(KindMaster), w.Mark)
	m.Grooves = ReadGrooves(m.Of(GrooveKinds...))
	m.Vels, m.Lens = m.Grooves.Vels, m.Grooves.Lens
	return m
}
