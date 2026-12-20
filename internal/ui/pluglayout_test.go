package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

func params(names ...string) []plugin.Param {
	var ps []plugin.Param
	for i, n := range names {
		name, group, _ := strings.Cut(n, "|")
		ps = append(ps, plugin.Param{ID: uint32(i + 1), Name: name, Group: group, Max: 1})
	}
	return ps
}

func noFav(string) bool { return false }

// outline is a layout in words: its Play pages, then its groups.
func outline(m *plugModel) string {
	var b strings.Builder
	for _, p := range m.pages {
		var ns []string
		for _, i := range p.ctls {
			ns = append(ns, m.params[i].Name)
		}
		fmt.Fprintf(&b, "play %s: %s\n", p.name, strings.Join(ns, ", "))
	}
	for _, g := range m.groups {
		if g.grid() {
			fmt.Fprintf(&b, "grid %s: %s × %s\n", g.name, strings.Join(g.cols, " "), strings.Join(g.rows, ", "))
			continue
		}
		var ns []string
		for _, i := range g.ctls {
			ns = append(ns, m.params[i].Name)
		}
		fmt.Fprintf(&b, "list %s: %s\n", g.name, strings.Join(ns, ", "))
	}
	return b.String()
}

func TestClassify(t *testing.T) {
	for _, c := range []struct {
		name       string
		instrument bool
		feats      []string
		params     []plugin.Param
		want       string
	}{
		{"Dexed", true, []string{"instrument", "FM", "DX7"}, nil, "FM synth"},
		{"Some Operator Synth", true, []string{"instrument"}, params("Algorithm", "OP1 Level", "OP2 Level", "OP3 Level", "OP4 Level"), "FM synth"},
		{"Odin2", true, []string{"instrument", "virtual analog"}, nil, "synth"},
		{"sfizz", true, []string{"Instrument", "Synth"}, nil, "sampler"}, // by its name: it calls itself a synth
		{"A Sampler", true, []string{"Instrument", "Sampler"}, nil, "sampler"},
		{"Dragonfly Hall Reverb", false, []string{"audio-effect", "reverb", "stereo"}, nil, "reverb"},
		{"Compressor Stereo", false, []string{"audio-effect", "compressor"}, nil, "dynamics"},
		{"Gate Stereo", false, []string{"audio-effect", "stereo"}, nil, "gate"},             // by its name
		{"Expander Mono", false, []string{"audio-effect", "mono"}, nil, "expander"},         // by its name
		{"ZaMaximX2", false, []string{"audio-effect", "limiter", "stereo"}, nil, "limiter"}, // by what it says
		{"Clipper Stereo", false, []string{"audio-effect", "mastering"}, nil, "distortion"}, // by its name
		{"Parametric Equalizer x8", false, []string{"audio-effect", "equalizer"}, nil, "EQ"},
		{"A VST3 EQ", false, []string{"Fx", "EQ"}, nil, "EQ"},
		{"Thing", false, nil, params("A", "B"), "utility"},
		{"Thing", false, nil, params("A", "B", "C", "D", "E", "F", "G", "H", "I"), "plug-in"},
		{"Thing", true, nil, nil, "synth"},
	} {
		if got := classify(c.name, c.instrument, c.feats, c.params); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.name, c.feats, got, c.want)
		}
	}
}

// many is n more controls, so a plug-in is past the size of one list.
func many(n int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, fmt.Sprintf("Thing%c", 'A'+i))
	}
	return out
}

