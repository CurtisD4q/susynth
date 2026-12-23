package songmodel

import (
	"sort"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// A song's look is what the set says of the whole song, gathered for a
// panel to show and change: its tempo, its time signature, its chords and
// its drummer, everywhere and in each section. Each is a line of the set.

// SongLook is what a set says of its song.
type SongLook struct {
	Tempo     float64 // 0: the set names none
	TempoLine int
	Num, Den  int
	TimeLine  int
	Sections  []string
	// Chords and Drummer are the lines that say them, by section; ""
	// is the line for everywhere.
	Chords, Drummer map[string]*score.Rule
}

// SongLook is what the set says of its song.
func (s *Set) SongLook() SongLook {
	l := SongLook{Tempo: s.Tempo, Num: s.Num, Den: s.Den, Chords: map[string]*score.Rule{}, Drummer: map[string]*score.Rule{}}
	if all := s.SaidOf(KindBPM); len(all) > 0 {
		l.TempoLine = all[len(all)-1].Line
	}
	if all := s.SaidOf(KindTime); len(all) > 0 {
		l.TimeLine = all[len(all)-1].Line
	}
	for _, sec := range s.Song.Sections {
		l.Sections = append(l.Sections, sec.Name)
	}
	for i := range s.Score.Rules {
		r := &s.Score.Rules[i]
		if r.Err != "" || len(r.Sections) > 1 {
			continue
		}
		where := ""
		if len(r.Sections) == 1 {
			where = r.Sections[0]
		}
		switch r.Kind {
		case score.KindChords:
			l.Chords[where] = r
		case score.KindDrummer:
			l.Drummer[where] = r
		}
	}
	return l
}

// PutTop writes a line about the whole set: text, a comment without its
// mark, in place of line have, or (0) under the comments the set opens with.
// With text empty the line is taken out.
func (r *Rewrite) PutTop(have int, text string) {
	mark := r.set.In.Mark
	switch {
	case text == "" && have > 0:
		r.Delete(have)
	case text == "":
	case have > 0:
		r.SetLine(have, mark+" "+text)
	default:
		n := 1
		for n <= len(r.set.Lines) && r.set.isComment(r.set.Lines[n-1]) {
			n++
		}
		if n > len(r.set.Lines) {
			r.Append(false, mark+" "+text)
		} else {
			r.Above(n, mark+" "+text)
		}
	}
}

// ChordsText is a chords line: everywhere, or in a section.
func ChordsText(section, chords string) string {
	if section != "" {
		return section + " chords " + chords
	}
	return "chords " + chords
}

// ChordsOf is what a chords line names, as it is written.
func ChordsOf(r *score.Rule) string {
	if r == nil {
		return ""
	}
	_, after, _ := strings.Cut(r.Text, "chords ")
	return strings.TrimSpace(after)
}

// DrummerText is a drummer's line: everywhere, or in a section. was, when
// there is one, gives the drums it names by other names.
func DrummerText(section, style string, busy float64, fill int, was *score.Rule) string {
	text := "drummer " + style
	if section != "" {
		text = section + " " + text
	}
	if busy != 0.5 {
		text += ", busy " + strconv.FormatFloat(busy, 'f', -1, 64)
	}
	if fill > 0 {
		text += ", fill every " + strconv.Itoa(fill)
	}
	if was != nil {
		var names []string
		for n := range was.Drums {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			text += ", " + was.Drums[n] + " " + n
		}
	}
	return text
}
