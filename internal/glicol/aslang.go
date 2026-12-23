package glicol

import (
	"fmt"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Lang is Glicol as the program asks a language to be (internal/lang): its
// Reader, which also writes a chain's notes. It answers from the same
// reading the rest of this package gives (Parse), so the two agree.
//
// The half that plays (lang.Engine) is not here: Glicol's engine is run by
// internal/glicolvm and kept in step by internal/live, and comes behind the
// interface when internal/live is split.
var Lang lang.PartWriter = asLang{}

type asLang struct{}

func (asLang) Describe() lang.Description {
	d := lang.Description{
		Name: "glicol", Kind: lang.Sound, Version: DefaultVersion, Versions: slices.Clone(Versions),
		Extensions: []string{".glicol"}, CommentMark: inGlicol.Mark, PartWord: inGlicol.Part, MinTempo: minBPM, MaxTempo: maxBPM,
	}
	for n := range Nodes {
		d.Words = append(d.Words, lang.Word{Text: n, Group: "node"})
	}
	slices.SortFunc(d.Words, func(a, b lang.Word) int { return strings.Compare(a.Text, b.Text) })
	return d
}

// Read gives what Glicol itself has in a set: its chains, its comments,
// the samples it names. The tempo is 0, for Glicol's code has no word for
// one: a set says it in a comment, which the program reads. Its mistakes
// are those of the lines that choose the engine; what the engine says of
// the code comes when it is run (lang.Player's Update).
func (asLang) Read(code string) lang.Reading {
	s := Parse(code)
	var r lang.Reading
	for _, c := range s.Chains {
		r.Parts = append(r.Parts, lang.Part{Name: c.Name, First: c.First, Last: c.Last, Heard: slices.Contains(s.Heard, c.Name)})
	}
	for _, c := range score.Comments(s.Lines, CommentMark) {
		r.Comments = append(r.Comments, lang.Comment{Line: c.No, Text: c.Text})
	}
	for _, u := range s.Samples {
		r.Samples = append(r.Samples, u.Name)
	}
	r.Input = s.Input
	for _, m := range s.engineMistakes() {
		r.Mistakes = append(r.Mistakes, lang.Mistake{Line: m.Line, Text: m.Text})
	}
	return r
}

// PartNotes is the notes a chain is written with: one seq into a synth, a
// drum or sp (Set.part says what else is refused).
func (asLang) PartNotes(code, part string) (score.Part, error) {
	w, err := Parse(code).part(part)
	return w.part, err
}

// WritePart has a chain play notes: its seq, and the speed before it, are
// written anew (writeSeq), and its synth and all after it stay. Only a
// chain on one line with no comment after it is written: one over several
// lines is its writer's to lay out.
func (asLang) WritePart(code, part string, notes score.Part) ([]lang.Edit, error) {
	s := Parse(code)
	w, err := s.part(part)
	if err != nil {
		return nil, err
	}
	c, _ := s.Chain(part)
	if c.First != c.Last {
		return nil, fmt.Errorf("%s is written over %d lines: only a chain on one line is rewritten", part, c.Last-c.First+1)
	}
	line := s.Lines[c.First-1]
	if stripComment(line) != line {
		return nil, fmt.Errorf("%s has a comment after it on its line, which rewriting it would lose", part)
	}
	nodes := []string{writeSeq(notes, s.Bar())}
	if w.synth != "" {
		nodes = append(nodes, w.synth)
	}
	nodes = append(nodes, w.after...)
	return []lang.Edit{{First: c.First, Last: c.First, Lines: []string{part + ": " + strings.Join(nodes, " >> ")}}}, nil
}

// SongSet is the set code makes, as the song model has it: Glicol's own,
// with its engine line and what it says of a chain that is missing.
func (asLang) SongSet(code string) *songmodel.Set { return &Parse(code).Set }

// Mistakes, Hints and Aimless are the Glicol set's own (lang.Checker).
func (asLang) Mistakes(code string) []lang.Mistake { return asMistakes(Parse(code).Mistakes) }
func (asLang) Hints(code string) []lang.Mistake    { return asMistakes(Parse(code).hints()) }
func (asLang) Aimless(code string) []lang.Mistake  { return asMistakes(Parse(code).midiAimless()) }

func asMistakes(ms []Mistake) []lang.Mistake {
	var out []lang.Mistake
	for _, m := range ms {
		out = append(out, lang.Mistake{Line: m.Line, Text: m.Text})
	}
	return out
}
