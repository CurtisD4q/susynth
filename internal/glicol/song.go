package glicol

import (
	"slices"
	"strconv"

	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// A set can be a song of sections, played one after another (// section
// verse 8 bars: drums pad bass, // song repeat), each with a tempo, a key
// and a level of its own if it says so (// chorus key +3). internal/
// songmodel reads them, the same for every language. Glicol plays every
// chain all along; a section silences the chains it does not name, so
// nothing restarts and every seq stays in step. The key is how many
// semitones every note of a seq or a choose is moved while the section
// plays (Keyed); drums and samples stay as they are. This file is Glicol's
// side, and keeps the names the program still asks this package for.

// Section is one section of a song: its Parts are the chains that play.
type Section = songmodel.Section

// The most a section's key moves the notes, and the tempos it can have.
const (
	MaxKey      = songmodel.MaxKey
	MinSecTempo = songmodel.MinSecTempo
	MaxSecTempo = songmodel.MaxSecTempo
	MinSecLevel = songmodel.MinSecLevel // and how far its level goes, in dB
	MaxSecLevel = songmodel.MaxSecLevel
)

// Song is the sections of a set, in order; none for a set that is not a
// song.
type Song = songmodel.Song

// songKinds are the kinds of comment that say a song.
var songKinds = []Kind{KindSection, KindSongRepeat, KindSecTempo, KindSecLevel, KindSecKey}

// SongOf reads the song code makes.
func SongOf(code string) Song {
	s := Parse(code).Song
	return Song{Sections: slices.Clone(s.Sections), Repeat: s.Repeat, Bar: s.Bar}
}

func (s *Set) readSong() {
	bar := s.Song.Bar
	s.Song = songmodel.ReadSong(s.saidOf(songKinds...))
	s.Song.Bar = bar
	s.Score.Bars = map[string]int{}
	for _, sec := range s.Song.Sections {
		s.Score.Bars[sec.Name] = sec.Bars
	}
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

func (s *Set) songMistakes() []Mistake {
	missing := func(chain string) string {
		if s.Hears(chain) {
			return ""
		}
		return chainMissing(chain)
	}
	keyed := func(sec Section) string {
		_, why := s.keyed(sec.Key)
		return why
	}
	var out []Mistake
	for _, m := range songmodel.SongMistakes(s.Song, s.saidOf(KindSecTempo, KindSecLevel, KindSecKey), inGlicol, missing, keyed) {
		out = append(out, Mistake{m.Line, m.Text})
	}
	return out
}
