package main

import (
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/near"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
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

// open starts what the plug-ins are asked with, once, and reports whether
// they can be asked.
func (c *lfoChecker) open() bool {
	if !c.opened {
		c.opened = true
		if s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true, Log: func(string, bool) {}}); err == nil && s != nil {
			c.s = s
		}
	}
	return c.s != nil
}

// names are the lines of code that name an effect or a plug-in nothing
// here has: the set plays, but without it. The plug-ins of this computer
// are looked for only when a set names one.
func (c *lfoChecker) names(code string) []lang.Mistake {
	type use struct {
		line       int
		what, name string // the part or the bus, and the plug-in it names
		fx         bool
	}
	var uses []use
	set := songOf(code)
	for _, u := range set.Plugs {
		if !u.Builtin && !u.SFZ && u.Slices == nil {
			uses = append(uses, use{u.Line, u.Part, u.Name, u.Effect})
		}
	}
	for _, b := range set.Buses {
		if b.Plugin != "" {
			uses = append(uses, use{b.Line, "bus " + b.Name, b.Plugin, true})
		}
	}
	if len(uses) == 0 {
		return nil
	}
	var found []plugin.Info
	looked := false // whether the plug-ins could be looked for at all
	if c.open() {
		if s, ok := c.s.(interface {
			Scan() ([]plugin.Info, error)
		}); ok {
			var err error
			found, err = s.Scan()
			looked = err == nil
		}
	}
	effects, bus := modules.EffectNames(engine.EffectNames()), plughost.Ask(language, engine.EffectNames())
	var out []lang.Mistake
	for _, u := range uses {
		why := ""
		if looked {
			why = plughost.Unfit(found, u.name, u.fx, effects, bus)
		} else if how := plughost.BusHas(u.name, effects, bus); u.fx && how != "" {
			why = how
		} else if meant := near.To(u.name, plughost.Offered(effects, bus.Takes)); u.fx && meant != "" {
			// it may be a plug-in that is installed: only what is all but
			// an effect's name is told of
			why = "no effect here has that name (did you mean " + meant + "?)"
		}
		if why == "" {
			continue
		}
		then := inWords("; {Lang}'s own sound plays in its place")
		if u.fx {
			then = "; the sound goes by without it"
		}
		out = append(out, lang.Mistake{Line: u.line, Text: u.what + ": " + u.name + ": " + inWords(why) + then})
	}
	return out
}

// notes are the lfo and midi lines of code whose control is not one of
// its plug-in's. A plug-in that is not installed or does not load is
// passed over: the set's other notes say so.
func (c *lfoChecker) notes(code string) []lang.Mistake {
	lfos := songOf(code).LFOs
	var wired []songmodel.MidiMap // the midi lines that move a plug-in's control
	for _, m := range songOf(code).MidiMaps {
		if m.Bad == "" && m.Do == "plugin" {
			wired = append(wired, m)
		}
	}
	if len(lfos)+len(wired) == 0 {
		return nil
	}
	if !c.open() { // no plug-ins here: nothing can be said of their controls
		return nil
	}
	effect := map[string]bool{} // by the plug-in's name lowered: it is an effect
	named := map[string]string{}
	for _, u := range songOf(code).Plugs {
		if !u.Builtin && !u.SFZ {
			k := strings.ToLower(strings.TrimSpace(u.Name))
			effect[k], named[k] = u.Effect, u.Name
		}
	}
	for _, b := range songOf(code).Buses {
		if b.Plugin != "" {
			k := strings.ToLower(strings.TrimSpace(b.Plugin))
			effect[k], named[k] = true, b.Plugin
		}
	}
	var out []lang.Mistake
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
			out = append(out, lang.Mistake{Line: line, Text: why})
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
