package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/plugin"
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

// found is fakeControls with plug-ins to find.
type found struct {
	fakeControls
	looked int
}

func (f *found) Scan() ([]plugin.Info, error) {
	f.looked++
	return []plugin.Info{{Name: "Surge XT", Kind: plugin.Instrument}, {Name: "MVerb", Kind: plugin.Effect}}, nil
}

// A line that names an effect or a plug-in nothing here has is told of, at
// its line, with the nearest name that something has. The plug-ins are
// looked for only for a set that names one.
func TestANameThatNothingHasIsToldOf(t *testing.T) {
	host := &found{}
	c := lfoChecker{s: host, opened: true}
	if n := c.names("// lead through reverb\n// pad plays tone sine\nlead: seq 60 >> sawsynth 0.01 0.1\npad: seq 48 >> sawsynth 0.01 0.1\n"); n != nil || host.looked != 0 {
		t.Errorf("a set that names no plug-in: %v, looked %d times", n, host.looked)
	}
	got := c.names("// lead through revrb\n// lead through mverb\n// pad plays surg xt\n// bus space through MVreb\n// pad to space 0.2\n" +
		"lead: seq 60 >> sawsynth 0.01 0.1\npad: seq 48 >> sawsynth 0.01 0.1\n")
	want := []string{
		"1 lead: revrb: no effect or plug-in here has that name (did you mean reverb?); the sound goes by without it",
		"3 pad: surg xt: no instrument plug-in here has that name (did you mean Surge XT?); Glicol's own sound plays in its place",
		"4 bus space: MVreb: no effect or plug-in here has that name (did you mean MVerb?); the sound goes by without it",
	}
	var said []string
	for _, m := range got {
		said = append(said, strconv.Itoa(m.Line)+" "+m.Text)
	}
	if !slices.Equal(said, want) {
		t.Errorf("told of:\n%s\nwant:\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
}

// Where the plug-ins cannot be looked for (their helper program is not
// beside susynth), a name that may be an installed one's is not said to be
// nothing's; what is all but an effect's name still is told of.
func TestAPlugInThatCannotBeLookedForIsNotSaidToBeMissing(t *testing.T) {
	c := lfoChecker{opened: true}
	code := "// lead plays Surge\n// lead through Dragonfly Hall\n// pad through revrb\n" +
		"lead: seq 60 >> sawsynth 0.01 0.1\npad: seq 48 >> sawsynth 0.01 0.1\n"
	got := c.names(code)
	if len(got) != 1 || got[0].Line != 3 || !strings.Contains(got[0].Text, "did you mean reverb?") {
		t.Errorf("told of: %+v", got)
	}
}

// Of an effect that goes on a bus without the word through, only one that
// Glicol takes there is said to: it refuses ixi_techno and nbpf on a bus too, and its module says what to write instead.
func TestABusIsOfferedOnlyWhatItTakes(t *testing.T) {
	c := lfoChecker{s: &found{}, opened: true}
	got := c.names("// bus a through reverb\n// bus b through ixi_techno\n// bus c through nbpf\n// bus d through lpf\nlead: saw 110\n")
	if len(got) != 4 || !strings.HasPrefix(got[3].Text, "bus d: lpf: lpf is Glicol's own node") || !strings.Contains(got[3].Text, ">> lpf ") || !strings.Contains(got[0].Text, "// bus NAME reverb") {
		t.Fatalf("%+v", got)
	}
	for i, want := range []string{"bus b: ixi_techno: wobble does the same here; the sound goes by without it", "bus c: nbpf: bpf with res does the same here; the sound goes by without it"} {
		if got[1+i].Text != want {
			t.Errorf("%q, want %q", got[1+i].Text, want)
		}
	}
}
