package glicol

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// A chain's grid is its seq as steps to edit: a cell for each word of the
// seq, a note or a rest. A change to a cell is a change to that word of
// the code. What a cell cannot say (a word of several notes, a ~chain) is
// shown and left to the code, and so is a whole chain whose notes are not
// its own seq's: a pattern's, a drummer's, the chords'.

// GridCell is one step.
type GridCell struct {
	Text   string
	Note   int  // 0: a rest, or not a single note
	Locked bool // more than one note, or a ~chain: changed in the code
	// Index is which of the chain's notes it is, from 0 (-1: a rest):
	// what its vel, len and slide lines count by.
	Index        int
	Level, Beats float64 // as the set's vel and len lines say; 0: they do not
	Slides       bool
	line         int
	from, to     int // runes
}

// Grid is a chain's steps.
type Grid struct {
	Chain string
	Cells []GridCell
	Speed float64 // times round in a bar
	Drum  bool    // its notes are hits: one is as good as another
	// Why says why the steps cannot be changed here ("": they can).
	Why string
}

// Grid is the steps of the chain called name.
func (s *Set) Grid(name string) Grid {
	g := Grid{Chain: name, Speed: 1}
	c, ok := s.Chain(name)
	if !ok {
		g.Why = "it is not in the code"
		return g
	}
	_, g.Drum, _ = s.chainNotes(c)
	var own []seqNode
	for _, q := range s.seqs() {
		if q.chain == name {
			own = append(own, q)
		}
	}
	switch {
	case len(own) == 0:
		g.Why = "it has no seq of its own: its notes come from another chain, or it has none"
		return g
	case len(own) > 1:
		g.Why = "it has more than one seq: change them in the code"
		return g
	}
	q := own[0]
	g.Speed = q.speed
	line := stripComment(s.Lines[q.line-1])
	played := s.steps(0)[name].Steps
	n := 0
	for _, w := range q.words {
		cell := GridCell{Text: w.text, Index: -1, line: q.line, from: runeCol(line, w.from), to: runeCol(line, w.to)}
		parts := splitCompound(w.text)
		notes := 0
		for _, p := range parts {
			if p.text != "_" {
				notes++
			}
		}
		v, err := strconv.Atoi(w.text)
		switch {
		case w.text == "_":
		case err == nil && len(parts) == 1:
			cell.Note, cell.Index = v, n
			if n < len(played) && len(played) > 0 {
				cell.Level, cell.Beats = played[n].Level, played[n].Beats
			}
		default:
			cell.Locked = true
		}
		n += notes
		g.Cells = append(g.Cells, cell)
	}
	for _, r := range s.Score.Rules { // the notes Alt+G has slide, or all of them
		if r.Kind != score.KindSlide || r.Err != "" || len(r.Sections) > 0 || r.ToBar > 0 || !slices.Contains(r.Names, name) {
			continue
		}
		for i := range g.Cells {
			if k := g.Cells[i].Index; k >= 0 && (len(r.Notes) == 0 || slices.Contains(r.Notes, k+1)) {
				g.Cells[i].Slides = true
			}
		}
	}
	if n != len(played) { // its notes are not these alone: nothing is said of each
		for i := range g.Cells {
			g.Cells[i].Level, g.Cells[i].Beats = 0, 0
		}
	}
	if !s.standsAside(name, s.Score.About(name)) {
		for _, r := range s.Score.About(name) {
			switch r.Kind {
			case score.KindIn, score.KindFollow, score.KindArp, score.KindDrummer:
				g.Why = fmt.Sprintf("line %d (// %s) says what it plays: its seq is not what is heard", r.Line, r.Text)
			}
		}
	}
	return g
}

// SetCell writes a cell of the grid: a note, or "_" for a rest.
func (r *Rewrite) SetCell(g Grid, i int, text string) bool {
	if i < 0 || i >= len(g.Cells) || g.Why != "" || g.Cells[i].Locked {
		return false
	}
	c := g.Cells[i]
	return r.SetSpan(c.line, c.from, c.to, text)
}

// SetCells writes the whole grid anew: as many steps as there are words.
func (r *Rewrite) SetCells(g Grid, words []string) bool {
	if len(g.Cells) == 0 || len(words) == 0 || g.Why != "" {
		return false
	}
	first, last := g.Cells[0], g.Cells[len(g.Cells)-1]
	return r.SetSpan(first.line, first.from, last.to, strings.Join(words, " "))
}

// Words are the grid's steps as the code has them.
func (g Grid) Words() []string {
	out := make([]string, len(g.Cells))
	for i, c := range g.Cells {
		out[i] = c.Text
	}
	return out
}

