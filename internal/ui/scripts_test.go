package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/songpack"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/synth"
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

// A pack is made though a script is still at work, and says that samples may be missing. Once the script is done, a
// pack made anew has the sample that only it names.
func TestAPackWaitsForNoScriptForLong(t *testing.T) {
	defer synth.LoadSamples(filepath.Join(t.TempDir(), "none"))
	a := stateApp(t)
	t.Setenv("SUSYNTH_CACHE", engineCache)
	a.scripts.wait = 0
	os.MkdirAll(paths.SamplesDir(), 0o755)
	for _, f := range []string{"mykick.wav", "plain.wav"} {
		os.WriteFile(filepath.Join(paths.SamplesDir(), f), squareWAV(), 0o644)
	}
	synth.LoadSamples(paths.SamplesDir())
	const rest = "\np: seq 60 >> sp \\plain\nq: seq 60 >> sp \\nosuch\n"
	code := "// bpm 120\n##\"k: seq 60 >> sp \\\\my\" + \"kick\"#" + rest
	a.ed.SetText(code)
	r := &scriptRun{in: a.tongue().name, code: code, done: make(chan struct{})}
	a.scripts.busy = r // the set's own script, long at it
	a.saveSet("s")
	pack := func(want string, sure bool) {
		t.Helper()
		out := t.TempDir()
		began := time.Now()
		if a.packSong(out); time.Since(began) > packPatience+3*time.Second {
			t.Errorf("the pack takes %v", time.Since(began))
		}
		for _, name := range []string{".working", ".to-share"} {
			packs, _ := filepath.Glob(filepath.Join(out, "*"+name+songpack.Ext))
			if len(packs) != 1 {
				t.Fatalf("%d packs: %q", len(packs), lastSaid(a))
			}
			p, err := songpack.Open(packs[0])
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(p.SampleFiles(), " "); got != want {
				t.Errorf("%s holds %s, not %s", name, got, want)
			}
		}
		if text := lastSaid(a); strings.Contains(text, scriptBusy) == sure || strings.Contains(text, "samples that it names may be missing from both") == sure {
			t.Errorf("it says %q", lastSaid(a))
		}
		// \my is a piece of the script's own text, and no sample that anybody named
		if text := lastSaid(a); !strings.Contains(text, "the sample \\nosuch, which could not be found") {
			t.Errorf("of what is not there it says %q", text)
		}
	}
	pack("plain.wav", false)
	r.out = "// bpm 120\nk: seq 60 >> sp \\mykick" + rest
	a.scripts.mu.Lock()
	a.scripts.busy, a.scripts.last = nil, r
	a.scripts.mu.Unlock()
	close(r.done)
	pack("mykick.wav plain.wav", true)
}