// The plug-in's own groups are used when it has them: numbered groups
// become a grid, and controls it left out are grouped by name.
func TestGroupsFromThePlugIn(t *testing.T) {
	names := []string{"Algorithm", "Feedback", "Cutoff", "Output", "Lfo Rate", "Lfo Delay", "Lfo Waveform", "Pitch Eg Rate 1", "Pitch Eg Rate 2", "Pitch Eg Level 1", "Pitch Eg Level 2"}
	for op := 1; op <= 3; op++ {
		for _, c := range []string{"Eg Rate1", "Eg Level1", "Output Level", "Detune", "Mode", "Frequency Coarse", "Frequency Fine"} {
			names = append(names, fmt.Sprintf("OP%d %s|Op%d", op, c, op))
		}
		names = append(names, fmt.Sprintf("Op%d switch|Op%d", op, op))
	}
	m := buildModel("Dexed", true, params(names...), plugin.Desc{Features: []string{"instrument", "FM"}}, noFav, plugOverride{})
	// Dexed's strip is tuned by hand: its LFO's rate is on it
	want := `play Play: Algorithm, Feedback, Cutoff, Lfo Rate, Output
list Lfo: Lfo Rate, Lfo Delay, Lfo Waveform
grid Pitch Eg 1–2: 1 2 × Rate, Level
grid Op 1–3: Op1 Op2 Op3 × Eg Rate1, Eg Level1, Output Level, Detune, Mode, Frequency Coarse, Frequency Fine, switch
list More: Algorithm, Feedback, Cutoff, Output
`
	if got := outline(m); got != want || m.src != "groups from the plug-in" || m.kind != "FM synth" {
		t.Errorf("%s · %s\n%s\nwant\n%s", m.kind, m.src, got, want)
	}
}

// With no groups from the plug-in, names make them: numbered parts are a
// grid, three or more with the same first word a list, the rest More; and
// controls that only change the plug-in's own display are kept apart.
func TestGroupsFromNames(t *testing.T) {
	names := []string{"Osc1 Octave", "Osc1 Volume", "Osc2 Octave", "Osc2 Volume", "Osc3 Octave", "Osc3 Volume", "Osc3 Chipnoise",
		"Filter1 Frequency", "Filter1 Resonance", "Filter2 Frequency", "Filter2 Resonance",
		"AmpEnv Attack", "AmpEnv Decay", "AmpEnv Sustain", "AmpEnv Release", "Delay Time", "Delay Feedback", "Delay On",
		"Glide", "Master", "Macro 1", "Macro 2", "Input level visibility Left", "Clear graph analysis"}
	m := buildModel("Odin2", true, params(names...), plugin.Desc{Features: []string{"instrument", "virtual analog"}}, noFav, plugOverride{})
	want := `play Play: Filter1 Frequency, Filter1 Resonance, AmpEnv Attack, AmpEnv Decay, AmpEnv Sustain, AmpEnv Release, Glide, Master
grid Osc 1–3: Osc1 Osc2 Osc3 × Octave, Volume, Chipnoise
grid Filter 1–2: Filter1 Filter2 × Frequency, Resonance
list AmpEnv: AmpEnv Attack, AmpEnv Decay, AmpEnv Sustain, AmpEnv Release
list Delay: Delay Time, Delay Feedback, Delay On
list More: Glide, Master, Macro 1, Macro 2
list Screen only: Input level visibility Left, Clear graph analysis
`
	if got := outline(m); got != want || m.src != "groups from names" {
		t.Errorf("%s\n%s\nwant\n%s", m.src, got, want)
	}
	// numbered last, as an equaliser's bands are
	var eq []string
	for b := 0; b < 4; b++ {
		eq = append(eq, fmt.Sprintf("Frequency %d", b), fmt.Sprintf("Gain %d", b), fmt.Sprintf("Filter type %d", b))
	}
	eq = append(eq, many(12)...)
	m = buildModel("Parametric Equalizer", false, params(eq...), plugin.Desc{Features: []string{"equalizer"}}, noFav, plugOverride{})
	if got := outline(m); !strings.Contains(got, "grid Bands 0–3: 0 1 2 3 × Frequency, Gain, Filter type\n") {
		t.Errorf("an EQ's bands:\n%s", got)
	}
}

