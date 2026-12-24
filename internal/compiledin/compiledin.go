// Package compiledin is what only a language compiled into susynth can
// do: the one ability that is not plain data yet, and so does not cross
// to a language in a module. It is given a plan of a song as the program
// holds it, and a function. The abilities a module answers too are the
// kit's (kit/lang/abilities.go).
//
// They are asked for as the others are, with lang.As.
package compiledin

import (
	"github.com/CurtisD4q/susynth/kit/plan"
	"github.com/CurtisD4q/susynth/kit/score"
)

// SetWriter is a language that writes whole sets and parts from what no
// language owns: a plan of a song in words, or a song as notes.
type SetWriter interface {
	// FromPlan is a plan as a set, and the part of the plan each of the
	// set's parts is.
	FromPlan(p *plan.Plan) (code string, parts map[string]*plan.Part, err error)
	// AddPart is code with one part of the plan written into it, over the
	// part's own lines only when over says so.
	AddPart(code string, p *plan.Plan, name string, over bool) (string, map[string]*plan.Part, error)
	// FromDoc is a song of notes as a set, called title; has reports
	// whether a sampled instrument is there to play a part.
	FromDoc(d score.Doc, title string, has func(sfz string) bool) string
	// ChordsFor is a new part, called name, that plays a run of chords on
	// what plays names, struck as hits says.
	ChordsFor(name, label, plays, hits string, chords [][]int) string
}
