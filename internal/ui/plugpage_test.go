package ui

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/internal/songstate"
)

// fakePlugs is the plug-ins for pictures and key tests: three in the set
// (ready, loading, missing) and a handful installed.
type fakePlugs struct {
	deskHost
	wanted     []string
	restarted  []string
	reloaded   []string
	scans      int
	sets       []string
	presets    []string
	kept       map[string]plughost.Saved
	away       map[string]plughost.Saved // let go, with a saved sound
	feats      []string
	shapes     map[uint32]plugin.Shape
	pages      []plugin.Page
	live       *plughost.Live
	text       func(id uint32, v float64) (string, bool)
	valueOf    func(id uint32, words string) (float64, bool)
	now        map[uint32]float64
	params     map[string][]plugin.Param // more plug-ins' controls, by name
	wave       []float32                 // what a plug-in last gave out
	presetFile string                    // where E.Piano 1's file is, for a test that reads it
}

func (f *fakePlugs) Set(name, param string, v float64, at int) {
	f.sets = append(f.sets, fmt.Sprintf("%s %s=%g", name, param, v))
}
func (f *fakePlugs) WantFX(name string)         { f.Want(name) }
func (f *fakePlugs) Preset(name, preset string) { f.presets = append(f.presets, name+" "+preset) }
func (f *fakePlugs) Presets(name string) ([]plugin.Preset, bool) {
	if name != "Dexed" {
		return nil, true
	}
	loc := "/home/me/presets/Keys/E.Piano 1.syx"
	if f.presetFile != "" {
		loc = f.presetFile
	}
	return []plugin.Preset{{Name: "Bright Pad", Internal: true}, {Name: "E.Piano 1", Location: loc}}, true
}
func (f *fakePlugs) Save() map[string]plughost.Saved {
	return map[string]plughost.Saved{"Dexed": {ID: "dexed", Format: "clap", State: []byte("its sound")}}
}
func (f *fakePlugs) Keep(saved map[string]plughost.Saved) { f.kept = saved }
func (f *fakePlugs) Kept(saved map[string]plughost.Saved) { f.kept = saved }
func (f *fakePlugs) Away() map[string]plughost.Saved      { return maps.Clone(f.away) }

func (f *fakePlugs) Want(name string) { f.wanted = append(f.wanted, name) }
func (f *fakePlugs) Plugs() []plughost.PlugView {
	return []plughost.PlugView{
		{Name: "Dexed", Info: plugin.Info{Name: "Dexed", Format: "clap"}, State: "ready", Blocks: 48211, Late: 0},
		{Name: "sfizz", Info: plugin.Info{Name: "sfizz", Format: "vst3"}, State: "ready", Preset: "/home/me/sounds/piano.vstpreset", Blocks: 48211, Late: 3, Crashes: 1},
		{Name: "Surge XT", State: "loading"},
		{Name: "Vital", State: "stand-in", Why: "it is not installed (susynth plugins lists the ones that are)"},
	}
}
func (f *fakePlugs) Found() []plugin.Info {
	return []plugin.Info{
		{Name: "Dexed", Format: "clap", Vendor: "Digital Suburban", Kind: plugin.Instrument, Path: "/home/me/.clap/Dexed.clap"},
		{Name: "Odin2", Format: "clap", Vendor: "TheWaveWarden", Kind: plugin.Instrument, Path: "/home/me/.clap/Odin2.clap"},
		{Name: "Some Reverb", Format: "clap", Vendor: "Nobody", Kind: plugin.Effect, Path: "/home/me/.clap/Reverb.clap"},
		{Name: "sfizz", Format: "vst3", Vendor: "SFZTools", Kind: plugin.Instrument, Path: "/home/me/.vst3/sfizz.vst3"},
		{Name: "Surge XT", Format: "clap", Vendor: "Surge Synth Team", Kind: plugin.Instrument, Path: "/usr/lib/clap/Surge XT.clap"},
	}
}
func (f *fakePlugs) Scan() ([]plugin.Info, error) { f.scans++; return f.Found(), nil }
func (f *fakePlugs) Params(name string) []plugin.Param {
	if ps, ok := f.params[name]; ok {
		return ps
	}
	if name != "Dexed" {
		return nil
	}
	return []plugin.Param{
		{ID: 1, Name: "Cutoff", Min: 0, Max: 1, Default: 1},
		{ID: 2, Name: "Resonance", Min: 0, Max: 1, Default: 0},
		{ID: 3, Name: "Algorithm", Min: 0, Max: 31, Default: 0},
		{ID: 4, Name: "Lfo Rate", Min: 0, Max: 99, Default: 35},
	}
}
func (f *fakePlugs) Values(name string) map[uint32]float64 {
	if name == "Dexed" {
		return map[uint32]float64{1: 0.4}
	}
	return nil
}
func (f *fakePlugs) Err(name string) error {
	if name == "Vital" {
		return errors.New("it is not installed")
	}
	return nil
}
func (f *fakePlugs) Restart(name string) { f.restarted = append(f.restarted, name) }
func (f *fakePlugs) ReloadPreset(name string) bool {
	f.reloaded = append(f.reloaded, name)
	return name == "sfizz"
}
func (f *fakePlugs) Close() {}
func (f *fakePlugs) Describe(name string) (plugin.Desc, bool) {
	return plugin.Desc{Features: f.feats, Shapes: f.shapes, Pages: f.pages}, true
}
func (f *fakePlugs) Now(name string) map[uint32]float64 { return f.now }
func (f *fakePlugs) Live(name string) (plughost.Live, bool) {
	if f.live == nil {
		return plughost.Live{}, false
	}
	return *f.live, true
}
func (f *fakePlugs) Wave(name string) []float32 { return f.wave }
func (f *fakePlugs) ValueOf(name string, id uint32, words string) (float64, bool) {
	if f.valueOf != nil {
		return f.valueOf(id, words)
	}
	return 0, false
}
func (f *fakePlugs) Text(name string, id uint32, v float64) (string, bool) {
	if f.text != nil {
		return f.text(id, v)
	}
	return "", false
}

