package glicol

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What is played by hand can be written into the set as notes: a take.
// The chain it was played on is given the take's notes, and every take is
// kept in a comment above the chain, with the notes the chain had before
// the first (take 0), so any can be gone back to:
//
//	// lead take 0: seq 60 _ 62 _
//	// lead take 1: speed 0.5 >> seq 60 _ _ _ 64 _ _ _ …
//	// lead take 1 vel 100 80 127
//	// lead vel 100 80 127
//	lead: speed 0.5 >> seq 60 _ _ _ 64 _ _ _ … >> sawsynth 0.01 0.2 >> mul 0.3
//
// The notes stay in the chain itself, before its synth: Glicol says which
// notes a chain plays, for the piano roll and each note's level, only of a
// seq with its synth after it.

var (
	keptTake = regexp.MustCompile(`^\s*//\s*([a-z][a-z0-9_]*)\s+take\s+([0-9]+)\s*:\s*(\S.*?)\s*$`)
	keptSaid = regexp.MustCompile(`^\s*//\s*([a-z][a-z0-9_]*)\s+take\s+([0-9]+)\s+(vel|len)\s+(\S.*?)\s*$`)
)

// HandNote is a note played by hand: when, in beats from the bar the take
// began on, which, and how hard (1 to 127).
type HandNote struct {
	Beat           float64
	Note, Velocity int
}

// TakeSteps is how many steps a bar of a take has: sixteenths.
const TakeSteps = 16

// MaxTakeBars is the most bars a take has.
const MaxTakeBars = 8

// TakeBars is how many bars a take of so many beats is written as: 1, 2,
// 4 or 8, the least that holds it.
func TakeBars(beats float64) int {
	bars := 1
	for bars < MaxTakeBars && float64(bars*4) < beats-0.125 {
		bars *= 2
	}
	return bars
}

// TakeSeq writes notes played over so many bars as a seq, each note on
// the nearest sixteenth: the code after a chain's name, and each note's
// velocity in the seq's order. Glicol's seq plays one note at a time: of
// two on one step the later is kept, and lost says how many went.
func TakeSeq(notes []HandNote, bars int) (code string, vel []int, lost int) {
	steps := TakeSteps * bars
	at := make([]*HandNote, steps)
	for i := range notes {
		n := &notes[i]
		if n.Note < 0 || n.Note > 127 {
			continue
		}
		k := int(math.Round(n.Beat*TakeSteps/4)) % steps
		if k < 0 {
			k += steps
		}
		if at[k] != nil {
			lost++
		}
		at[k] = n
	}
	words := make([]string, steps)
	for k, n := range at {
		words[k] = "_"
		if n != nil {
			words[k] = strconv.Itoa(n.Note)
			vel = append(vel, max(1, min(n.Velocity, 127)))
		}
	}
	code = "seq " + strings.Join(words, " ")
	if bars > 1 {
		code = "speed " + strconv.FormatFloat(1/float64(bars), 'f', -1, 64) + " >> " + code
	}
	return code, vel, lost
}

// played is a chain as takes see it: the nodes that give it notes, the
// synth they start, and where on its first line the synth begins.
type playedChain struct {
	c      Chain
	source []string // the nodes before the synth
	rest   string   // the first line from its synth on, with its comment
	whole  bool     // the source is all on the first line
}

func (s *Set) playedChain(name string) (playedChain, error) {
	c, ok := s.Chain(name)
	if !ok || !s.Hears(name) {
		return playedChain{}, fmt.Errorf("%s", chainMissing(name))
	}
	first := s.Lines[c.First-1]
	body := stripComment(first)
	colon := strings.Index(body, ":")
	parts := strings.Split(body[colon+1:], ">>")
	p := playedChain{c: c}
	for i, n := range parts {
		f := strings.Fields(n)
		if len(f) == 0 {
			continue
		}
		if playable[f[0]] {
			if len(p.source) == 0 {
				return p, fmt.Errorf("%s: its %s has nothing before it to give it notes", name, f[0])
			}
			p.rest = strings.TrimLeft(strings.Join(parts[i:], ">>"), " \t") + first[len(body):]
			p.whole = true
			return p, nil
		}
		p.source = append(p.source, strings.TrimSpace(n))
	}
	return p, fmt.Errorf("%s: a take is written for a chain whose first line has its notes and what they start (seq … >> sawsynth …, a drum or sp)", name)
}

// KeptTake is a take kept in the set: its number, its notes as code (what
// goes before the chain's synth), what it says of their levels and
// lengths, and the lines these are on (0: not said).
type KeptTake struct {
	N                      int
	Notes, Vel, Len        string
	Line, VelLine, LenLine int
}

