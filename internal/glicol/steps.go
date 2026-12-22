package glicol

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Span is a stretch of one line of the code: its line, from 1, and its
// first and past-last columns in characters (runes), from 0.
type Span struct {
	Line, From, To int
	Text           string // what the code says there
}

// Step is one note a seq plays in its bar: where in the bar (0 up to 1),
// the MIDI note it names (0 for a ~reference) and where it is written.
type Step struct {
	At   float64
	Note int
	Span Span
	// Level is how hard the set says the note is played, above 0 and up
	// to 1, and Beats how long it says it is held. 0: the set does not
	// say, and the note is as its chain makes it.
	Level, Beats float64
	Word         string  // what it sings (// lead sings ah oo)
	From         int     // the note it slides from; 0: it does not
	Glide        float64 // the beats that takes
}

// Steps is what lights up when a heard chain's notes play: the steps of
// the one seq that gives them, how fast that seq goes (speed), and the
// chain's name, for a note no step can be found for.
type Steps struct {
	Name  Span
	Speed float64
	Steps []Step // nil when the chain has no seq, or more than one could play
	// Fresh numbers the chains that play these notes, where the score
	// makes them (scored.go): another number is other chains, whose seqs
	// begin when they are taken in.
	Fresh int
}

// SeqStepsAt reads, for each heard chain of code, the seq that plays its
// notes: one in the chain itself, or else the one ~chain with a seq that it
// takes its sound from. A seq's steps are timed as Glicol times them: the
// bar is shared out among its words, and a word of several notes (_60,
// 60_62) among those.
//
// The steps are where the set's swing and humanise have them played, and
// each has the level and the length the set's vel and len comments give
// it. The code is played at bpm: humanised notes are off by milliseconds,
// which are more of a bar the faster it goes.
func SeqStepsAt(code string, bpm float64) map[string]Steps { return Parse(code).steps(bpm) }

func (s *Set) steps(bpm float64) map[string]Steps {
	lines := s.Lines
	placed := map[[2]int][]float64{} // each seq's steps as they are played, by its line and place
	for _, q := range s.seqs() {
		if _, at, moved := s.played(q, bpm); moved {
			placed[[2]int{q.line, q.from}] = at
		}
	}
	type body struct {
		seq   []Step
		seqs  int
		speed float64
		refs  []string
		name  Span
	}
	bodies := map[string]*body{}
	var order []string
	for _, c := range s.Chains {
		b := &body{speed: 1}
		bodies[c.Name] = b
		order = append(order, c.Name)
		for ln := c.First; ln <= c.Last; ln++ {
			line := stripComment(lines[ln-1])
			start := 0
			if ln == c.First {
				i := strings.Index(line, ":")
				nameAt := strings.Index(line, c.Name)
				b.name = Span{Line: ln, From: runeCol(line, nameAt), To: runeCol(line, nameAt+len(c.Name)), Text: c.Name}
				start = i + 1
			}
			for _, node := range splitNodes(line, start) {
				words := fieldsAt(line, node.from, node.to)
				if len(words) == 0 {
					continue
				}
				switch words[0].text {
				case "seq":
					b.seqs++
					b.seq = seqSteps(line, ln, words[1:])
					if len(words) > 1 {
						if at, ok := placed[[2]int{ln, words[1].from}]; ok && len(at) == len(b.seq) {
							for i := range b.seq {
								b.seq[i].At = at[i]
							}
						}
					}
				case "speed":
					if len(words) > 1 {
						if v, err := Number(words[1].text); err == nil && v > 0 {
							b.speed = v
						}
					}
				}
				for _, w := range words {
					if strings.HasPrefix(w.text, "~") && len(w.text) > 1 {
						b.refs = append(b.refs, w.text)
					}
				}
			}
		}
	}
	out := map[string]Steps{}
	for _, name := range order {
		if strings.HasPrefix(name, "~") {
			continue
		}
		b := bodies[name]
		st := Steps{Name: b.name, Speed: b.speed}
		switch {
		case b.seqs == 1:
			st.Steps = b.seq
		case b.seqs == 0:
			// the notes come from a ~chain with a seq: if just one is reached
			var found *body
			n := 0
			seen := map[string]bool{}
			var walk func(refs []string)
			walk = func(refs []string) {
				for _, r := range refs {
					rb := bodies[r]
					if rb == nil || seen[r] {
						continue
					}
					seen[r] = true
					if rb.seqs > 0 {
						n += rb.seqs
						found = rb
						continue
					}
					walk(rb.refs)
				}
			}
			walk(b.refs)
			if n == 1 {
				st.Steps, st.Speed = found.seq, found.speed
			}
		}
		// what the set says of each of the chain's notes, in turn
		vel, length, g := s.Vels[name], s.Lens[name], s.GrooveOf(name)
		if len(st.Steps) > 0 && (len(vel) > 0 || len(length) > 0 || g.HumanLevel > 0) {
			st.Steps = slices.Clone(st.Steps) // another chain may play the same seq
			for i := range st.Steps {
				p := &st.Steps[i]
				if len(vel) > 0 {
					p.Level = vel[i%len(vel)]
				}
				if g.HumanLevel > 0 {
					if p.Level == 0 {
						p.Level = 1
					}
					p.Level *= 1 - g.HumanLevel/100*chance(name, i, "level")
				}
				if len(length) > 0 {
					p.Beats = length[i%len(length)]
				}
			}
		}
		out[name] = st
	}
	return out
}

