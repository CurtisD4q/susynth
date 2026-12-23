package songmodel

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

// A set can be a song of sections, played one after another, each so many
// bars long and with the parts that play in it:
//
//	section intro 4 bars: drums pad
//	section verse 8 bars: drums pad bass keys
//	section chorus 8 bars: all
//	song repeat
//
// After the last section the song stops, or goes round again with "song
// repeat". A section can have a tempo, a key and a level of its own, each
// a line about it:
//
//	chorus tempo 132
//	chorus key +3
//	verse level -6 dB
//
// The key is how many semitones the section's notes are moved. How a
// section's parts are left out, and how its notes are moved, is each
// language's own: Glicol plays every chain all along and the program
// silences those a section does not name.

// Section is one section of a song.
type Section struct {
	Name  string
	Bars  int
	Parts []string // the parts that play in it
	All   bool     // every part plays
	Line  int
	// Tempo is the section's own tempo in bpm (0: the set's), and Key how
	// many semitones its notes are moved; TempoLine and KeyLine are the
	// lines that say so (0: none).
	Tempo              float64
	Key                int
	TempoLine, KeyLine int
	// Level is how many dB its parts are turned up (down, below 0) while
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
	sectionLine = regexp.MustCompile(`^section\s+([a-z][a-z0-9_]*)\s+([0-9]+)\s+bars?\s*:\s*(.*?)$`)
	songLine    = regexp.MustCompile(`^song\s+repeat$`)
	// what is said of a section: its own tempo, and its key
	secTempoLine = regexp.MustCompile(`^([a-z][a-z0-9_]*)\s+tempo\s+([0-9]*\.?[0-9]+)$`)
	secKeyLine   = regexp.MustCompile(`^([a-z][a-z0-9_]*)\s+key\s+([+-]?[0-9]+)$`)
	// its level is in dB, which a part's (bass level 0.8) never is
	secLevelLine = regexp.MustCompile(`^([a-z][a-z0-9_]*)\s+level\s+([+-]?[0-9]*\.?[0-9]+)\s*(?i:dB)$`)
)

// SectionFields are a section line's name, its bars and its parts.
func SectionFields(text string) []string { return sectionLine.FindStringSubmatch(text) }

// SongRepeatFields is not nil for the line that has a song go round again.
func SongRepeatFields(text string) []string { return songLine.FindStringSubmatch(text) }

// SecTempoFields, SecKeyFields and SecLevelFields are the section and the
// number of a line that says a section's tempo, key or level.
func SecTempoFields(text string) []string { return secTempoLine.FindStringSubmatch(text) }
func SecKeyFields(text string) []string   { return secKeyLine.FindStringSubmatch(text) }
func SecLevelFields(text string) []string { return secLevelLine.FindStringSubmatch(text) }

