package lang

import "unicode/utf8"

// A set is not given to an engine as it is written: the language makes it
// ready, and whoever runs the engines walks that road by asking the
// language. Conductor is the road, in plain data, so that a language in a
// module can be asked as one compiled in is. None of it is asked on the
// thread that renders.

// Readied is a set as it plays in a section. State is the language's
// own, and no one else's to read: it is given back with every question
// about the set. Made is true of every set a language made ready: the
// zero Readied is none (nothing was playing).
type Readied struct {
	Made    bool    `json:"made,omitempty"`
	Code    string  `json:"code"`              // the set with what its lines have each part play written as the language's own notes
	Section string  `json:"section,omitempty"` // the section it was made ready for
	At      float64 `json:"at,omitempty"`      // the beat its parts count from
	Key     int     `json:"key,omitempty"`     // the key it is in, in semitones
	State   string  `json:"state,omitempty"`
}

// Asked is what a set is to be made ready for.
type Asked struct {
	Set     string  `json:"set"`               // the set as it is written
	Code    string  `json:"code"`              // its code as the language is to have it
	Section string  `json:"section,omitempty"` // the section playing, "" in a set with none
	Key     int     `json:"key,omitempty"`     // the section's key, in semitones
	BPM     float64 `json:"bpm"`               // the tempo it plays at
	// At is the beat the section's patterns count from, Before what was
	// playing (the zero Readied: nothing), and NextBar the beat a part
	// that changes its voices begins on.
	At      float64 `json:"at,omitempty"`
	NextBar float64 `json:"next_bar,omitempty"`
	Before  Readied `json:"before"`
	// Buses is how many notes played by hand the engines can take at once.
	Buses int `json:"buses,omitempty"`
}

// Tried is code an engine was given for a moment, where no one hears it,
// and what the engine said against it ("": it took it).
type Tried struct {
	Code    string `json:"code"`
	Refused string `json:"refused,omitempty"`
}

// Remark is what making a set ready says: a step that was left out.
type Remark struct {
	Text string `json:"text"`
	Warn bool   `json:"warn,omitempty"` // it is worth a warning
}

// Ready is a set made ready, or what must be tried first.
type Ready struct {
	// Try is code to try on an engine before the set can be made ready:
	// Ready is then asked again, with what the engine said of it among
	// tried. "" when the rest is the answer.
	Try     string   `json:"try,omitempty"`
	Readied Readied  `json:"readied"`
	Played  string   `json:"played,omitempty"` // the code the engines are given
	Voices  []string `json:"voices,omitempty"` // the parts given voices for notes played by hand
	Said    []Remark `json:"said,omitempty"`
}

// MaxTries is how many times a set's making ready may ask for a try: a
// language that asks for more is not asked again.
const MaxTries = 16

// PartSteps are the steps of one heard part.
type PartSteps struct {
	Part  string `json:"part"`
	Steps Steps  `json:"steps"`
}

// SampleUse is a sample code names, and the line it is first on.
type SampleUse struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

// Conductor is a language whose sets an engine plays.
type Conductor interface {
	// VersionOf is the version of the engine that plays code: the one
	// the code asks for, or the reader's own.
	VersionOf(code string) string
	// OwnSound is the name the engine gives a note the language sounds
	// itself.
	OwnSound() string
	// Explain gives what an engine said against code, at a line and a
	// column of it, in plain words; Failed what to say of code an engine
	// of a version failed on, where said is what the engine said as it
	// did.
	Explain(code string, line, col int, said string) string
	Failed(version, said string) string

	// Ready makes a set ready to play. A step is tried on an engine
	// before it is kept: where the answer's Try is set, that code is
	// tried and Ready asked again with tried longer by it, until it is
	// not. The same question has the same answer.
	Ready(a Asked, tried []Tried) Ready
	// Rescore is a set as it plays in another section, from a beat: was
	// is what plays now, whose parts go on (the zero Readied: they all
	// begin).
	Rescore(set, section string, key int, bpm, at float64, was Readied, nextBar float64) Readied
	// Fresh reports whether a part of p plays other voices than it did in
	// was, and so begins anew; Begun is p with its parts counted from a
	// beat; Steps are where each heard part's notes are written, timed at
	// a tempo.
	Fresh(p, was Readied) bool
	Begun(p Readied, beat float64) Readied
	Steps(p Readied, bpm float64) []PartSteps
	// Variant is the code the engines are given for a set made ready, in
	// a key, at a tempo.
	Variant(set string, p Readied, key int, bpm float64, voices []string, buses int) string
	// WithOld is code with a set going out beside it as one code; OldNames
	// the names that set's parts play under, in the order of heard; and
	// OldPart the name a part of it had, and whether it is one.
	WithOld(code, old string, oldBPM float64) string
	OldNames(heard []string) []string
	OldPart(part string) (was string, old bool)
	// Split cuts code among so many engines, keeping each part that plays
	// where home has it (homeIn[i] is the engine homeParts[i] is on), and
	// gives the code of each engine and the engine each part is on.
	Split(code string, engines int, homeParts []string, homeIn []int) (parts []string, names []string, in []int)
	// Samples are the samples code names, each once, and RenameSamples
	// code with each of from called as the same of to.
	Samples(code string) []SampleUse
	RenameSamples(code string, from, to []string) string
	// Sings are the words a set gives a part to sing, one a note, and
	// Pitches the notes the part plays.
	Sings(code, part string) []string
	Pitches(code, part string) []int
	// Expands reports whether code carries what is run before it is read
	// (Expander).
	Expands(code string) bool
}

