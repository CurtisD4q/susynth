package glicol

import (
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

// Section is one section of a song.
type Section struct {
	Name   string
	Bars   int
	Chains []string // the chains that play in it
	All    bool     // every chain plays
	Line   int
}

// Song is the sections of a set, in order; none for a set that is not a
// song.
type Song struct {
	Sections []Section
	Repeat   bool
}

var (
	sectionLine = regexp.MustCompile(`^\s*//\s*section\s+([a-z][a-z0-9_]*)\s+([0-9]+)\s+bars?\s*:\s*(.*?)\s*$`)
	songLine    = regexp.MustCompile(`^\s*//\s*song\s+repeat\s*$`)
)

// SongOf reads the song code makes.
func SongOf(code string) Song {
	s := Parse(code).Song
	return Song{Sections: slices.Clone(s.Sections), Repeat: s.Repeat}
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
	}
	return out
}
