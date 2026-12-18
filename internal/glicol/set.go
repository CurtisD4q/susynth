package glicol

import (
	"slices"
	"strings"
	"sync"
)

// Set is a set's code read once: its lines, its chains and everything its
// comments say to the program. Every reader of this package (Chains,
// Buses, SongOf, Mistakes…) gives a part of it, so all of them agree, and a
// feature that needs several asks once. A Set is shared by all who ask for
// the same code: read it, and change nothing in it.
type Set struct {
	Code  string
	Lines []string // the code's lines, without their line ends

	Comments []Comment // the comments that say something, in order
	Chains   []Chain
	Heard    []string // the chains that reach the output, in order

	Tempo       float64 // // bpm 140; 0: the set names none
	FollowsLink bool    // // bpm link
	LinkTempo   float64 // // link bpm 128; 0: none
	Version     string  // the Glicol that plays it
	Fixed       bool    // // glicol: fixed

	Song     Song
	Buses    []Bus
	Sends    []Send
	Ducks    []Duck
	Plugs    []PlugUse
	PlugSets []PlugSet
	Moves    []Move
	Takes    []Take
	Fits     []Fit
	MidiMaps []MidiMap
	Master   *Mastering // // master -14 lufs; nil: the set names no loudness
	Samples  []SampleUse
	Input    bool // it plays the audio input (~input)

	Mistakes []Mistake // the comments that cannot be done, or nearly say something

	words []Comment // the whole-line comments that say nothing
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
	s := &Set{Code: code, Lines: strings.Split(code, "\n")}
	for i, l := range s.Lines {
		s.Lines[i] = strings.TrimSuffix(l, "\r")
	}
	s.Comments, s.words = readComments(s.Lines)
	s.readChains()
	s.readTempo()
	s.readEngine()
	s.readSong()
	s.readMixing()
	s.readPlugs()
	s.readMoves()
	s.readTakes()
	s.readMidi()
	s.readMaster()
	s.readSamples()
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