// Find is the step a note played at phase (0 up to 1, through the seq's
// bar) is, if one is there: within tol of the bar and naming that note
// (or a ~reference, whose note cannot be known here).
func (s Steps) Find(phase float64, note int, tol float64) (Step, bool) {
	for _, st := range s.Steps {
		d := phase - st.At
		if d > 0.5 {
			d--
		} else if d < -0.5 {
			d++
		}
		if d < 0 {
			d = -d
		}
		if d <= tol && (st.Note == 0 || st.Note == note) {
			return st, true
		}
	}
	return Step{}, false
}

type word struct {
	text     string
	from, to int // bytes
}

type nodeRange struct{ from, to int }

// splitNodes cuts line, from byte start on, at each >>.
func splitNodes(line string, start int) []nodeRange {
	var out []nodeRange
	from := start
	for {
		i := strings.Index(line[from:], ">>")
		if i < 0 {
			out = append(out, nodeRange{from, len(line)})
			return out
		}
		out = append(out, nodeRange{from, from + i})
		from += i + 2
	}
}

func fieldsAt(line string, from, to int) []word {
	var out []word
	i := from
	for i < to {
		for i < to && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		j := i
		for j < to && line[j] != ' ' && line[j] != '\t' {
			j++
		}
		if j > i {
			out = append(out, word{line[i:j], i, j})
		}
		i = j
	}
	return out
}

// seqSteps times the words of a seq as Glicol does.
func seqSteps(line string, ln int, words []word) []Step {
	var out []Step
	n := float64(len(words))
	for i, w := range words {
		parts := splitCompound(w.text)
		for j, p := range parts {
			if p.text == "_" {
				continue
			}
			note := 0
			if !strings.HasPrefix(p.text, "~") {
				v, err := strconv.Atoi(p.text)
				if err != nil {
					continue
				}
				note = v
			}
			at := (float64(j)/float64(len(parts)) + float64(i)) / n
			from := w.from + p.from
			out = append(out, Step{At: at, Note: note, Span: Span{
				Line: ln, From: runeCol(line, from), To: runeCol(line, from+len(p.text)), Text: p.text,
			}})
		}
	}
	return out
}

// splitCompound cuts a seq word into its notes: "_60" is _ and 60, "~a~b"
// is ~a and ~b, "60_62" is 60, _ and 62.
func splitCompound(s string) []word {
	var out []word
	i := 0
	for i < len(s) {
		switch {
		case s[i] == '_':
			out = append(out, word{"_", i, i + 1})
			i++
		case s[i] == '~':
			j := i + 1
			if j < len(s) && s[j] >= 'a' && s[j] <= 'z' {
				j++ // a seq names a chain of one letter
			}
			out = append(out, word{s[i:j], i, j})
			i = j
		default:
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j == i {
				j = i + 1
			}
			out = append(out, word{s[i:j], i, j})
			i = j
		}
	}
	return out
}

func runeCol(line string, byteAt int) int {
	if byteAt < 0 {
		return 0
	}
	if byteAt > len(line) {
		byteAt = len(line)
	}
	return utf8.RuneCountInString(line[:byteAt])
}
