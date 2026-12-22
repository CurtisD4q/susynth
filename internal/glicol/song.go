package glicol

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A set can be a song of sections, played one after another, each so many
// bars long and with the chains that play in it:
//
//	// section intro 4 bars: drums pad
//	// section verse 8 bars: drums pad bass keys
//	// section chorus 8 bars: all
//	// song repeat
//
// Glicol plays every chain all along; a section silences the chains it
// does not name, so nothing restarts and every seq stays in step. After
// the last section the song stops, or goes round again with "song repeat".
//
// A section can have a tempo and a key of its own, each a line about it:
//
//	// chorus tempo 132
//	// chorus key +3
//	// verse level -6 dB
//
// The key is how many semitones every note of a seq or a choose is moved
// while the section plays (Keyed); drums and samples stay as they are.

// Section is one section of a song.
type Section struct {
	Name   string
	Bars   int
	Chains []string // the chains that play in it
	All    bool     // every chain plays
	Line   int
	// Tempo is the section's own tempo in bpm (0: the set's), and Key how
	// many semitones its notes are moved; TempoLine and KeyLine are the
	// lines that say so (0: none).
	Tempo              float64
	Key                int
	TempoLine, KeyLine int
	// Level is how many dB its chains are turned up (down, below 0) while
	// it plays, and LevelLine the line that says so.
	Level     float64
	LevelLine int
}

// The most a section's key moves the notes, and the tempos it can have.
const (
	MaxKey      = 24
	MinSecTempo = 20
	MaxSecTempo = 400
	MinSecLevel = -40.0 // and how far its level goes, in dB
	MaxSecLevel = 12.0
)

// Song is the sections of a set, in order; none for a set that is not a
// song.
type Song struct {
	Sections []Section
	Repeat   bool
	Bar      float64 // a bar's beats; 0: 4
}

var (
	sectionLine = regexp.MustCompile(`^\s*//\s*section\s+([a-z][a-z0-9_]*)\s+([0-9]+)\s+bars?\s*:\s*(.*?)\s*$`)
	songLine    = regexp.MustCompile(`^\s*//\s*song\s+repeat\s*$`)
	// what is said of a section: its own tempo, and its key
	secTempoLine = regexp.MustCompile(`^\s*//\s*([a-z][a-z0-9_]*)\s+tempo\s+([0-9]*\.?[0-9]+)\s*$`)
	secKeyLine   = regexp.MustCompile(`^\s*//\s*([a-z][a-z0-9_]*)\s+key\s+([+-]?[0-9]+)\s*$`)
	// its level is in dB, which a chain's (// bass level 0.8) never is
	secLevelLine = regexp.MustCompile(`^\s*//\s*([a-z][a-z0-9_]*)\s+level\s+([+-]?[0-9]*\.?[0-9]+)\s*(?i:dB)\s*$`)
)

// SongOf reads the song code makes.
func SongOf(code string) Song {
	s := Parse(code).Song
	return Song{Sections: slices.Clone(s.Sections), Repeat: s.Repeat, Bar: s.Bar}
}

func (s *Set) readSong() {
	song := &s.Song
	song.Repeat = len(s.Said(KindSongRepeat)) > 0
	for _, c := range s.Said(KindSection) {
		m := c.m
		bars, _ := strconv.Atoi(m[2])
		sec := Section{Name: m[1], Bars: bars, Line: c.Line}
		for _, c := range strings.Fields(strings.ReplaceAll(m[3], ",", " ")) {
			if c == "all" {
				sec.All = true
				continue
			}
			sec.Chains = append(sec.Chains, c)
		}
		song.Sections = append(song.Sections, sec)
	}
	s.Score.Bars = map[string]int{}
	for _, sec := range song.Sections {
		s.Score.Bars[sec.Name] = sec.Bars
	}
	// the first line about a section is the one (a second is a mistake)
	for _, c := range s.Said(KindSecTempo) {
		if i := song.Index(c.m[1]); i >= 0 && song.Sections[i].TempoLine == 0 {
			if bpm, err := strconv.ParseFloat(c.m[2], 64); err == nil && bpm >= MinSecTempo && bpm <= MaxSecTempo {
				song.Sections[i].Tempo, song.Sections[i].TempoLine = bpm, c.Line
			}
		}
	}
	for _, c := range s.Said(KindSecLevel) {
		if i := song.Index(c.m[1]); i >= 0 && song.Sections[i].LevelLine == 0 {
			if v, err := strconv.ParseFloat(c.m[2], 64); err == nil && v >= MinSecLevel && v <= MaxSecLevel {
				song.Sections[i].Level, song.Sections[i].LevelLine = v, c.Line
			}
		}
	}
	for _, c := range s.Said(KindSecKey) {
		if i := song.Index(c.m[1]); i >= 0 && song.Sections[i].KeyLine == 0 {
			if k, err := strconv.Atoi(c.m[2]); err == nil && k >= -MaxKey && k <= MaxKey {
				song.Sections[i].Key, song.Sections[i].KeyLine = k, c.Line
			}
		}
	}
}

// BarBeats is a bar's beats.
func (s Song) BarBeats() float64 {
	if s.Bar <= 0 {
		return 4
	}
	return s.Bar
}

// Bars is how many bars the song's sections have together.
func (s Song) Bars() int {
	n := 0
	for _, sec := range s.Sections {
		n += sec.Bars
	}
	return n
}