// A plug-in with few controls has no groups: the Play strip, then the
// rest in one list. A plug-in's own pages lead the Play strip; the
// person's choices change it.
func TestSmallPlugInsAndThePlayStrip(t *testing.T) {
	rev := params("Dry Level", "Early Level", "Late Level", "Size", "Width", "Predelay", "Decay", "Diffuse", "Low Cut", "High Cut", "Spin", "Wander")
	m := buildModel("Dragonfly Hall Reverb", false, rev, plugin.Desc{Features: []string{"reverb"}}, noFav, plugOverride{})
	want := `play Play: Dry Level, Late Level, Size, Decay, Predelay, High Cut, Width, Early Level
list : Diffuse, Low Cut, Spin, Wander
`
	if got := outline(m); got != want || !m.flat {
		t.Errorf("%s\nwant\n%s", got, want)
	}
	// favourites first, then the person's own, and what they took out stays out
	m = buildModel("Dragonfly Hall Reverb", false, rev, plugin.Desc{Features: []string{"reverb"}},
		func(n string) bool { return n == "Spin" }, plugOverride{Play: []string{"Wander"}, Unplay: []string{"Size", "Width"}})
	if got := outline(m); !strings.HasPrefix(got, "play Play: Spin, Wander, Dry Level, Late Level, Decay, Predelay, High Cut, Early Level\n") {
		t.Errorf("the person's Play strip:\n%s", got)
	}
	// what the person says it is, it is
	if m = buildModel("Dragonfly Hall Reverb", false, rev, plugin.Desc{}, noFav, plugOverride{Kind: "delay"}); m.kind != "delay" {
		t.Errorf("kind %q", m.kind)
	}
	// a gain: every control is in the strip
	m = buildModel("Gain", false, params("Gain", "Pan", "Invert"), plugin.Desc{}, noFav, plugOverride{})
	if got := outline(m); got != "play Play: Gain, Pan, Invert\n" {
		t.Errorf("a tiny plug-in:\n%s", got)
	}
	// the plug-in's own pages: no guesses are added to them
	big := params(append([]string{"Cutoff", "Resonance", "M1", "M2"}, many(22)...)...)
	m = buildModel("Surge XT", true, big, plugin.Desc{Pages: []plugin.Page{{Section: "Global", Name: "Macros", Params: []uint32{3, 4}}}}, noFav, plugOverride{})
	if got := outline(m); !strings.HasPrefix(got, "play Macros: M1, M2\n") || m.src != "pages from the plug-in" {
		t.Errorf("%s:\n%s", m.src, got)
	}
}

// bigPlug is a plug-in with a strip, a grid and a list, and controls of
// every shape.
func bigPlug(t *testing.T) (*App, *fakePlugs) {
	a, f := plugApp(t)
	names := []string{"Cutoff", "Resonance", "Mode", "Sync", "Level", "Phase"}
	for o := 1; o <= 10; o++ {
		names = append(names, fmt.Sprintf("Osc%d Wave", o), fmt.Sprintf("Osc%d Volume", o), fmt.Sprintf("Osc%d On", o))
	}
	names = append(names, "Env Attack", "Env Decay", "Env Release")
	ps := params(names...)
	f.params = map[string][]plugin.Param{"Big": ps}
	f.shapes = map[uint32]plugin.Shape{
		3: {Kind: plugin.Options, Options: []plugin.Option{{Value: 0, Label: "LP"}, {Value: 0.5, Label: "BP"}, {Value: 1, Label: "HP"}}},
		4: {Kind: plugin.Toggle, Options: []plugin.Option{{Value: 0, Label: "Off"}, {Value: 1, Label: "On"}}},
		5: {Kind: plugin.Steps, N: 99},
	}
	ps[5].Flags = plugin.FlagPeriodic
	f.pages = []plugin.Page{{Name: "Main", Params: []uint32{1, 2, 3, 4, 5, 6}}, {Name: "Second", Params: []uint32{2}}}
	f.text = func(id uint32, v float64) (string, bool) {
		if id == 1 {
			return fmt.Sprintf("%.0f Hz", 20+v*1000), true
		}
		return "", false
	}
	a.openPlug(nil, "Big")
	return a, f
}

func lastSet(f *fakePlugs) string {
	if len(f.sets) == 0 {
		return ""
	}
	return f.sets[len(f.sets)-1]
}