// Turner is a Conductor that can have a set's parts begin part-way through
// what they play: those of a set going out begin anew under other names
// (WithOld), and are to go on from where they were.
type Turner interface {
	// Turned is code, which is p as its engines are given it (Variant),
	// with the notes of each of parts written so that it begins on beats on
	// from its first, round and round. turned are the heard parts whose
	// Steps are so moved, and by how much of the time their notes take to
	// come round: a step at At is then at At - by, in 0 up to 1. A part
	// that p has begin where it is due already, or that cannot be turned,
	// is left as it is.
	Turned(p Readied, code string, parts []string, on []float64) (out string, turned []string, by []float64)
}

// Expander runs what code carries that is run before the code is read
// (in Glicol, JavaScript). A module may keep it in a file of its own
// (the role "expander"), which is loaded only for a set that has any.
type Expander interface {
	// Expand gives the code with each piece's value in its place.
	// samples are the names a piece may pick a sample from, and seed
	// what its random numbers begin from: the same seed, the same code.
	Expand(code string, samples []string, seed int64) Expanded
}

// Expanded is code with what it carried run.
type Expanded struct {
	Code  string       `json:"code"`
	Said  []ExpandSaid `json:"said,omitempty"`  // what the pieces said
	Wants []ExpandWant `json:"wants,omitempty"` // the samples they asked for from the web
	Moved Moved        `json:"moved"`           // where the places in Code were written
}

// ExpandSaid is what a piece on a line said.
type ExpandSaid struct {
	Line int    `json:"line"`
	Warn bool   `json:"warn,omitempty"`
	Text string `json:"text"`
}

// ExpandWant is a sample a piece on a line asked for from the web.
type ExpandWant struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Line int    `json:"line"`
}

// Pos is a place in code: a line counted from 1, and a column in runes
// from 0.
type Pos struct {
	Line int `json:"line"`
	Col  int `json:"col"`
}

func (p Pos) before(q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col }

// MovedPiece is one piece that was run: where its value is in the code
// that came of it (Out0 up to Out1), and where the piece was written (In0
// up to In1).
type MovedPiece struct {
	Out0 Pos `json:"out0"`
	Out1 Pos `json:"out1"`
	In0  Pos `json:"in0"`
	In1  Pos `json:"in1"`
}

// Moved takes places in code that was expanded to where they were
// written: a piece's value has other lines and columns than the piece. The
// zero Moved is of code nothing was run in (Ran), and takes every place
// to itself.
type Moved struct {
	Pieces []MovedPiece `json:"pieces,omitempty"` // in the order they are written
	Lines  []string     `json:"lines,omitempty"`  // the code as written
}

// Ran reports whether anything was run for the code m is of.
func (m Moved) Ran() bool { return len(m.Lines) > 0 }

// back is where p was written, and whether p is in a piece's value.
func (m Moved) back(p Pos) (Pos, bool) {
	var e *MovedPiece
	for i := range m.Pieces {
		if p.before(m.Pieces[i].Out0) {
			break
		}
		e = &m.Pieces[i]
	}
	switch {
	case e == nil:
		return p, false
	case p.before(e.Out1):
		return e.In0, true
	case p.Line == e.Out1.Line:
		return Pos{e.In1.Line, e.In1.Col + p.Col - e.Out1.Col}, false
	}
	return Pos{p.Line + e.In1.Line - e.Out1.Line, p.Col}, false
}

// Line is the line a line of the expanded code was written on.
func (m Moved) Line(line int) int {
	if line <= 0 {
		return line
	}
	p, _ := m.back(Pos{line, 0})
	return p.Line
}

// Span is where a part of one line of the expanded code (from up to to,
// with the text there) was written. A part inside a piece's value is the
// piece, with the text written there: its own text is not in the code the
// person sees.
func (m Moved) Span(line, from, to int, text string) (int, int, int, string) {
	if line <= 0 {
		return line, from, to, text
	}
	f, inside := m.back(Pos{line, from})
	if inside {
		for _, e := range m.Pieces {
			if e.In0 == f {
				end := e.In1
				if end.Line != f.Line { // a piece over lines lights its first
					end = Pos{f.Line, utf8.RuneCountInString(m.line(f.Line))}
				}
				if r := []rune(m.line(f.Line)); f.Col >= 0 && f.Col <= end.Col && end.Col <= len(r) {
					return f.Line, f.Col, end.Col, string(r[f.Col:end.Col])
				}
				return f.Line, f.Col, end.Col, text
			}
		}
	}
	t, _ := m.back(Pos{line, to})
	if t.Line != f.Line {
		t = Pos{f.Line, utf8.RuneCountInString(m.line(f.Line))}
	}
	return f.Line, f.Col, t.Col, text
}

func (m Moved) line(n int) string {
	if n < 1 || n > len(m.Lines) {
		return ""
	}
	return m.Lines[n-1]
}
