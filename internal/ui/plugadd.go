package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/plugin"
)

// Enter on an installed plug-in adds it to the music: it asks which chain
// should play it, and writes the comment that says so (glicol.Plugs) on the
// line above that chain. An instrument plays the chain's notes, in place of
// one it played before; an effect is one more the chain's sound goes
// through. Or it starts a chain of its own. The Play page then has the
// cursor on that chain, so ^E runs it.

const newLoopChoice = "a new chain of its own"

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
	choices = append(choices, newLoopChoice)
	what := "plays it"
	if p.Kind == plugin.Effect {
		what = "goes through it"
	}
	got := newLoopChoice
	if a.ctx != nil && len(choices) > 1 {
		var ok bool
		got, ok = a.ctx.Choose("Which chain "+what+"?", choices, p.Name+": a comment above the chain says so, and ^E on Play runs it")
		if !ok {
			return
		}
	}
	var chain string
	if got == newLoopChoice {
		chain = a.newPlugLoop(p, "")
	} else {
		chain = got
		if !a.putInLoop(chain, p, "") {
			a.say("could not find the chain "+chain+" in the code", true)
			return
		}
	}
	a.gotoLoop(chain)
	a.say(fmt.Sprintf("%s is on %s — ^E runs it", p.Name, chain), false)
	a.gotoPage(pagePlay)
}

// putInLoop writes the comment that has chain play plug-in p (with a
// preset, when given) above the chain's first line. An instrument's takes
// the place of the one the chain played before; an effect's is added
// after the chain's others, unless it is there already.
func (a *App) putInLoop(chain string, p plugin.Info, preset string) bool {
	r := a.rewriting()
	set := r.Set()
	if !set.Hears(chain) {
		return false
	}
	effect := p.Kind == plugin.Effect
	line := glicol.PlugLine(chain, p.Name, effect, preset)
	above := set.ChainComments(chain)
	for _, u := range set.Plugs {
		if u.Chain != chain || !slices.Contains(above, u.Line) {
			continue
		}
		switch {
		case !effect && !u.Effect: // the instrument before
			r.SetLine(u.Line, line)
			a.rewrite("plugin", r)
			return true
		case effect && u.Effect && strings.EqualFold(u.Name, p.Name):
			if preset != "" {
				r.SetLine(u.Line, line)
				a.rewrite("plugin", r)
			}
			return true
		}
	}
	r.AboveChain(chain, line)
	a.rewrite("plugin", r)
	return true
}

// newPlugLoop adds a chain of its own for plug-in p at the end of the set,
// and is its name: notes for an instrument, a drum for an effect to hear.
func (a *App) newPlugLoop(p plugin.Info, preset string) string {
	name := a.plugChainName(p.Name)
	r := a.rewriting()
	r.Append(true, plugExample(name, p.Kind == plugin.Effect, p.Name, preset))
	a.rewrite("plugin", r)
	return name
}

// plugExample is a chain called name that plays plug-in plug, or goes
// through it: what i and Enter write.
func plugExample(name string, effect bool, plug, preset string) string {
	line := glicol.PlugLine(name, plug, effect, preset)
	if effect {
		return line + "\n" + name + ": seq 60 _ _ 60 _ _ 60 _ >> sn 0.1 >> mul 0.5"
	}
	return line + "\n" + name + ": seq 52 _ 55 _ 59 _ 55 _ >> sawsynth 0.01 0.4 >> mul 0.2"
}