// Each control moves as what it is: a list to its next value, a switch
// over, a stepped control one step, one that wraps round past its end.
func TestControlsMoveByTheirShape(t *testing.T) {
	a, f := bigPlug(t)
	text := strings.Join(a.drawText(120, 40), "\n")
	for _, want := range []string{"Big · synth · pages from the plug-in", "PLAY  ‹ Main ›  1 of 2", "[LP]", "[ ]", "20 Hz", "▸ Osc 1–10 (30)", "▸ Env (3)", "▸ More (6)"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page should show %q\n%s", want, text)
		}
	}
	for _, c := range []struct {
		on   string
		k    key
		want string
	}{
		{"Mode", key{kind: kRight}, "Big Mode=0.5"},
		{"Mode", key{kind: kLeft}, "Big Mode=0"}, // the fake keeps no values: from LP again, and it stops there
		{"Sync", key{kind: kRight}, "Big Sync=1"},
		{"Level", key{kind: kRight}, "Big Level=0.0101010101"},
		{"Level", key{kind: kRight, shift: true}, "Big Level=0.09090909091"},
		{"Phase", key{kind: kLeft}, "Big Phase=0.98"},
		{"Resonance", key{kind: kRight}, "Big Resonance=0.02"},
	} {
		onControl(t, a, c.on)
		a.plugKey(c.k)
		if got := lastSet(f); got != c.want {
			t.Errorf("%s: %q, want %q", c.on, got, c.want)
		}
	}
	// Enter on a switch flips it; on a list, with nowhere to show the list, takes the next
	onControl(t, a, "Sync")
	a.plugKey(key{kind: kEnter})
	onControl(t, a, "Mode")
	a.plugKey(key{kind: kEnter})
	if got := strings.Join(f.sets[len(f.sets)-2:], " "); got != "Big Sync=1 Big Mode=0.5" || a.prompt != nil {
		t.Errorf("Enter on a switch and a list: %s", got)
	}
}

// Groups fold and open; a grid's cells are reached with ↑↓ and [ ]; Tab
// goes round the Play strip's pages, and from group to group.
func TestGroupsGridsAndPages(t *testing.T) {
	a, f := bigPlug(t)
	a.drawText(120, 40)
	if got := plugNames(a); len(got) != 6 {
		t.Fatalf("groups start folded: %v", got)
	}
	a.plugKey(key{kind: kTab}) // in the strip: its next page
	if got := plugNames(a); len(got) != 1 || got[0] != "Resonance" {
		t.Fatalf("Tab in the strip shows its next page: %v", got)
	}
	a.plugKey(key{kind: kTab, shift: true})
	a.plugKey(key{kind: kEnd})
	a.plugKey(key{kind: kTab, shift: true}) // from the last group back, a group at a time, to the grid
	a.plugKey(key{kind: kTab, shift: true})
	a.plugKey(key{kind: kEnter})
	text := strings.Join(a.drawText(120, 40), "\n")
	if !strings.Contains(text, "▾ Osc 1–10 (30)") || !strings.Contains(text, "Osc1") || !strings.Contains(text, "Volume") {
		t.Fatalf("Enter opens the grid:\n%s", text)
	}
	a.plugKey(key{kind: kDown}) // Wave
	a.plugKey(key{kind: kDown}) // Volume
	a.plugKey(rk(']'))
	a.plugKey(rk(']'))
	a.plugKey(key{kind: kRight})
	if got := lastSet(f); got != "Big Osc3 Volume=0.02" {
		t.Errorf("↓↓ ]] → in the grid: %q", got)
	}
	// a narrow pane shows the columns that fit, and follows the cursor
	for i := 0; i < 7; i++ {
		a.plugKey(rk(']'))
	}
	a.withSidePanel(46, 20, func(txt string) {
		if !strings.Contains(txt, "Osc10") || strings.Contains(txt, "Osc1 ") {
			t.Errorf("the pane follows the cursor to the last column:\n%s", txt)
		}
	})
	a.plugKey(rk('z'))
	if got := plugNames(a); len(got) != 6 {
		t.Errorf("z folds every group: %v", got)
	}
	a.plugKey(rk('Z'))
	if got := plugNames(a); len(got) != 6+30+3+6 {
		t.Errorf("Z opens them all: %d controls", len(got))
	}
}

