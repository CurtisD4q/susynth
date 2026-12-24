package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// Enter on an installed plug-in adds it to the music: it asks which chain
// should play it, and writes the comment that says so (songmodel.Plugs) on the
// line above that chain. An instrument plays the chain's notes, in place of
// one it played before; an effect is one more the chain's sound goes
// through. Or it starts a chain of its own. The Play page then has the
// cursor on that chain, so ^E runs it.

const newLoopChoice = "a new {part} of its own"

// loopNames is the heard chains in the code, in order.
func (a *App) loopNames() []string {
	var out []string
	for i := range a.ed.lines {
		if m := loopRe.FindStringSubmatch(a.ed.Line(i)); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

// addToLoop asks which chain plays plug-in p, and writes it in.
func (a *App) addToLoop(p plugin.Info) {
	choices := a.loopNames()
	newLoopChoice := a.w(newLoopChoice)
	choices = append(choices, newLoopChoice)
	what := "plays it"
	if p.Kind == plugin.Effect {
		what = "goes through it"
	}
	got := newLoopChoice
	if a.ctx != nil && len(choices) > 1 {
		var ok bool
		got, ok = a.ctx.Choose(a.w("Which {part} ")+what+"?", choices, p.Name+a.w(": a comment above the {part} says so, and ^E on Play runs it"))
		if !ok {
			return
		}
	}
	var chain string
	if got == newLoopChoice {
		chain = a.newPlugLoop(p, "")
	} else {
		chain = got
		if !a.putInLoop(chain, p) {
			a.say(a.w("could not find the {part} ")+chain+" in the code", true)
			return
		}
	}
	a.gotoLoop(chain)
	a.say(fmt.Sprintf("%s is on %s — ^E runs it", p.Name, chain), false)
	a.gotoPage(pagePlay)
}

// putInLoop writes the comment that has chain play plug-in p above the
// chain's first line. An instrument's takes
// the place of the one the chain played before; an effect's is added
// after the chain's others, unless it is there already.
func (a *App) putInLoop(chain string, p plugin.Info) bool {
	r := a.rewriting()
	set := r.Before()
	if !set.Hears(chain) {
		return false
	}
	effect := p.Kind == plugin.Effect
	line := a.mark() + " " + songmodel.PlugSays(chain, p.Name, effect, "")
	above := set.PartComments(chain)
	for _, u := range set.Plugs {
		if u.Part != chain || !slices.Contains(above, u.Line) {
			continue
		}
		switch {
		case !effect && !u.Effect: // the instrument before
			r.SetLine(u.Line, line)
			a.rewrite("plugin", r)
			return true
		case effect && u.Effect && strings.EqualFold(u.Name, p.Name): // there already
			return true
		}
	}
	r.AbovePart(chain, line)
	a.rewrite("plugin", r)
	return true
}

// newPlugLoop adds a chain of its own for plug-in p at the end of the set,
// and is its name: notes for an instrument, a drum for an effect to hear.
func (a *App) newPlugLoop(p plugin.Info, preset string) string {
	name := a.plugChainName(p.Name)
	r := a.rewriting()
	r.Append(true, a.plugExample(name, p.Kind == plugin.Effect, p.Name, preset))
	a.rewrite("plugin", r)
	return name
}