// Seconds is how long the song's sections take, once through, with base
// the tempo of the sections that have none of their own.
func (s Song) Seconds(base float64) float64 {
	t := 0.0
	for _, sec := range s.Sections {
		bpm := sec.Tempo
		if bpm == 0 {
			bpm = base
		}
		if bpm > 0 {
			t += float64(sec.Bars) * s.BarBeats() * 60 / bpm
		}
	}
	return t
}

// Keyed is code with every note of a seq or a choose moved by semitones,
// as a section in another key plays it: each line keeps its number and its
// length in lines. Glicol's drums and the chains that play samples are left
// as they are. It is not ok, and code is given back as it is, when a note
// would leave 0 to 127; why says which.
func Keyed(code string, semitones int) (keyed string, why string) {
	if semitones == 0 {
		return code, ""
	}
	r, why := Parse(code).keyed(semitones)
	if why != "" || !r.Changed() {
		return code, why
	}
	return r.Text(), ""
}

// keyed is Keyed's change to the set, or why there cannot be one.
func (s *Set) keyed(semitones int) (*Rewrite, string) {
	r := s.Rewrite()
	for _, c := range s.Chains {
		notes, drum, sample := s.chainNotes(c)
		if drum || sample || isOld(c.Name) { // a set going out is in its own key
			continue
		}
		for _, w := range notes {
			to := w.Note + semitones
			if to < 0 || to > 127 {
				return nil, c.Name + ": " + strconv.Itoa(w.Note) + " cannot go to " + strconv.Itoa(to) + " (a note is from 0 to 127)"
			}
			r.SetSpan(w.Span.Line, w.Span.From, w.Span.To, strconv.Itoa(to))
		}
	}
	return r, ""
}

// Index is the position of the section called name, or -1.
func (s Song) Index(name string) int {
	for i, sec := range s.Sections {
		if sec.Name == name {
			return i
		}
	}
	return -1
}

// Gain is what section i's level multiplies its chains by.
func (s Song) Gain(i int) float64 {
	if i < 0 || i >= len(s.Sections) {
		return 1
	}
	return math.Pow(10, s.Sections[i].Level/20)
}

// Silenced is the heard chains of code that section i leaves out.
func (s Song) Silenced(i int, code string) map[string]bool {
	out := map[string]bool{}
	if i < 0 || i >= len(s.Sections) || s.Sections[i].All {
		return out
	}
	in := map[string]bool{}
	for _, c := range s.Sections[i].Chains {
		in[c] = true
	}
	for _, c := range Heard(code) {
		if !in[c] {
			out[c] = true
		}
	}
	return out
}

func (s *Set) songMistakes() []Mistake {
	var out []Mistake
	seen := map[string]bool{}
	for _, sec := range s.Song.Sections {
		switch {
		case seen[sec.Name]:
			out = append(out, Mistake{sec.Line, "section " + sec.Name + " is there already: give this one another name"})
		case sec.Bars <= 0:
			out = append(out, Mistake{sec.Line, "section " + sec.Name + " needs at least 1 bar"})
		case !sec.All && len(sec.Chains) == 0:
			out = append(out, Mistake{sec.Line, "section " + sec.Name + " names no chains: list them after the colon, or all"})
		}
		seen[sec.Name] = true
		for _, c := range sec.Chains {
			if !s.Hears(c) {
				out = append(out, Mistake{sec.Line, "section " + sec.Name + ": " + chainMissing(c)})
			}
		}
		if sec.Key != 0 {
			if _, why := s.keyed(sec.Key); why != "" {
				out = append(out, Mistake{sec.KeyLine, "section " + sec.Name + " cannot be in that key: " + why})
			}
		}
	}
	if len(s.Song.Sections) == 0 {
		return out // "x tempo 3" in a set that is no song is someone's own words
	}
	for _, c := range s.Said(KindSecTempo) {
		i := s.Song.Index(c.m[1])
		bpm, _ := strconv.ParseFloat(c.m[2], 64)
		switch {
		case i < 0:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": the song has no section called " + c.m[1]})
		case bpm < MinSecTempo || bpm > MaxSecTempo:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": a section's tempo is from " + strconv.Itoa(MinSecTempo) + " to " + strconv.Itoa(MaxSecTempo) + " bpm"})
		case s.Song.Sections[i].TempoLine != c.Line:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": section " + c.m[1] + " has its tempo already, on line " + strconv.Itoa(s.Song.Sections[i].TempoLine)})
		}
	}
	for _, c := range s.Said(KindSecLevel) {
		i := s.Song.Index(c.m[1])
		v, _ := strconv.ParseFloat(c.m[2], 64)
		switch {
		case i < 0:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": the song has no section called " + c.m[1] + " (a chain's level is a number from 0 to 1.5, with no dB)"})
		case v < MinSecLevel || v > MaxSecLevel:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": a section's level is from -40 to +12 dB"})
		case s.Song.Sections[i].LevelLine != c.Line:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": section " + c.m[1] + " has its level already, on line " + strconv.Itoa(s.Song.Sections[i].LevelLine)})
		}
	}
	for _, c := range s.Said(KindSecKey) {
		i := s.Song.Index(c.m[1])
		k, _ := strconv.Atoi(c.m[2])
		switch {
		case i < 0:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": the song has no section called " + c.m[1]})
		case k < -MaxKey || k > MaxKey:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": a section's key is from -" + strconv.Itoa(MaxKey) + " to +" + strconv.Itoa(MaxKey) + " semitones"})
		case s.Song.Sections[i].KeyLine != c.Line:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": section " + c.m[1] + " has its key already, on line " + strconv.Itoa(s.Song.Sections[i].KeyLine)})
		}
	}
	return out
}