// Doubled is the grid with twice the steps, each note where it was: a
// rest after every step, and a word of several notes made two.
func (g Grid) Doubled() []string {
	var out []string
	for _, c := range g.Cells {
		var long []string // its parts, a rest after each
		parts := splitCompound(c.Text)
		for _, p := range parts {
			long = append(long, p.text, "_")
		}
		out = append(out, strings.Join(long[:len(parts)], ""), strings.Join(long[len(parts):], ""))
	}
	return out
}

// Halved is the grid with half the steps, each note where it was: Doubled
// undone. false where two steps cannot be one: a note would go, or two
// would stand side by side in a word, which Glicol plays as one.
func (g Grid) Halved() ([]string, bool) {
	if len(g.Cells) < 2 || len(g.Cells)%2 != 0 {
		return nil, false
	}
	rest := func(ps []word) bool {
		return !slices.ContainsFunc(ps, func(p word) bool { return p.text != "_" })
	}
	var out []string
	for i := 0; i < len(g.Cells); i += 2 {
		a, b := splitCompound(g.Cells[i].Text), splitCompound(g.Cells[i+1].Text)
		if len(b) == 1 && rest(b) {
			b = slices.Repeat(b, len(a)) // as long as the first, in parts of its length
		}
		if len(a) == 1 && rest(a) {
			a = slices.Repeat(a, len(b))
		}
		if len(a) != len(b) {
			return nil, false
		}
		both := append(slices.Clone(a), b...)
		for len(both)%2 == 0 { // the fewest parts that say it
			var odd, even []word
			for k, p := range both {
				if k%2 == 0 {
					even = append(even, p)
				} else {
					odd = append(odd, p)
				}
			}
			if !rest(odd) {
				break
			}
			both = even
		}
		text := ""
		for k, p := range both {
			if k > 0 && p.text != "_" && both[k-1].text != "_" {
				return nil, false
			}
			text += p.text
		}
		out = append(out, text)
	}
	return out, true
}

// CellAt is where cell i is written: its line, and its first column.
func (g Grid) CellAt(i int) (line, col int) { return g.Cells[i].line, g.Cells[i].from }

// NoteMoved keeps what the set says of each of a chain's notes with its
// note when one is put in or taken out as note k (from 0) of the n the
// chain had: its vel and len lines, where they have a word for each note,
// and the notes its slide line names. A vel or len of fewer words is a
// pattern that goes round, and is left.
func (r *Rewrite) NoteMoved(chain string, k, n int, added bool) {
	s := r.set
	for _, kind := range []Kind{KindVel, KindLen} {
		for _, c := range s.Said(kind) {
			words := strings.Fields(c.Fields[2])
			if c.Fields[1] != chain || len(words) != n || k > len(words) {
				continue
			}
			if added {
				words = slices.Insert(words, k, "-")
			} else if k < len(words) {
				words = slices.Delete(words, k, k+1)
			}
			said := false
			for _, w := range words {
				said = said || w != "-"
			}
			if !said {
				r.Delete(c.Line)
				continue
			}
			r.SetLine(c.Line, "// "+chain+" "+string(kind)+" "+strings.Join(words, " "))
		}
	}
	for _, x := range s.Score.Rules {
		if x.Kind != score.KindSlide || x.Err != "" || len(x.Notes) == 0 || !slices.Equal(x.Names, []string{chain}) {
			continue
		}
		var notes []string
		for _, note := range x.Notes { // counted from 1
			switch {
			case added && note > k:
				note++
			case !added && note == k+1:
				continue
			case !added && note > k+1:
				note--
			}
			notes = append(notes, strconv.Itoa(note))
		}
		head, _, _ := strings.Cut(x.Text, " notes ")
		if len(notes) == 0 {
			r.Delete(x.Line)
			continue
		}
		rest := ""
		if _, after, ok := strings.Cut(x.Text, " bars "); ok {
			rest = " bars " + after
		} else if _, after, ok := strings.Cut(x.Text, " in "); ok {
			rest = " in " + after
		}
		r.SetLine(x.Line, "// "+head+" notes "+strings.Join(notes, " ")+rest)
	}
}

// NotesBefore is how many of the chain's notes come before cell i, and
// how many it has in all.
func (g Grid) NotesBefore(i int) (before, all int) {
	for j, c := range g.Cells {
		n := 0
		for _, p := range splitCompound(c.Text) {
			if p.text != "_" {
				n++
			}
		}
		if j < i {
			before += n
		}
		all += n
	}
	return before, all
}