func plugApp(t *testing.T) (*App, *fakePlugs) {
	t.Helper()
	a := layoutApp(t, "default", pagePlugins)
	busyDesk(a)
	f := &fakePlugs{}
	a.plugs = f
	a.eng.SetPlugins(f)
	return a, f
}

// The Plug-ins page lists what the set plays and how each is doing, and
// what is installed; its keys act on the plug-in under the cursor.
func TestPluginsPage(t *testing.T) {
	a, f := plugApp(t)
	text := strings.Join(a.drawText(140, 40), "\n")
	// in plain words: no formats, block counts or folders in the tables
	for _, want := range []string{"In this set", "Installed", "Dexed", "Instrument", "piano.vstpreset", "crashed once", "gaps 3 times",
		"couldn't load: Glicol's own sound plays instead", "loading", "keys", "Surge Synth Team"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page should show %q\n%s", want, text)
		}
	}
	// effects are listed too, marked as such: with_plugin_fx uses them
	for _, gone := range []string{"48211", "/home/me/.vst3", "Late", "Crashes"} {
		if strings.Contains(text, gone) {
			t.Errorf("the page should no longer show %q\n%s", gone, text)
		}
	}
	if !strings.Contains(text, "Some Reverb") || !strings.Contains(text, "Effect") {
		t.Errorf("an effect should be listed, as an effect\n%s", text)
	}
	if !a.plugIsEffect("Some Reverb") || a.plugIsEffect("Dexed") {
		t.Error("which is an effect and which an instrument")
	}
	// the set's list: x restarts, l reloads a preset
	a.ps.table, a.ps.sel = "plugset", 1
	a.plugKey(rk('x'))
	a.plugKey(rk('l'))
	if strings.Join(f.restarted, ",") != "sfizz" || strings.Join(f.reloaded, ",") != "sfizz" {
		t.Errorf("restarted %v, reloaded %v", f.restarted, f.reloaded)
	}
	a.plugKey(rk('r'))
	// the installed list: i puts it in the set, and takes you to it
	a.ps.table, a.ps.sel = "pluginst", 1
	a.plugKey(rk('x'))
	if len(f.restarted) != 1 {
		t.Error("x is only for a plug-in the set is playing")
	}
	a.plugKey(rk('i'))
	if !strings.Contains(a.ed.Text(), "// odin2 plays Odin2\nodin2: seq") || a.page != pagePlay {
		t.Errorf("i should put a chain that plays it in the set and show it: page %v\n%s", a.page, a.ed.Text())
	}
}

