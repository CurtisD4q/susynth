package ui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/songstate"
)

// A set whose JavaScript does not end is saved, and opened again, at once: no more is known of its chains than that, and
// the mix keeps each. Once it has been stopped, or where a script is done, it is known what it wrote.
func TestNoScriptHoldsTheScreen(t *testing.T) {
	a := stateApp(t)
	t.Setenv("SUSYNTH_CACHE", engineCache)
	a.scripts.wait = 0
	a.ed.SetText("// bpm 120\n##for(;;){} return 1#\no: sin 440 >> mul 0.1\n")
	a.startMix = map[string]engine.TrackMix{"o": {Level: 0.9}, "gone": {Level: 0.2}}
	quick := func(what string, do func()) {
		t.Helper()
		began := time.Now()
		if do(); time.Since(began) > 3*time.Second { // a script is stopped after 10
			t.Errorf("%s takes %v", what, time.Since(began))
		}
	}
	quick("saving", func() { a.saveSet("s") })
	st, err := songstate.Read(songstate.Path(a.setFile))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mix.Tracks["o"].Level != 0.9 || st.Mix.Tracks["gone"].Level != 0.2 {
		t.Errorf("saved: %+v", st.Mix.Tracks)
	}
	b := testApp()
	b.cfg = a.cfg
	b.scripts.wait = 0
	quick("opening", func() { b.loadSet("s") })
	if filepath.Base(b.setFile) != filepath.Base(a.setFile) || b.startMix["gone"].Level != 0.2 {
		t.Errorf("opened %q with %+v", b.setFile, b.startMix)
	}
	// one at a time, however often it is asked
	busy := func() *scriptRun { a.scripts.mu.Lock(); defer a.scripts.mu.Unlock(); return a.scripts.busy }
	first := busy()
	quick("saving again", func() { a.saveSet("s"); a.saveSet("s") })
	if now := busy(); first == nil || now != nil && now != first {
		t.Error("another was begun beside it")
	}
}
