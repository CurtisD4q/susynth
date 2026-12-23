package main

import (
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/plughost"
	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// lfoChecker says, for check, the lfo lines and the midi lines (midi cc N
// plugin "PLUG-IN" "CONTROL") that name a control their plug-in does not
// have. Only the plug-in can say what controls it has, so the plug-ins
// such lines name are loaded: once, the first time a set checked has such
// a line, and not at all for sets with none.
type lfoChecker struct {
	s      controlHost
	opened bool
}

// controlHost is what the checker asks of the plug-ins: a plughost
// Session, or a test's stand-in.
type controlHost interface {
	Want(name string)
	WantFX(name string)
	Status(name string) plugin.Status
	Params(name string) []plugin.Param
	Close()
}

func (c *lfoChecker) close() {
	if c.s != nil {
		c.s.Close()
	}
}

// notes are the lfo and midi lines of code whose control is not one of
// its plug-in's. A plug-in that is not installed or does not load is
// passed over: the set's other notes say so.
func (c *lfoChecker) notes(code string) []glicol.Mistake {
	lfos := glicol.LFOs(code)
	var wired []songmodel.MidiMap // the midi lines that move a plug-in's control
	for _, m := range glicol.MidiMaps(code) {
		if m.Bad == "" && m.Do == "plugin" {
			wired = append(wired, m)
		}
	}
	if len(lfos)+len(wired) == 0 {
		return nil
	}
	if !c.opened {
		c.opened = true
		// no plug-ins here: nothing can be said of their controls
		if s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true, Log: func(string, bool) {}}); err == nil && s != nil {
			c.s = s
		}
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
	look := func(kind, plug, control string, line int) {
		k := strings.ToLower(strings.TrimSpace(plug))
		name, ok := named[k]
		if !ok {
			return // no line plays it: said with the set's hints (an lfo) or its aimless midi lines
		}
		if effect[k] {
			c.s.WantFX(name)
		} else {
			c.s.Want(name)
		}
		if c.s.Status(name) != plugin.Ready {
			return
		}
		if _, why := live.PlugControl(kind, plug, control, c.s.Params(name)); why != "" {
			out = append(out, glicol.Mistake{Line: line, Text: why})
		}
	}
	for _, l := range lfos {
		look("lfo", l.Plug, l.Control, l.Line)
	}
	for _, m := range wired {
		look("midi", m.Plug, m.Control, m.Line)
	}
	return out
}