// A plug-in's controls: listed with their ranges and what the set has set,
// searched, and put into the set as a // set comment.
func TestPluginControls(t *testing.T) {
	a, f := plugApp(t)
	a.openPlug(nil, "Dexed")
	text := strings.Join(a.drawText(140, 40), "\n")
	for _, want := range []string{"Dexed · FM synth", "Cutoff", "Algorithm", "0.4", "Lfo Rate", "━━━━━━━━●·"} {
		if !strings.Contains(text, want) {
			t.Errorf("the controls should show %q\n%s", want, text)
		}
	}
	if len(f.wanted) == 0 || f.wanted[0] != "Dexed" {
		t.Error("opening a plug-in's controls should load it")
	}
	a.finishPrompt("plugfind", "reso")
	if cs := plugNames(a); len(cs) != 1 || cs[0] != "Resonance" {
		t.Fatalf("searching for reso: %v", cs)
	}
	a.finishPrompt("plugfind", "")
	onControl(t, a, "Cutoff") // which the set has at 0.4
	a.plugKey(rk('i'))
	if !strings.Contains(a.ed.Text(), `// set "Dexed" "Cutoff" 0.4`) {
		t.Errorf("i should insert the control at its present value:\n%s", a.ed.Text())
	}
	// + moves a control now; the sound is then kept with the set
	a.gotoPage(pagePlugins)
	a.openPlug(nil, "Dexed")
	onControl(t, a, "Cutoff")
	a.plugKey(rk('+'))
	if len(f.sets) != 1 || !strings.HasPrefix(f.sets[0], "Dexed Cutoff=0.42") || !a.dirty {
		t.Errorf("+ should move the control a step: %v", f.sets)
	}
	// s shows the presets; p tries one, i puts it in the set
	a.plugKey(rk('s'))
	text = strings.Join(a.drawText(140, 40), "\n")
	for _, want := range []string{"Presets of Dexed", "Bright Pad", "in the plug-in", "E.Piano 1", "Keys"} {
		if !strings.Contains(text, want) {
			t.Errorf("the presets should show %q\n%s", want, text)
		}
	}
	a.ps.sel = 1
	a.plugKey(rk('p'))
	if len(f.presets) != 1 || f.presets[0] != "Dexed E.Piano 1" {
		t.Errorf("p should load the preset: %v", f.presets)
	}
	a.plugKey(rk('i'))
	if !strings.Contains(a.ed.Text(), "// dexed plays Dexed preset E.Piano 1\ndexed: seq") {
		t.Errorf("i should put the preset in the set:\n%s", a.ed.Text())
	}
	// saving the set keeps the plug-ins' sounds beside it; opening it gives them back
	a.saveSet("kept")
	if saved, _, err := songstate.Plugins(a.setFile); err != nil || string(saved["Dexed"].State) != "its sound" {
		t.Errorf("saved beside %s: %v %v", a.setFile, saved, err)
	}
	f.kept = nil
	a.loadSet("kept")
	if string(f.kept["Dexed"].State) != "its sound" {
		t.Errorf("opening the set should give the sounds back: %v", f.kept)
	}
	a.gotoPage(pagePlugins)
	a.openPlug(nil, "Vital")
	if text := strings.Join(a.drawText(140, 40), "\n"); !strings.Contains(text, "would not load") {
		t.Errorf("a plug-in that will not load should say so:\n%s", text)
	}
	a.plugKey(key{kind: kEsc})
	if a.ps.plug != "" {
		t.Error("Esc should go back to the lists")
	}
}

func TestPluginsPageWithoutPlugins(t *testing.T) {
	a := layoutApp(t, "default", pagePlugins)
	a.plugWhy = "susynth-plughost is not installed beside susynth"
	text := strings.Join(a.drawText(110, 32), "\n")
	if !strings.Contains(text, "Plug-ins cannot run here: susynth-plughost is not installed") || !strings.Contains(text, "Glicol's own sound stands in") {
		t.Errorf("%s", text)
	}
	a.plugKey(rk('r')) // and no key does harm
}

func TestPlugCountAndLaneLabels(t *testing.T) {
	found := []plugin.Info{{Kind: plugin.Instrument}, {Kind: plugin.Effect}, {Kind: plugin.Effect}}
	if got := plugCount(found); got != "1 instrument and 2 effects" {
		t.Errorf("plugCount: %q", got)
	}
	if got := plugCount(found[:1]); got != "1 instrument" {
		t.Errorf("plugCount with no effects: %q", got)
	}
	got := laneLabels([]string{"@sp.808bd", "@sp.808sd", "@sp.snare1", "@sp.snare2", "tom:4"})
	if strings.Join(got, " ") != "bd sd snar sna2 tom2" {
		t.Errorf("lane labels: %v", got)
	}
}

func (f *fakePlugs) Status(name string) plugin.Status {
	if _, ok := f.params[name]; ok {
		return plugin.Ready
	}
	return f.deskHost.Status(name)
}