// withSidePanel draws the open plug-in's panel at a size, as a pane would.
func (a *App) withSidePanel(w, h int, see func(string)) {
	f := newFrame(w, h+1, a.th.Base)
	a.drawPlugPanel(f, 1, w, h, true)
	var b strings.Builder
	for y := 1; y <= h; y++ {
		for x := 0; x < w; x++ {
			c, _ := f.at(x, y)
			b.WriteRune(c.r)
		}
		b.WriteByte('\n')
	}
	see(b.String())
}

// h puts a control in the Play strip and takes it out; t says what kind
// of plug-in it is. Both are kept for the plug-in, whatever the set.
func TestPlayStripAndKindAreThePersons(t *testing.T) {
	a, _ := bigPlug(t)
	onControl(t, a, "Env Decay")
	a.plugKey(rk('h'))
	m := a.plugModel("Big")
	if m.pages[0].name != "Play" || m.params[m.pages[0].ctls[0]].Name != "Env Decay" || len(m.pages) != 3 {
		t.Fatalf("h makes a Play page of the person's own, before the plug-in's: %s", outline(m))
	}
	onControl(t, a, "Env Decay")
	a.plugKey(rk('h'))
	if m = a.plugModel("Big"); len(m.pages) != 2 {
		t.Errorf("h again takes it out: %s", outline(m))
	}
	a.plugKey(rk('t')) // nowhere to show the list: the next kind
	if m = a.plugModel("Big"); m.kind != "reverb" {
		t.Errorf("t: %q, the kind after synth", m.kind)
	}
	b := &App{}
	if o := b.plugOverrides()["Big"]; o.Kind != "reverb" {
		t.Errorf("kept for next time: %+v", o)
	}
}

// A plug-in whose every control fits is just the list, with no heading.
func TestTinyPlugInIsJustAList(t *testing.T) {
	a, f := plugApp(t)
	f.params = map[string][]plugin.Param{"Gain": params("Gain", "Pan", "Invert")}
	a.openPlug(nil, "Gain")
	text := strings.Join(a.drawText(110, 32), "\n")
	if strings.Contains(text, "PLAY") || !strings.Contains(text, " · 3 controls") {
		t.Errorf("no Play heading over three controls:\n%s", text)
	}
	if got := strings.Join(plugNames(a), ","); got != "Gain,Pan,Invert" {
		t.Errorf("in the plug-in's order: %s", got)
	}
}

// A value is typed in the plug-in's own terms: Hz where it shows Hz.
func TestTypedValuesAreInThePlugInsUnits(t *testing.T) {
	a, f := bigPlug(t)
	f.valueOf = func(id uint32, words string) (float64, bool) {
		if id == 1 && words == "520" {
			return 0.5, true
		}
		return 0, false
	}
	onControl(t, a, "Cutoff") // shown in Hz, from 20 to 1020
	a.drawText(120, 40)       // its words are asked for as it is drawn
	if label, now := a.askWords("Big", plugParam(t, a, "Cutoff")); label != "Cutoff (20 Hz to 1020 Hz): " || now != "20" {
		t.Errorf("asked as %q, starting from %q", label, now)
	}
	a.setTyped("Big", plugParam(t, a, "Cutoff"), "520")
	if got := lastSet(f); got != "Big Cutoff=0.5" {
		t.Errorf("520 Hz: %q", got)
	}
	n := len(f.sets)
	a.setTyped("Big", plugParam(t, a, "Cutoff"), "0.7") // not a value in Hz it has: not taken as 0.7 of the way
	if len(f.sets) != n || a.log[len(a.log)-1].Kind != "err" {
		t.Errorf("0.7 where it shows Hz: %v", f.sets[n:])
	}
	a.setTyped("Big", plugParam(t, a, "Cutoff"), "25%")
	if got := lastSet(f); got != "Big Cutoff=0.25" {
		t.Errorf("25%%: %q", got)
	}
}

