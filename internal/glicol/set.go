package glicol

import (
	"slices"
	"strings"
	"sync"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Set is a set's code read once: its lines, its chains and everything its
// comments say to the program. Every reader of this package (Chains,
// Buses, SongOf, Mistakes…) gives a part of it, so all of them agree, and a
// feature that needs several asks once. A Set is shared by all who ask for
// the same code: read it, and change nothing in it.
type Set struct {
	Code string

	// Set is the set as the song model has it, in any language: its lines,
	// its parts (the chains), and the song its comments make, with their
	// tempo and time, sections, mix, plug-ins, moves, takes and MIDI lines
	// (internal/songmodel reads them, and writes the changes to them).
	songmodel.Set

	Chains []Chain
	Heard  []string // the chains that reach the output, in order

	Version string // the Glicol that plays it
	Fixed   bool   // // glicol: fixed

	Samples []SampleUse
	Input   bool // it plays the audio input (~input)

	Mistakes []Mistake // the comments that cannot be done, or nearly say something

}

// parsed are the sets read last, the newest first: the editor asks about
// the same code many times over, and about a few codes in turn.
var parsed struct {
	sync.Mutex
	sets []*Set
}

const parsedKept = 8

// Parse reads code. The same code asked for again is not read again.
func Parse(code string) *Set {
	parsed.Lock()
	defer parsed.Unlock()
	for i, s := range parsed.sets {
		if s.Code == code {
			if i > 0 {
				copy(parsed.sets[1:i+1], parsed.sets[:i])
				parsed.sets[0] = s
			}
			return s
		}
	}
	s := read(code)
	if len(parsed.sets) < parsedKept {
		parsed.sets = append(parsed.sets, nil)
	}
	copy(parsed.sets[1:], parsed.sets)
	parsed.sets[0] = s
	return s
}

func read(code string) *Set {
	s := &Set{Code: code}
	s.Lines = strings.Split(code, "\n")
	for i, l := range s.Lines {
		s.Lines[i] = strings.TrimSuffix(l, "\r")
	}
	s.readChains()
	said, words := readComments(s.Lines, CommentMark, s.names())
	s.Model = songmodel.Read(said, words, inGlicol, IsFX)
	s.In, s.Missing = inGlicol, chainMissing
	s.CanKey = func(key int) string { _, why := s.keyed(key); return why }
	s.Settable = func(name string) bool { return s.has(name) || s.has("~"+name) }
	s.Own = func(name string) string {
		c, ok := s.Chain(name)
		if !ok {
			return ""
		}
		_, own, _ := strings.Cut(stripComment(s.Lines[c.First-1]), ":")
		return strings.TrimSpace(own)
	}
	for _, c := range s.Chains {
		s.Parts = append(s.Parts, lang.Part{Name: c.Name, First: c.First, Last: c.Last, Heard: slices.Contains(s.Heard, c.Name)})
	}
	s.Score = score.Score{Rules: score.Read(score.Comments(s.Lines, CommentMark)), Num: s.Num, Den: s.Den, Bars: map[string]int{}}
	for _, sec := range s.Song.Sections {
		s.Score.Bars[sec.Name] = sec.Bars
	}
	s.readEngine()
	s.readSamples()
	for _, u := range s.Samples {
		s.SampleNames = append(s.SampleNames, u.Name)
	}
	s.Mistakes = s.mistakes()
	return s
}

// Said are the comments of one kind, in the order of their lines.
func (s *Set) Said(kind Kind) []Comment {
	var out []Comment
	for _, c := range s.Comments {
		if c.Kind == kind {
			out = append(out, c)
		}
	}
	return out
}

// Chain is the chain called name.
func (s *Set) Chain(name string) (Chain, bool) {
	for _, c := range s.Chains {
		if c.Name == name {
			return c, true
		}
	}
	return Chain{}, false
}

// ChainAt is the chain line (from 1) is in.
func (s *Set) ChainAt(line int) (Chain, bool) {
	for _, c := range s.Chains {
		if line >= c.First && line <= c.Last {
			return c, true
		}
	}
	return Chain{}, false
}

// Hears reports whether name is a chain that reaches the output.
func (s *Set) Hears(name string) bool { return slices.Contains(s.Heard, name) }

// has reports whether name is a chain, heard or not.
func (s *Set) has(name string) bool {
	_, ok := s.Chain(name)
	return ok
}

// SeqNotes are the MIDI notes the seqs of chain name are written with
// (not those a ~reference picks), each once.
func SeqNotes(code, name string) []int {
	s := Parse(code)
	c, ok := s.Chain(name)
	if !ok {
		return nil
	}
	notes, _, _ := s.chainNotes(c)
	var out []int
	for _, n := range notes {
		if n.Note > 0 && n.Note < 128 && !slices.Contains(out, n.Note) {
			out = append(out, n.Note)
		}
	}
	return out
}
