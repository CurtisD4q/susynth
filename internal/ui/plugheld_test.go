package ui

import (
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/plughost"
)

// A plug-in is held, and so not let go, while its window is open or its
// controls are shown, and from when it is changed by hand until the set is
// saved.
func TestWhichPluginsAreHeld(t *testing.T) {
	a := viewApp(t)
	f := &fakePlugs{}
	a.plugs = f
	a.eng.SetPlugins(f)
	is := func(when, name string, want bool) {
		t.Helper()
		a.holdPlugs()
		if a.plugIsHeld(name) != want {
			t.Errorf("%s: %s held %v, want %v", when, name, !want, want)
		}
	}
	is("at first", "Dexed", false)
	c := viewerFor(t, a, "plugin:Dexed", 60, 20)
	nextFrame(t, a, c)
	is("with its window open", "dexed", true)
	is("another's window", "Odin2", false)
	c.c.Close()
	for deadline := time.Now().Add(3 * time.Second); a.plugIsHeld("Dexed") && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		a.pollViews()
		a.holdPlugs()
	}
	is("its window closed", "Dexed", false)

	a.gotoPage(pagePlugins)
	a.ps.plug = "Odin2"
	is("on the Plug-ins page", "Odin2", true)
	a.gotoPage(pagePlay)
	is("back on Play", "Odin2", false)

	p := f.Params("Dexed")[0]
	a.setControl("Dexed", p, p.Min+(p.Max-p.Min)/3)
	if !a.plugIsHeld("Dexed") {
		t.Error("changed by hand: held at once")
	}
	a.ed.SetText("o: sin 1\n")
	a.saveSet("held")
	is("saved", "Dexed", false)
}

// The sound of a plug-in that was let go stays in the state each time the set is
// saved, though another's was changed by hand.
func TestASavedSoundStaysAsItsPluginIsLetGo(t *testing.T) {
	a, f := plugApp(t)
	f.away = map[string]plughost.Saved{"Vital": {ID: "vital", Format: "clap", State: []byte("saved before")}}
	for range 2 {
		a.touchPlug("Dexed")
		st := a.stateNow("song.glicol")
		if string(st.Plugins["Vital"].State) != "saved before" || string(st.Plugins["Dexed"].State) != "its sound" {
			t.Fatalf("the state has %v", st.Plugins)
		}
		a.songPlugs = st.Plugins
		a.plugsUntouched()
	}
}