// A small plug-in with a page of its own lists each control once; and
// Shift+Tab, a key of these controls, types nothing in the editor.
func TestSmallPlugInWithAPageAndShiftTab(t *testing.T) {
	a, f := plugApp(t)
	f.params = map[string][]plugin.Param{"Small": params("Gain", "Pan", "Width", "Mix")}
	f.pages = []plugin.Page{{Name: "Main", Params: []uint32{1, 2}}}
	a.openPlug(nil, "Small")
	a.drawText(110, 32)
	if got := strings.Join(plugNames(a), ","); got != "Gain,Pan,Width,Mix" {
		t.Errorf("each control once: %s", got)
	}
	b := chooseApp(t)
	before := b.ed.Text()
	b.handleKey(key{kind: kTab, shift: true})
	if b.ed.Text() != before {
		t.Error("Shift+Tab typed into the editor")
	}
	b.handleKey(key{kind: kTab})
	if b.ed.Text() == before {
		t.Error("Tab still indents")
	}
}

// Plug-ins tuned by hand: their Play strips, and their values in words
// where they give none, on the scales found on the plug-ins themselves.
func TestTunedByHand(t *testing.T) {
	words := func(m *plugModel, name string, v float64) string {
		for _, p := range m.params {
			if p.Name == name {
				w, _ := m.tune.words("", p, v)
				return w
			}
		}
		return "no such control"
	}
	unit := func(names ...string) []plugin.Param {
		ps := params(names...)
		for i := range ps {
			ps[i].Min, ps[i].Max = 0, 1
		}
		return ps
	}
	lsp := unit("Attack threshold", "Attack time", "Release time", "Ratio", "Low-pass filter frequency", "Makeup gain")
	lsp[0].Min, lsp[0].Max = -60, 0
	m := buildModelBy("Compressor Mono", "LSP CLAP in.lsp-plug.compressor_mono", false, lsp, plugin.Desc{Features: []string{"compressor"}}, noFav, plugOverride{})
	if m.tune == nil || !strings.Contains(m.header("Compressor Mono"), "tuned by hand") {
		t.Fatal("LSP's compressor is tuned by hand, and says so")
	}
	for _, c := range []struct {
		name string
		v    float64
		want string
	}{{"Attack time", 0.72607, "20 ms"}, {"Release time", 0.779328, "100 ms"}, {"Ratio", 0.30103, "4:1"},
		{"Low-pass filter frequency", 0.06039, "16 Hz"}, {"Attack threshold", -12, "-12.0 dB"}} {
		if got := words(m, c.name, c.v); got != c.want {
			t.Errorf("LSP %s at %v: %q, want %q", c.name, c.v, got, c.want)
		}
	}
	if buildModel("Compressor Mono", false, lsp, plugin.Desc{}, noFav, plugOverride{}).tune != nil {
		t.Error("another maker's Compressor Mono is not LSP's")
	}

	zam := params("Invert", "Time", "Sync BPM", "LPF", "Divisor", "Output Gain", "Dry/Wet", "Feedback")
	m = buildModel("ZamDelay", false, zam, plugin.Desc{Features: []string{"delay"}}, noFav, plugOverride{})
	if got := m.params[m.pages[0].ctls[0]].Name; got != "Time" {
		t.Errorf("ZamDelay's strip starts with its time: %s", got)
	}
	if words(m, "Divisor", 4) != "1/8" || words(m, "Time", 160) != "160 ms" || words(m, "LPF", 6000) != "6 kHz" {
		t.Errorf("ZamDelay: %q %q %q", words(m, "Divisor", 4), words(m, "Time", 160), words(m, "LPF", 6000))
	}
}

// buildModel lays out a plug-in's controls, its maker unknown.
func buildModel(name string, instrument bool, params []plugin.Param, desc plugin.Desc, fav func(string) bool, over plugOverride) *plugModel {
	return buildModelBy(name, "", instrument, params, desc, fav, over)
}