// PlayedTakes are the takes kept for the chain called name, in the order
// of their numbers, and the number of the one whose notes the chain has
// now (-1: none of them, as when the notes were changed by hand since).
func (s *Set) PlayedTakes(name string) (takes []KeptTake, now int) {
	byN := map[int]*KeptTake{}
	var order []int
	for i, line := range s.Lines {
		if m := keptTake.FindStringSubmatch(line); m != nil && m[1] == name {
			n, _ := strconv.Atoi(m[2])
			if byN[n] == nil {
				byN[n] = &KeptTake{N: n, Notes: m[3], Line: i + 1}
				order = append(order, n)
			}
		}
	}
	for i, line := range s.Lines {
		if m := keptSaid.FindStringSubmatch(line); m != nil && m[1] == name {
			n, _ := strconv.Atoi(m[2])
			if t := byN[n]; t != nil && m[3] == "vel" && t.VelLine == 0 {
				t.Vel, t.VelLine = m[4], i+1
			} else if t != nil && m[3] == "len" && t.LenLine == 0 {
				t.Len, t.LenLine = m[4], i+1
			}
		}
	}
	slices.Sort(order)
	now = -1
	has := ""
	if p, err := s.playedChain(name); err == nil {
		has = strings.Join(p.source, " >> ")
	}
	for _, n := range order {
		takes = append(takes, *byN[n])
		if has != "" && strings.Join(strings.Fields(byN[n].Notes), " ") == strings.Join(strings.Fields(has), " ") {
			now = n
		}
	}
	return takes, now
}

// said is what the set says of the levels (KindVel) or lengths (KindLen)
// of the chain's notes, as written after the word, "" for nothing.
func (s *Set) said(kind Kind, name string) string {
	out := ""
	for _, c := range s.Said(kind) {
		if c.m[1] == name {
			out = c.m[2]
		}
	}
	return out
}

// giveNotes has the chain play notes, with what is said of their levels
// and lengths ("" for nothing).
func (r *Rewrite) giveNotes(p playedChain, name, notes, vel, length string) {
	r.SetLine(p.c.First, name+": "+notes+" >> "+p.rest)
	for _, say := range []struct {
		kind Kind
		text string
	}{{KindVel, vel}, {KindLen, length}} {
		text := say.text
		if text != "" {
			text = name + " " + string(say.kind) + " " + text
		}
		r.Comment(say.kind, name, text)
	}
}

// AddTake writes a take for the chain called name and has the chain play
// it: seq is its notes (TakeSeq), vel each note's velocity, and lenSteps
// how many steps each is held (0: not said). The first time, the notes the
// chain had are kept too, as take 0, with what the set said of their
// levels and lengths. It gives the take's number.
func (s *Set) AddTake(name, seq string, vel []int, lenSteps float64) (*Rewrite, int, error) {
	p, err := s.playedChain(name)
	if err != nil {
		return nil, 0, err
	}
	takes, _ := s.PlayedTakes(name)
	r := s.Rewrite()
	keep := func(n int, notes, vel, length string) {
		tag := "// " + name + " take " + strconv.Itoa(n)
		r.AboveChain(name, tag+": "+notes)
		if vel != "" {
			r.AboveChain(name, tag+" vel "+vel)
		}
		if length != "" {
			r.AboveChain(name, tag+" len "+length)
		}
	}
	n := 1
	if len(takes) == 0 {
		keep(0, strings.Join(p.source, " >> "), s.said(KindVel, name), s.said(KindLen, name))
	} else {
		n = takes[len(takes)-1].N + 1
	}
	words := make([]string, len(vel))
	for i, v := range vel {
		words[i] = strconv.Itoa(v)
	}
	velText, lenText := strings.Join(words, " "), ""
	if lenSteps > 0 {
		lenText = strconv.FormatFloat(lenSteps, 'f', -1, 64)
	}
	keep(n, seq, velText, lenText)
	r.giveNotes(p, name, seq, velText, lenText)
	return r, n, nil
}

// UseTake has the chain called name play take n of those kept for it.
func (s *Set) UseTake(name string, n int) (*Rewrite, error) {
	p, err := s.playedChain(name)
	if err != nil {
		return nil, err
	}
	takes, _ := s.PlayedTakes(name)
	for _, t := range takes {
		if t.N == n {
			r := s.Rewrite()
			r.giveNotes(p, name, t.Notes, t.Vel, t.Len)
			return r, nil
		}
	}
	return nil, fmt.Errorf("%s has no take %d", name, n)
}
