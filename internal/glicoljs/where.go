package glicoljs

import (
	"strings"
	"unicode/utf8"
)

// Run puts each ##...# piece's value in its place, so the code it gives
// back has its lines and columns moved from where they were written: a
// piece over three lines whose value is 60 takes two lines out, and a 60
// written as ##n# is two runes shorter. A Map takes a place in the code Run
// gave back to the place it was written, so what lights up, and the line an
// error names, is where the person reads it.

// Pos is a place in code: a line counted from 1, and a column in runes
// from 0 (as glicol.Span has them).
type Pos struct{ Line, Col int }

func (p Pos) before(q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col }

// after is p moved past s.
func (p Pos) after(s string) Pos {
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return Pos{p.Line + strings.Count(s, "\n"), utf8.RuneCountInString(s[i+1:])}
	}
	return Pos{p.Line, p.Col + utf8.RuneCountInString(s)}
}

// edit is one piece: where its value is in the code Run gave back (out),
// and where the piece was written (in), each from its start to its end.
type edit struct{ out0, out1, in0, in1 Pos }

// Map takes places in the code Run gave back to where they were written.
// The zero Map, and a nil one, take every place to itself.
type Map struct {
	edits []edit
	lines []string // the code as written
}

// back is where p was written, and whether p is in a piece's value.
func (m *Map) back(p Pos) (Pos, bool) {
	if m == nil {
		return p, false
	}
	var e *edit
	for i := range m.edits {
		if p.before(m.edits[i].out0) {
			break
		}
		e = &m.edits[i]
	}
	switch {
	case e == nil:
		return p, false
	case p.before(e.out1):
		return e.in0, true
	case p.Line == e.out1.Line:
		return Pos{e.in1.Line, e.in1.Col + p.Col - e.out1.Col}, false
	}
	return Pos{p.Line + e.in1.Line - e.out1.Line, p.Col}, false
}

// Line is the line a line of the code Run gave back was written on.
func (m *Map) Line(line int) int {
	if line <= 0 {
		return line
	}
	p, _ := m.back(Pos{line, 0})
	return p.Line
}

// Span is where a part of one line of the code Run gave back (from up to
// to, with the text there) was written. A part inside a piece's value is
// the piece, with the text written there: its own text is not in the code
// the person sees.
func (m *Map) Span(line, from, to int, text string) (int, int, int, string) {
	if m == nil || line <= 0 {
		return line, from, to, text
	}
	f, inside := m.back(Pos{line, from})
	if inside {
		for _, e := range m.edits {
			if e.in0 == f {
				end := e.in1
				if end.Line != f.Line { // a piece over lines lights its first
					end = Pos{f.Line, utf8.RuneCountInString(m.line(f.Line))}
				}
				return f.Line, f.Col, end.Col, string([]rune(m.line(f.Line))[f.Col:end.Col])
			}
		}
	}
	t, _ := m.back(Pos{line, to})
	if t.Line != f.Line {
		t = Pos{f.Line, utf8.RuneCountInString(m.line(f.Line))}
	}
	return f.Line, f.Col, t.Col, text
}

func (m *Map) line(n int) string {
	if n < 1 || n > len(m.lines) {
		return ""
	}
	return m.lines[n-1]
}
