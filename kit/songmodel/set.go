package songmodel

import (
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
)

// Set is a set in any language, as far as the song model knows it: its
// lines, the parts its language found in them, and the song its comments
// make. A Set is read, and nothing in it is changed: a change to the text
// is a Rewrite.
type Set struct {
	Model
	Lines       []string    // the code's lines, without their line ends
	Parts       []lang.Part // every part, in the order of the code
	In          Words       // how the language marks a comment, and what it calls a part
	Score       score.Score // its chords, patterns and what follows them (kit/score reads them)
	SampleNames []string    // the samples the code names, each once, in order

	// Missing says why the part called name cannot be named where a part
	// that is heard is wanted, in the language's own words; nil: a plain
	// sentence.
	Missing func(name string) string
	// Own is the part called name as the language's own words have it,
	// for a panel to show; nil: nothing is shown.
	Own func(name string) string
	// Settable reports whether a midi line may set a number of name, where
	// that is more than the set's parts; nil: a part of that name.
	Settable func(name string) bool
	// CanKey says why the set's notes cannot be moved by so many
	// semitones, or "" when they can; nil: they always can.
	CanKey func(semitones int) string
}

// Part is the part called name.
func (s *Set) Part(name string) (lang.Part, bool) {
	for _, p := range s.Parts {
		if p.Name == name {
			return p, true
		}
	}
	return lang.Part{}, false
}

// Hears reports whether name is a part that reaches the output.
func (s *Set) Hears(name string) bool {
	p, ok := s.Part(name)
	return ok && p.Heard
}

// HeardParts are the names of the parts that reach the output, in the
// order of the code.
func (s *Set) HeardParts() []string {
	var out []string
	for _, p := range s.Parts {
		if p.Heard {
			out = append(out, p.Name)
		}
	}
	return out
}

func (s *Set) missing(name string) string {
	if s.Missing != nil {
		return s.Missing(name)
	}
	return "the code has no " + s.In.Part + " called " + name
}

// SaidOf are the comments of one kind, in the order of their lines.
func (s *Set) SaidOf(kind Kind) []Said {
	var out []Said
	for _, c := range s.Comments {
		if c.Kind == kind {
			out = append(out, c)
		}
	}
	return out
}

// isComment reports whether a line of code is a comment with the line to
// itself.
func (s *Set) isComment(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), s.In.Mark)
}

// Maker is a language that makes its sets itself: one with kinds of
// comment of its own, or more to say of a part that is missing. For gives
// its set; any other language's is made by SetOf.
type Maker interface {
	SongSet(code string) *Set
}

// Text is the set's code: what its language is asked about.
func (s *Set) Text() string { return strings.Join(s.Lines, "\n") }

// For is the set code makes in the language l.
func For(l lang.Reader, code string) *Set {
	if m, ok := l.(Maker); ok {
		return m.SongSet(code)
	}
	// which names are built-in effects is the language's to say, of
	// those the program has. One that does not say has them all
	var isFX func(string) bool
	var names []string
	if f, ok := lang.As[lang.FXNamer](l); ok {
		names = f.FXNames()
	} else if EffectNames != nil {
		names = EffectNames()
	}
	if names != nil {
		isFX = func(name string) bool { return slices.Contains(names, name) }
	}
	s := SetOf(code, l.Read(code), l.Describe(), isFX)
	if t, ok := lang.As[lang.SetTeller](l); ok {
		s.Missing = func(name string) string {
			if why := t.Missing(code, name); why != "" {
				return why
			}
			return "the code has no " + s.In.Part + " called " + name
		}
		s.Own = func(name string) string { return t.OwnWords(code, name) }
		s.Settable = func(name string) bool { return t.Settable(code, name) }
		s.CanKey = func(semitones int) string { return t.CanKey(code, semitones) }
	}
	return s
}

// SetOf is the set a language's reading of code makes: d is the
// language's description, and isFX says which names are built-in effects
// (nil: none). The language's own kinds of comment, and what it can say of
// a part that is missing or a key its notes cannot take, are its own to
// add.
func SetOf(code string, r lang.Reading, d lang.Description, isFX func(name string) bool) *Set {
	if isFX == nil {
		isFX = func(string) bool { return false }
	}
	s := &Set{Lines: strings.Split(code, "\n"), Parts: r.Parts, SampleNames: r.Samples, In: Words{Mark: d.CommentMark, Part: d.PartWord}}
	for i, l := range s.Lines {
		s.Lines[i] = strings.TrimSuffix(l, "\r")
	}
	names := map[string]bool{}
	for _, p := range r.Parts {
		names[p.Name] = true
	}
	lines := make([]score.Line, len(r.Comments))
	for i, c := range r.Comments {
		lines[i] = score.Line{No: c.Line, Text: c.Text}
		if m := BusFields(c.Text); m != nil {
			names[m[1]] = true
		}
	}
	said, words := Sort(lines, Kinds(), names, isFX)
	s.Model = Read(said, words, s.In, isFX)
	s.Score = score.Score{Rules: score.Read(lines), Num: s.Num, Den: s.Den, Bars: map[string]int{}}
	for _, sec := range s.Song.Sections {
		s.Score.Bars[sec.Name] = sec.Bars
	}
	if d.Kind == lang.Notes {
		s.notesTempo(r.Tempo, d.StartTempo)
	}
	return s
}

// notesTempo is the tempo of a set in a language that gives its notes itself, which it is played at, and so
// what its bars are counted by: the one that its code names, or else that of a bpm line, or
// else what such a set starts at (0: the program's own). A section's own is not one of
// these: the language is told a tempo as the set is run, and not as a section begins. Its
// line stays (Section.TempoLine), and does nothing.
func (s *Set) notesTempo(code, start float64) {
	switch {
	case code > 0:
		s.Tempo = code
	case s.Tempo == 0:
		s.Tempo = start
	}
	for i := range s.Song.Sections {
		s.Song.Sections[i].Tempo = 0
	}
}

// PartAt is the part line (from 1) is in.
func (s *Set) PartAt(line int) (lang.Part, bool) {
	for _, p := range s.Parts {
		if line >= p.First && line <= p.Last {
			return p, true
		}
	}
	return lang.Part{}, false
}

// UsesPlugins reports whether the set names a plug-in or an instrument
// that is not one of the built-in effects, for a part or for a bus.
func (s *Set) UsesPlugins() bool {
	for _, u := range s.Plugs {
		if !u.Builtin {
			return true
		}
	}
	for _, b := range s.Buses {
		if b.Plugin != "" {
			return true
		}
	}
	return false
}

// Tags are the set's title, artist and album, "" for each it does not
// say. The first line of each is the one.
func (s *Set) Tags() (title, artist, album string) { return Tags(s.Model.Of(KindTag)) }

// Bar is how many beats (quarter notes) a bar of the set has.
func (s *Set) Bar() float64 { return score.BarBeats(s.Num, s.Den) }

// PartComments are the lines of the whole-line comments directly above
// the part called name: where what is said about a part is written.
func (s *Set) PartComments(name string) []int {
	p, ok := s.Part(name)
	if !ok {
		return nil
	}
	top := p.First
	for top > 1 && s.isComment(s.Lines[top-2]) {
		top--
	}
	var out []int
	for n := top; n < p.First; n++ {
		out = append(out, n)
	}
	return out
}
