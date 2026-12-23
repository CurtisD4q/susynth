package songmodel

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

// Before is the set as it was before the change.
func (r *Rewrite) Before() *Set { return r.set }

// HasLine reports whether the set had a line n.
func (r *Rewrite) HasLine(n int) bool { return n >= 1 && n <= len(r.line) }

// SetLine has line n read text.
func (r *Rewrite) SetLine(n int, text string) {
	if r.HasLine(n) {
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
	if !r.HasLine(n) || from < 0 || to < from || to > len([]rune(r.set.Lines[n-1])) {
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
	if r.HasLine(n) {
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

// AbovePart puts a comment about the part called name above its first
// line, under the comments already there. It reports whether the set has
// the part.
func (r *Rewrite) AbovePart(name, line string) bool {
	c, ok := r.set.Part(name)
	if ok {
		r.Above(c.First, line)
	}
	return ok
}

// Now is line n as it will be, its parts put anew.
func (r *Rewrite) Now(n int) string {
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
			out = append(out, r.Now(i+1))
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
	if !r.HasLine(n) || r.gone[n-1] {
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
	if r.HasLine(n) {
		r.gone[n-1] = true
	}
}

// Comment writes what a set says of its groove (KindSwing, KindHumanise,
// KindVel or KindLen) about the part called chain, or about every part
// for "": text, a comment without its mark, in place of the last the set has
// of that kind about that chain, or else above the chain, or for every
// chain under the comments the set opens with. With text empty, the set's
// comments of that kind about that chain are taken out.
func (r *Rewrite) Comment(kind Kind, chain, text string) {
	mark := r.set.In.Mark
	var have []Said
	for _, c := range r.set.SaidOf(kind) {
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
		r.SetLine(have[len(have)-1].Line, mark+" "+text)
	case chain != "":
		r.AbovePart(chain, mark+" "+text)
	default:
		n := 1
		for n <= len(r.line) && r.set.isComment(r.set.Lines[n-1]) {
			n++
		}
		if n > len(r.line) {
			r.Append(false, mark+" "+text)
		} else {
			r.Above(n, mark+" "+text)
		}
	}
}

// After puts lines under line n of the set.
func (r *Rewrite) After(n int, lines ...string) {
	if n < len(r.set.Lines) {
		r.Above(n+1, lines...)
		return
	}
	r.Append(false, strings.Join(lines, "\n"))
}
