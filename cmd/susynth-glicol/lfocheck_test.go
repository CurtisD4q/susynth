package main

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// fakeControls is a plug-in host that has one plug-in ready, with the
// controls given; any other is not loaded.
type fakeControls struct {
	name   string
	params []plugin.Param
	wanted []string
}

func (f *fakeControls) Want(name string)   { f.wanted = append(f.wanted, name) }
func (f *fakeControls) WantFX(name string) { f.wanted = append(f.wanted, "fx:"+name) }
func (f *fakeControls) Close()             {}
func (f *fakeControls) Status(name string) plugin.Status {
	if name == f.name {
		return plugin.Ready
	}
	return plugin.Failed
}
func (f *fakeControls) Params(name string) []plugin.Param {
	if name == f.name {
		return f.params
	}
	return nil
}

// A midi line and an lfo line naming a control their plug-in does not
// have are told of, each at its line, in the same words but for its kind;
// a control it has, a plug-in that did not load and one no line plays
// are not.
func TestAControlThePlugInLacksIsToldOf(t *testing.T) {
	host := &fakeControls{name: "Kars", params: []plugin.Param{{Name: "Release", Min: 0, Max: 1}, {Name: "Volume", Min: 0, Max: 1}}}
	c := lfoChecker{s: host, opened: true}
	code := "// lead plays Kars\n// pad plays Dexed\n" +
		"// midi cc 20 plugin \"Kars\" \"Release\"\n// midi cc 21 plugin \"Kars\" \"Cutoff\"\n// midi cc 22 plugin \"Dexed\" \"Cutoff\"\n// midi cc 23 plugin \"Surge XT\" \"Cutoff\"\n" +
		"// lfo \"Kars\" \"Rlease\" sine 4 beats depth 0.3\n" +
		"lead: seq 60 >> sawsynth 0.01 0.1\npad: seq 48 >> sawsynth 0.01 0.1\n"
	got := c.notes(code)
	if len(got) != 2 || got[0].Line != 7 || !strings.HasPrefix(got[0].Text, `lfo: plug-in Kars has no control named "Rlease"`) ||
		got[1].Line != 4 || !strings.HasPrefix(got[1].Text, `midi: plug-in Kars has no control named "Cutoff", so nothing moves`) {
		t.Errorf("told of: %+v", got)
	}
	if strings.Join(host.wanted, ",") != "Kars,Kars,Kars,Dexed" {
		t.Errorf("the plug-ins asked for: %v (Surge XT is played by no line, so not loaded)", host.wanted)
	}
	// a set with neither kind of line loads nothing
	host.wanted = nil
	if n := c.notes("lead: seq 60 >> sawsynth 0.01 0.1\n"); n != nil || host.wanted != nil {
		t.Errorf("a set with no such lines: %v %v", n, host.wanted)
	}
}
