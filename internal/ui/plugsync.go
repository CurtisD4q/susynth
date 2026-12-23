package ui

import (
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/plughost"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// A plug-in's window and the code in step: a control the set sets with a
// `// set "Plug" "Control" v` line shows it (" //" in the comment colour,
// and its knob drawn in that colour), and turning it there rewrites the
// line, so the code says what is heard. The other way is the run: a run
// sets the controls its lines name, and the window shows them.

// setsCache is the set's set lines, read again only when the code changes.
type setsCache struct {
	text   string
	sets   []songmodel.PlugSet
	copies map[string][]string
}

// codedSets are the lines of the set that set plug-in name's controls,
// by control name lowered: its own lines, or, for a copy a group line
// made (Kars#2), the lines of the plug-in it copies.
func (a *App) codedSets(name string) map[string]songmodel.PlugSet {
	if a.ed == nil {
		return nil
	}
	text := a.ed.Text()
	if a.setLines == nil || a.setLines.text != text {
		a.setLines = &setsCache{text: text, sets: glicol.PlugSets(text), copies: glicol.PlugCopies(text)}
	}
	of := strings.ToLower(name)
	base := strings.ToLower(plughost.BaseName(name))
	for _, c := range a.setLines.copies[base] {
		if strings.EqualFold(c, name) {
			of = base // a copy: set by its original's lines
		}
	}
	out := map[string]songmodel.PlugSet{}
	for _, ps := range a.setLines.sets {
		if strings.ToLower(ps.Plug) == of {
			out[strings.ToLower(ps.Control)] = ps // the last line for a control is the one that holds
		}
	}
	return out
}

// codeFollows rewrites the set line that sets plug's control, if there is
// one, to v. It reports whether there was.
func (a *App) codeFollows(plug, control string, v float64) bool {
	ps, ok := a.codedSets(plug)[strings.ToLower(control)]
	if !ok {
		return false
	}
	r := a.rewriting()
	r.SetLine(ps.Line, glicol.PlugSetLine(ps.Plug, ps.Control, v))
	a.rewrite("plugset", r) // turns in a row are taken back together
	return true
}
