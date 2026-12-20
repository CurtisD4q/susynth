package main

import (
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/plughost"
	"github.com/susynth/susynth-glicol/internal/plugin"
)

// lfoChecker says, for check, the lfo lines that name a control their
// plug-in does not have. Only the plug-in can say what controls it has, so
// the plug-ins such lines name are loaded: once, the first time a set
// checked has an lfo line, and not at all for sets with none.
type lfoChecker struct {
	s      *plughost.Session
	opened bool
}

func (c *lfoChecker) close() {
	if c.s != nil {
		c.s.Close()
	}
}

// notes are the lfo lines of code whose control is not one of its
// plug-in's. A plug-in that is not installed or does not load is passed
// over: the set's other notes say so.
func (c *lfoChecker) notes(code string) []glicol.Mistake {
	lfos := glicol.LFOs(code)
	if len(lfos) == 0 {
		return nil
	}
	if !c.opened {
		c.opened = true
		// no plug-ins here: nothing can be said of their controls
		c.s, _ = plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true, Log: func(string, bool) {}})
	}
	if c.s == nil {
		return nil
	}
	effect := map[string]bool{} // by the plug-in's name lowered: it is an effect
	named := map[string]string{}
	for _, u := range glicol.Plugs(code) {
		if !u.Builtin && !u.SFZ {
			k := strings.ToLower(strings.TrimSpace(u.Name))
			effect[k], named[k] = u.Effect, u.Name
		}
	}
	for _, b := range glicol.Buses(code) {
		if b.Plugin != "" {
			k := strings.ToLower(strings.TrimSpace(b.Plugin))
			effect[k], named[k] = true, b.Plugin
		}
	}
	var out []glicol.Mistake
	for _, l := range lfos {
		k := strings.ToLower(strings.TrimSpace(l.Plug))
		name, ok := named[k]
		if !ok {
			continue // no line plays it: said with the set's hints
		}
		if effect[k] {
			c.s.WantFX(name)
		} else {
			c.s.Want(name)
		}
		if c.s.Status(name) != plugin.Ready {
			continue
		}
		if _, why := live.LFOControl(l.Plug, l.Control, c.s.Params(name)); why != "" {
			out = append(out, glicol.Mistake{Line: l.Line, Text: why})
		}
	}
	return out
}
