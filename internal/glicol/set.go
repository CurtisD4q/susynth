package glicol

import (
	"slices"
	"strings"
	"sync"

	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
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
	Num, Den    int     // // time 3/4; 4/4 for a set that does not say
	LinkTempo   float64 // // link bpm 128; 0: none
	Version     string  // the Glicol that plays it
	Fixed       bool    // // glicol: fixed

	Score    score.Score // its chords, patterns and what follows them (scored.go)
	Song     Song
	Buses    []Bus
	Sends    []Send
	Ducks    []Duck
	Plugs    []PlugUse
	PlugSets []PlugSet
	LFOs     []LFO // controls that move by themselves (lfo.go)
	Moves    []Move
	Takes    []Take
	Fits     []Fit
	badFits  []int // lines that begin as a fit and are not one
	MidiMaps []MidiMap
	// MidiPlays are the chains that play the notes that come in by MIDI.
	MidiPlays []MidiPlay
	Master    *Mastering // // master -14 lufs; nil: the set names no loudness
	// Vels and Lens are how hard each note of a chain is played (above 0,
	// up to 1) and how long it is held (beats), in turn, by the chain's
	// name: // lead vel 127 80, // lead len 0.5 1. A 0 leaves a note as it is.
	Vels, Lens map[string][]float64
	Samples    []SampleUse
	Input      bool // it plays the audio input (~input)

	Mistakes []Mistake // the comments that cannot be done, or nearly say something

	words   []Comment           // the whole-line comments that say nothing
	prose   []int               // lines that read as plays or through but end as a sentence does
	copies  map[string][]string // copies group lines make of a plug-in (PlugCopies)
	grooves songmodel.Grooves   // swing and humanise: "" for every chain, and by a chain's name (groove.go)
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
	s.readChains()
	s.Comments, s.words = readComments(s.Lines, CommentMark, s.names())
	s.Score = score.Score{Rules: score.Read(score.Comments(s.Lines, CommentMark))}
	s.Song.Bar = 4
	s.readTime()
	s.readTempo()
	s.readEngine()
	s.readSong()
	s.readMixing()
	s.readPlugs()
	s.readLFOs()
	s.readMoves()
	s.readTakes()
	s.readMidi()
	s.readMaster()
	s.readGroove()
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
