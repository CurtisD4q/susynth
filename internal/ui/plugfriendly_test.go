package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/songstate"
)

// plugNames is the controls a plug-in's panel lists, top to bottom.
func plugNames(a *App) []string {
	m := a.plugModel(a.ps.plug)
	var out []string
	for _, l := range a.plugLinesNow(a.ps.plug, m) {
		if l.kind == lnCtl || l.kind == lnGridRow {
			for _, i := range l.ctls {
				if i >= 0 {
					out = append(out, m.params[i].Name)
				}
			}
		}
	}
	return out
}

func plugParam(t *testing.T, a *App, name string) plugin.Param {
	t.Helper()
	for _, p := range a.plugs.Params(a.ps.plug) {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no control %q", name)
	return plugin.Param{}
}

func onControl(t *testing.T, a *App, name string) {
	t.Helper()
	if !a.plugGoto(name) {
		t.Fatalf("no control %q to put the cursor on", name)
	}
}

// A control's slider moves a fiftieth of its range with ←→ and a tenth
// with Shift; Enter asks for a value, typed as a number or a percentage,
// kept inside the control's range.
func TestControlSlidersAndTypedValues(t *testing.T) {
	a, f := plugApp(t)
	a.openPlug(nil, "Dexed")
	onControl(t, a, "Cutoff") // 0 to 1, at 0.4
	a.plugKey(key{kind: kRight})
	a.plugKey(key{kind: kLeft, shift: true})
	if got := strings.Join(f.sets, " "); got != "Dexed Cutoff=0.42 Dexed Cutoff=0.3" {
		t.Errorf("→ then Shift+←: %s", got)
	}
	lfo := plugParam(t, a, "Lfo Rate") // 0 to 99
	for _, c := range []struct{ typed, want string }{
		{"50%", "Dexed Lfo Rate=49.5"},
		{"12.5", "Dexed Lfo Rate=12.5"},
		{"500", "Dexed Lfo Rate=99"}, // kept inside its range
	} {
		f.sets = nil
		a.askControl("Dexed", lfo)
		a.prompt = nil
		a.finishPrompt("plugval", c.typed)
		if got := strings.Join(f.sets, " "); got != c.want {
			t.Errorf("typed %q: %q, want %q", c.typed, got, c.want)
		}
	}
	f.sets = nil
	a.askControl("Dexed", lfo)
	a.prompt = nil
	a.finishPrompt("plugval", "loud")
	if len(f.sets) != 0 || a.log[len(a.log)-1].Kind != "err" {
		t.Error("a word is not a value, and says so")
	}
	if s := slider(0.5, 0, 1, 11); s != "━━━━━●·····" {
		t.Errorf("slider at half way: %q", s)
	}
}

// f makes a control a favourite: it comes first, starred, and is kept
// with the set.
func TestFavouriteControls(t *testing.T) {
	a, _ := plugApp(t)
	a.openPlug(nil, "Dexed")
	onControl(t, a, "Lfo Rate")
	a.plugKey(rk('f'))
	if cs := plugNames(a); cs[0] != "Lfo Rate" || cs[1] != "Cutoff" {
		t.Fatalf("the favourite comes first: %v", cs)
	}
	if a.ps.sel != 0 {
		t.Errorf("the cursor goes with it: row %d", a.ps.sel)
	}
	if text := strings.Join(a.drawText(140, 40), "\n"); !strings.Contains(text, "★ Lfo Rate") {
		t.Errorf("starred:\n%s", text)
	}
	a.saveSet("favs")
	if _, favs, err := songstate.Plugins(a.setFile); err != nil || strings.Join(favs["Dexed"], ",") != "Lfo Rate" {
		t.Errorf("kept with the set: %v %v", favs, err)
	}
	// Esc, as pressed, goes back to the lists, not to Play
	a.handleKey(key{kind: kEsc})
	if a.page != pagePlugins || a.ps.plug != "" {
		t.Errorf("Esc in the controls: page %d, plug %q", a.page, a.ps.plug)
	}
	a.plugFavs = nil
	a.loadSet("favs")
	if !a.isFav("Dexed", "Lfo Rate") {
		t.Error("opening the set brings its favourites back")
	}
	a.gotoPage(pagePlugins)
	a.openPlug(nil, "Dexed")
	onControl(t, a, "Lfo Rate")
	a.plugKey(rk('f'))
	if a.isFav("Dexed", "Lfo Rate") {
		t.Error("f again makes it a favourite no more")
	}
}

// An installed plug-in goes onto a chain: a comment above it says the
// chain plays an instrument (in place of one it played) or goes through
// an effect; or it gets a chain of its own.
func TestAddPluginToAChain(t *testing.T) {
	a, _ := plugApp(t)
	a.ed.SetText("// bpm 120\ndrums: seq 60 _ 60 _ >> bd 0.2\n\n// bass plays Dexed\nbass: seq 40 _ 43 _ >> sawsynth 0.01 0.3\n  >> mul 0.3\n")
	info := func(name string) (i int) {
		for n, p := range a.plugs.Found() {
			if p.Name == name {
				return n
			}
		}
		t.Fatalf("no %s", name)
		return
	}
	found := a.plugs.Found()
	if !a.putInLoop("bass", found[info("Odin2")], "") || !a.putInLoop("drums", found[info("Some Reverb")], "") {
		t.Fatal("the chains should be found")
	}
	// the same effect again changes nothing
	a.putInLoop("drums", found[info("Some Reverb")], "")
	want := "// bpm 120\n// drums through Some Reverb\ndrums: seq 60 _ 60 _ >> bd 0.2\n\n// bass plays Odin2\nbass: seq 40 _ 43 _ >> sawsynth 0.01 0.3\n  >> mul 0.3\n"
	if a.ed.Text() != want {
		t.Errorf("got:\n%s\nwant:\n%s", a.ed.Text(), want)
	}
	if a.putInLoop("nope", found[info("Odin2")], "") {
		t.Error("a chain that is not there")
	}
	// with no question to ask (nothing on screen), a chain of its own
	a.addToLoop(found[info("Surge XT")])
	if !strings.Contains(a.ed.Text(), "// surge_xt plays Surge XT\nsurge_xt: seq") || a.page != pagePlay {
		t.Errorf("a chain of its own, shown on Play:\n%s", a.ed.Text())
	}
	if !strings.HasPrefix(a.ed.Line(a.ed.row), "surge_xt: seq") {
		t.Errorf("the cursor is on the new chain, for ^E: %q", a.ed.Line(a.ed.row))
	}
	a.ed.Undo()
	if strings.Contains(a.ed.Text(), "surge_xt") {
		t.Error("^Z takes it back")
	}
}

// w opens a plug-in in a window of its own: its controls with sliders,
// whose keys act on it, and Enter types a value there.
func TestPluginWindow(t *testing.T) {
	a := viewApp(t)
	f := &fakePlugs{}
	a.plugs = f
	a.eng.SetPlugins(f)
	c := viewerFor(t, a, "plugin:Dexed", 60, 20)
	m := nextFrame(t, a, c)
	if m.Title != "Dexed" || !strings.Contains(viewText(m), "Cutoff") || !strings.Contains(viewText(m), "●") {
		t.Fatalf("the window shows Dexed's controls (%q):\n%s", m.Title, viewText(m))
	}
	for _, k := range []key{{kind: kRight}, {kind: kEnter}, {kind: kBackspace}, {kind: kBackspace}, {kind: kBackspace}, rk('0'), rk('.'), rk('7'), {kind: kEnter}} {
		c.send(viewMsg{Kind: "key", Key: toViewKey(k)})
	}
	for deadline := time.Now().Add(3 * time.Second); len(f.sets) < 2 && time.Now().Before(deadline); {
		a.pollViews()
		time.Sleep(10 * time.Millisecond)
	}
	if got := strings.Join(f.sets, " "); got != "Dexed Cutoff=0.42 Dexed Cutoff=0.7" {
		t.Errorf("→, then Enter 0.7 Enter, in the window: %s", got)
	}
	if a.ps.plug != "" {
		t.Error("the window keeps its own place, apart from the Plug-ins page")
	}
}
