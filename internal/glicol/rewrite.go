package glicol

import (
	"slices"
	"strings"
)

// Rewrite is a change to a set's text, made of changes to its lines. Every
// command that writes into a set (a plug-in's comment, the live moves, a
// number nudged, an example added) makes one, so all of them agree on
// where things go, and the editor takes each as one edit to undo.
//
// Lines are numbered from 1, as the set had them before the change,
// whatever else the Rewrite does: a line put above line 3 does not make
// line 3 line 4 to the next call.
type Rewrite struct {
	set   *Set
	line  []string       // each line as it will be
	gone  []bool         // the lines taken out
	above [][]string     // the lines put above each
	spans map[int][]span // parts of a line put anew
	end   []block        // what is added at the end
}

type span struct {
	from, to int
	text     string
}

type block struct {
	gap   bool
	lines []string
}

// Rewrite begins a change to the set. The Set itself is not changed:
// Text is the code after it.
func (s *Set) Rewrite() *Rewrite {
	return &Rewrite{
		set:   s,
		line:  slices.Clone(s.Lines),
		gone:  make([]bool, len(s.Lines)),
		above: make([][]string, len(s.Lines)),
		spans: map[int][]span{},
	}
}

// Set is the set as it was before the change.
func (r *Rewrite) Set() *Set { return r.set }

func (r *Rewrite) has(n int) bool { return n >= 1 && n <= len(r.line) }

// SetLine has line n read text.
func (r *Rewrite) SetLine(n int, text string) {
	if r.has(n) {
		r.line[n-1], r.gone[n-1] = text, false
		delete(r.spans, n)
	}
}

// SetSpan puts text in place of the characters from up to to (counted in
// runes from 0, as Span counts them) of line n as the set has it. Several
// parts of one line can be put anew, if they do not overlap; one that
// overlaps another, or is not in the line, is left out, and SetSpan says
// so.
func (r *Rewrite) SetSpan(n, from, to int, text string) bool {
	if !r.has(n) || from < 0 || to < from || to > len([]rune(r.set.Lines[n-1])) {
		return false
	}
	for _, s := range r.spans[n] {
		if from < s.to && s.from < to || (from == to && from == s.from) {
			return false
		}
	}
	r.spans[n] = append(r.spans[n], span{from, to, text})
	return true
}

// Above puts lines above line n, under any put there before.
func (r *Rewrite) Above(n int, lines ...string) {
	if r.has(n) {
		r.above[n-1] = append(r.above[n-1], lines...)
	}
}

// Append adds text at the end of the set, after the last line that is not
// blank; with gap, a blank line parts it from what is there.
func (r *Rewrite) Append(gap bool, text string) {
	text = strings.Trim(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if text != "" {
		r.end = append(r.end, block{gap, strings.Split(text, "\n")})
	}
}

// AboveChain puts a comment about the chain called name above its first
// line, under the comments already there. It reports whether the set has
// the chain.
func (r *Rewrite) AboveChain(name, line string) bool {
	c, ok := r.set.Chain(name)
	if ok {
		r.Above(c.First, line)
	}
	return ok
}

// ChainComments are the lines of the whole-line comments directly above
// the chain called name: where what is said about a chain is written.
func (s *Set) ChainComments(name string) []int {
	c, ok := s.Chain(name)
	if !ok {
		return nil
	}
	top := c.First
	for top > 1 && strings.HasPrefix(strings.TrimSpace(s.Lines[top-2]), "//") {
		top--
	}
	var out []int
	for n := top; n < c.First; n++ {
		out = append(out, n)
	}
	return out
}

// now is line n as it will be, its parts put anew.
func (r *Rewrite) now(n int) string {
	sp := r.spans[n]
	if len(sp) == 0 {
		return r.line[n-1]
	}
	sp = slices.Clone(sp)
	slices.SortFunc(sp, func(a, b span) int { return b.from - a.from })
	l := []rune(r.line[n-1])
	for _, s := range sp {
		l = append(l[:s.from:s.from], append([]rune(s.text), l[s.to:]...)...)
	}
	return string(l)
}

// body is the lines the set will have, before what is added at the end.
func (r *Rewrite) body() []string {
	var out []string
	for i := range r.line {
		out = append(out, r.above[i]...)
		if !r.gone[i] {
			out = append(out, r.now(i+1))
		}
	}
	return out
}

// Lines are the lines the set will have.
func (r *Rewrite) Lines() []string {
	out := r.body()
	if len(r.end) == 0 {
		return out
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	for _, b := range r.end {
		if b.gap && len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, b.lines...)
	}
	return out
}

// Text is the code the set will have.
func (r *Rewrite) Text() string { return strings.Join(r.Lines(), "\n") }

// Changed reports whether the change changes anything.
func (r *Rewrite) Changed() bool { return !slices.Equal(r.Lines(), r.set.Lines) }

// Where is the line that line n of the set will be on; 0 for a line taken
// out, or one the set did not have.
func (r *Rewrite) Where(n int) int {
	if !r.has(n) || r.gone[n-1] {
		return 0
	}
	at := 0
	for i := 0; i < n; i++ {
		at += len(r.above[i])
		if !r.gone[i] {
			at++
		}
	}
	return at
}

// Added reports whether the change adds anything at the end of the set:
// its last line is then the last of what was added.
func (r *Rewrite) Added() bool { return len(r.end) > 0 }

// Delete takes line n out.
func (r *Rewrite) Delete(n int) {
	if r.has(n) {
		r.gone[n-1] = true
	}
}

// Comment writes what a set says of its groove (KindSwing, KindHumanise,
// KindVel or KindLen) about the chain called chain, or about every chain
// for "": text, a comment without its //, in place of the last the set has
// of that kind about that chain, or else above the chain, or for every
// chain under the comments the set opens with. With text empty, the set's
// comments of that kind about that chain are taken out.
func (r *Rewrite) Comment(kind Kind, chain, text string) {
	var have []Comment
	for _, c := range r.set.Said(kind) {
		if c.Fields[1] == chain {
			have = append(have, c)
		}
	}
	switch {
	case text == "":
		for _, c := range have {
			r.Delete(c.Line)
		}
	case len(have) > 0:
		r.SetLine(have[len(have)-1].Line, "// "+text)
	case chain != "":
		r.AboveChain(chain, "// "+text)
	default:
		n := 1
		for n <= len(r.line) && strings.HasPrefix(strings.TrimSpace(r.set.Lines[n-1]), "//") {
			n++
		}
		if n > len(r.line) {
			r.Append(false, "// "+text)
		} else {
			r.Above(n, "// "+text)
		}
	}
}

// NoteAt is the note of a heard chain written at column col (in runes,
// from 0) of line: the chains that play it, and which of each chain's
// notes it is, from 0. A seq in a ~chain may be played by several.
func (s *Set) NoteAt(line, col int) (chains []string, index int, note Step, ok bool) {
	steps := s.steps(0)
	for _, name := range s.Heard {
		for i, st := range steps[name].Steps {
			if st.Span.Line == line && col >= st.Span.From && col <= st.Span.To {
				chains, index, note, ok = append(chains, name), i, st, true
			}
		}
	}
	return chains, index, note, ok
}

// NoteCount is how many notes the heard chain called name plays in one
// time round its seq.
func (s *Set) NoteCount(name string) int { return len(s.steps(0)[name].Steps) }