// ReadSong reads the song the comments make: its sections in the order of
// their lines, whether it goes round again, and each section's own tempo,
// key and level. The first line that says one of those of a section is
// the one, and a line that asks for what no section can have is passed
// over (SongMistakes says so).
func ReadSong(lines []score.Line) Song {
	var song Song
	for _, l := range lines {
		if songLine.MatchString(l.Text) {
			song.Repeat = true
		}
		m := sectionLine.FindStringSubmatch(l.Text)
		if m == nil {
			continue
		}
		bars, _ := strconv.Atoi(m[2])
		sec := Section{Name: m[1], Bars: bars, Line: l.No}
		for _, c := range strings.Fields(strings.ReplaceAll(m[3], ",", " ")) {
			if c == "all" {
				sec.All = true
				continue
			}
			sec.Parts = append(sec.Parts, c)
		}
		song.Sections = append(song.Sections, sec)
	}
	for _, l := range lines {
		if m := secTempoLine.FindStringSubmatch(l.Text); m != nil {
			if i := song.Index(m[1]); i >= 0 && song.Sections[i].TempoLine == 0 {
				if bpm, err := strconv.ParseFloat(m[2], 64); err == nil && bpm >= MinSecTempo && bpm <= MaxSecTempo {
					song.Sections[i].Tempo, song.Sections[i].TempoLine = bpm, l.No
				}
			}
		}
	}
	for _, l := range lines {
		if m := secLevelLine.FindStringSubmatch(l.Text); m != nil {
			if i := song.Index(m[1]); i >= 0 && song.Sections[i].LevelLine == 0 {
				if v, err := strconv.ParseFloat(m[2], 64); err == nil && v >= MinSecLevel && v <= MaxSecLevel {
					song.Sections[i].Level, song.Sections[i].LevelLine = v, l.No
				}
			}
		}
	}
	for _, l := range lines {
		if m := secKeyLine.FindStringSubmatch(l.Text); m != nil {
			if i := song.Index(m[1]); i >= 0 && song.Sections[i].KeyLine == 0 {
				if k, err := strconv.Atoi(m[2]); err == nil && k >= -MaxKey && k <= MaxKey {
					song.Sections[i].Key, song.Sections[i].KeyLine = k, l.No
				}
			}
		}
	}
	return song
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

// Says is the section as its comment is written, without the comment's
// mark.
func (sec Section) Says() string {
	parts := "all"
	if !sec.All {
		parts = strings.Join(sec.Parts, " ")
	}
	bars := " bars: "
	if sec.Bars == 1 {
		bars = " bar: "
	}
	return "section " + sec.Name + " " + strconv.Itoa(sec.Bars) + bars + parts
}

// Plays reports whether the part called name plays in the section.
func (sec Section) Plays(name string) bool {
	return sec.All || slices.Contains(sec.Parts, name)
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

// Gain is what section i's level multiplies its parts by.
func (s Song) Gain(i int) float64 {
	if i < 0 || i >= len(s.Sections) {
		return 1
	}
	return math.Pow(10, s.Sections[i].Level/20)
}

// Silenced is those of heard, the parts of a set that reach the output,
// that section i leaves out.
func (s Song) Silenced(i int, heard []string) map[string]bool {
	out := map[string]bool{}
	if i < 0 || i >= len(s.Sections) || s.Sections[i].All {
		return out
	}
	in := map[string]bool{}
	for _, c := range s.Sections[i].Parts {
		in[c] = true
	}
	for _, c := range heard {
		if !in[c] {
			out[c] = true
		}
	}
	return out
}

// SongMistakes are what is wrong with a song's sections and with the
// lines about them (lines: the comments that say a section's tempo, level
// or key). missing says what is wrong with a part a section names, or ""
// for one that is heard, and keyed why a section cannot be in its key, or
// "": both are its language's to say.
func SongMistakes(song Song, lines []score.Line, w Words, missing func(part string) string, keyed func(sec Section) string) []lang.Mistake {
	var out []lang.Mistake
	say := func(line int, text string) { out = append(out, lang.Mistake{Line: line, Text: text}) }
	seen := map[string]bool{}
	for _, sec := range song.Sections {
		switch {
		case seen[sec.Name]:
			say(sec.Line, "section "+sec.Name+" is there already: give this one another name")
		case sec.Bars <= 0:
			say(sec.Line, "section "+sec.Name+" needs at least 1 bar")
		case !sec.All && len(sec.Parts) == 0:
			say(sec.Line, "section "+sec.Name+" names no "+w.Part+"s: list them after the colon, or all")
		}
		seen[sec.Name] = true
		for _, c := range sec.Parts {
			if why := missing(c); why != "" {
				say(sec.Line, "section "+sec.Name+": "+why)
			}
		}
		if sec.Key != 0 {
			if why := keyed(sec); why != "" {
				say(sec.KeyLine, "section "+sec.Name+" cannot be in that key: "+why)
			}
		}
	}
	if len(song.Sections) == 0 {
		return out // "x tempo 3" in a set that is no song is someone's own words
	}
	said := func(l score.Line) string { return w.Mark + " " + l.Text }
	for _, l := range lines {
		m := secTempoLine.FindStringSubmatch(l.Text)
		if m == nil {
			continue
		}
		i := song.Index(m[1])
		bpm, _ := strconv.ParseFloat(m[2], 64)
		switch {
		case i < 0:
			say(l.No, said(l)+": the song has no section called "+m[1])
		case bpm < MinSecTempo || bpm > MaxSecTempo:
			say(l.No, said(l)+": a section's tempo is from "+strconv.Itoa(MinSecTempo)+" to "+strconv.Itoa(MaxSecTempo)+" bpm")
		case song.Sections[i].TempoLine != l.No:
			say(l.No, said(l)+": section "+m[1]+" has its tempo already, on line "+strconv.Itoa(song.Sections[i].TempoLine))
		}
	}
	for _, l := range lines {
		m := secLevelLine.FindStringSubmatch(l.Text)
		if m == nil {
			continue
		}
		i := song.Index(m[1])
		v, _ := strconv.ParseFloat(m[2], 64)
		switch {
		case i < 0:
			say(l.No, said(l)+": the song has no section called "+m[1]+" (a "+w.Part+"'s level is a number from 0 to 1.5, with no dB)")
		case v < MinSecLevel || v > MaxSecLevel:
			say(l.No, said(l)+": a section's level is from -40 to +12 dB")
		case song.Sections[i].LevelLine != l.No:
			say(l.No, said(l)+": section "+m[1]+" has its level already, on line "+strconv.Itoa(song.Sections[i].LevelLine))
		}
	}
	for _, l := range lines {
		m := secKeyLine.FindStringSubmatch(l.Text)
		if m == nil {
			continue
		}
		i := song.Index(m[1])
		k, _ := strconv.Atoi(m[2])
		switch {
		case i < 0:
			say(l.No, said(l)+": the song has no section called "+m[1])
		case k < -MaxKey || k > MaxKey:
			say(l.No, said(l)+": a section's key is from -"+strconv.Itoa(MaxKey)+" to +"+strconv.Itoa(MaxKey)+" semitones")
		case song.Sections[i].KeyLine != l.No:
			say(l.No, said(l)+": section "+m[1]+" has its key already, on line "+strconv.Itoa(song.Sections[i].KeyLine))
		}
	}
	return out
}
