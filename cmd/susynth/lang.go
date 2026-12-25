package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/plan"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// language is the language of the sets the commands read. It is the one
// place they learn that: a command that asks what a set says asks the song
// model for the set in this language, and names none itself. Glicol is the
// only language there is until the program finds its languages in a
// registry.
var language lang.Reader = chosen.Reader()

// songOf is the set code makes, as the song model knows it in any
// language: its lines, its parts and the song its comments make.
func songOf(code string) *songmodel.Set { return songmodel.For(language, code) }

// exampleOf is the language's own code for a kind of thing
// (lang.Exampler's kinds), about name; "" in a language that has none.
func exampleOf(kind, name string) string {
	if e, ok := lang.As[lang.Exampler](language); ok {
		return e.Example(kind, name)
	}
	return ""
}

// mark is what a comment starts with in the sets' language.
func mark() string { return language.Describe().CommentMark }

// tempoOf is the tempo code asks for in a comment, if it does.
func tempoOf(code string) (bpm float64, ok bool) {
	s := songOf(code)
	return s.Tempo, s.Tempo != 0
}

// timeOf is the time signature of code.
func timeOf(code string) (num, den int) { s := songOf(code); return s.Num, s.Den }

// masterOf is the loudness code asks to be exported at, or nil: the
// caller's own, to change.
func masterOf(code string) *songmodel.Mastering {
	if m := songOf(code).Master; m != nil {
		c := *m
		return &c
	}
	return nil
}

// mistakesOf are what code says that cannot be done; hintsOf what is done
// but not as it may seem; aimlessOf the lines aimed at nothing the set has.
// A language that checks no more than it reads has only its reading's
// mistakes.
func mistakesOf(code string) []lang.Mistake {
	// with what it asks for that no added module brings: it is not played
	lacks := live.Missing(code)
	if c, ok := language.(lang.Checker); ok {
		return append(c.Mistakes(code), lacks...)
	}
	return append(language.Read(code).Mistakes, lacks...)
}

// lacksOf is why a set made from a plan cannot be played here though
// nothing in the plan is wrong: its sounds are made with an effect or a
// sample of a module that is not added. nil: it lacks nothing.
func lacksOf(code string) error {
	if lacks := live.Missing(code); len(lacks) > 0 {
		return fmt.Errorf("nothing is written, as what the plan asks for is not all here: %s", lacks[0].Text)
	}
	return nil
}

func hintsOf(code string) []lang.Mistake {
	if c, ok := language.(lang.Checker); ok {
		return c.Hints(code)
	}
	return nil
}

func aimlessOf(code string) []lang.Mistake {
	if c, ok := language.(lang.Checker); ok {
		return c.Aimless(code)
	}
	return nil
}

// What only some languages can do is asked of the sets' language as an
// ability (songmodel's). A command that needs one says that the language
// has no way to do it.

// cannot is the error for what the sets' language has no way to do.
func cannot(what string) error {
	return fmt.Errorf("%s has no way to %s", language.Describe().Name, what)
}

// setWriter is the language's way to write sets from a plan or from notes.
func setWriter() (planWriter, error) {
	if w, ok := lang.As[lang.SetWriter](language); ok {
		return planWriter{w}, nil
	}
	return planWriter{}, cannot("write a set from a plan or from notes")
}

// planWriter is the language's SetWriter, asked with a plan as the
// commands hold one: the language is given the plan as it is written
// (text, which p was read from), and says which part of it each of the
// set's parts is by name.
type planWriter struct{ w lang.SetWriter }

func planParts(p *plan.Plan, of []lang.PartOf) map[string]*plan.Part {
	parts := map[string]*plan.Part{}
	for _, o := range of {
		for _, part := range p.Parts {
			if part.Name == o.Of {
				parts[o.Part] = part
				break
			}
		}
	}
	return parts
}

func (w planWriter) FromPlan(text string, p *plan.Plan) (string, map[string]*plan.Part, error) {
	code, of, err := w.w.FromPlan(text)
	return code, planParts(p, of), err
}

func (w planWriter) AddPart(code, text string, p *plan.Plan, name string, over bool) (string, map[string]*plan.Part, error) {
	out, of, err := w.w.AddPart(code, text, name, over)
	return out, planParts(p, of), err
}

func (w planWriter) FromDoc(d score.Doc, title string, has func(sfz string) bool) string {
	var there []string
	for _, sfz := range w.w.DocInstruments(d) {
		if has(sfz) {
			there = append(there, sfz)
		}
	}
	return w.w.FromDoc(d, title, there)
}

func (w planWriter) ChordsFor(name, label, plays, hits string, chords [][]int) string {
	return w.w.ChordsFor(name, label, plays, hits, chords)
}

// apart reports whether each section of the set sounds by itself as it
// does in the song; false in a language that cannot write a section alone,
// so the set is played whole.
func apart(s *songmodel.Set) bool {
	solo, ok := lang.As[songmodel.Soloist](language)
	return ok && solo.Apart(s.Text())
}

// only is the set as section i alone, and onlyOf that with none but the
// parts in mine. They are asked only of a set that is apart.
func only(s *songmodel.Set, i int) string {
	if solo, ok := lang.As[songmodel.Soloist](language); ok {
		return solo.Only(s.Text(), i)
	}
	return strings.Join(s.Lines, "\n")
}

func onlyOf(s *songmodel.Set, i int, mine map[string]bool) (string, bool) {
	if solo, ok := lang.As[songmodel.Soloist](language); ok {
		return solo.OnlyOf(s.Text(), i, slices.Sorted(maps.Keys(mine)))
	}
	return "", false
}

// ownSamples are the names of the samples a module brings: the program's
// to find, whatever the sets' language.
func ownSamples() []string { return synth.BuiltinSamples() }
