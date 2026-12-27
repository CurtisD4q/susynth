package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/songpack"
)

// The first set of a language that is not loaded yet does not hold the keys
// up while it is: what is open stays, and can be typed in, and the set is
// opened when its language is ready.
func TestTheKeysGoOnWhileALanguageIsLoaded(t *testing.T) {
	const glicol = "// bpm 120\nbass: saw 55 >> mul 0.3\n"
	// each has the language in a folder of its own, where it is not loaded
	start := func(t *testing.T) *App {
		a := knockApp(t)
		a.uiDo = make(chan func(), 8)
		os.WriteFile(in("door.knock"), []byte(knocktest.Set), 0o644)
		os.WriteFile(in("night.glicol"), []byte(glicol), 0o644)
		a.loadSet("night")
		return a
	}
	// ready does what waits for the language, and gives up after a while
	ready := func(t *testing.T, a *App) {
		t.Helper()
		select {
		case fn := <-a.uiDo:
			fn()
		case <-time.After(5 * time.Minute):
			t.Fatal("the language is not ready")
		}
	}
	waits := func(t *testing.T, a *App) {
		t.Helper()
		if a.ed.Text() != glicol || a.lang != nil || !strings.Contains(a.status, "opening door.knock when its language, knock, is ready") {
			t.Fatalf("it is not waited for: %q", a.status)
		}
	}
	is := func(t *testing.T, a *App) {
		t.Helper()
		if a.ed.Text() != knocktest.Set || a.setFile != in("door.knock") || a.language().Describe().Name != "knock" {
			t.Fatalf("ready, %s is open in %s: %s", a.setFile, a.language().Describe().Name, a.status)
		}
	}
	t.Run("opened by its name", func(t *testing.T) {
		a := start(t)
		a.loadSet("door.knock")
		waits(t, a)
		ready(t, a)
		is(t, a)
		a.loadSet("night")
		a.loadSet("door.knock") // loaded, it is opened at once
		is(t, a)
	})
	t.Run("typed in meanwhile", func(t *testing.T) {
		a := start(t)
		a.loadSet("door.knock")
		a.handleKey(key{kind: kRune, r: 'x'})
		typed := a.ed.Text()
		ready(t, a)
		if typed == glicol || a.ed.Text() != typed || a.setFile != in("night.glicol") || !strings.Contains(a.status, "^O opens it") {
			t.Fatalf("what was typed is not there: %q, %s", a.ed.Text(), a.status)
		}
		a.loadSet("door.knock")
		is(t, a)
	})
	t.Run("another opened meanwhile", func(t *testing.T) {
		a := start(t)
		os.WriteFile(in("day.glicol"), []byte(glicol), 0o644)
		a.loadSet("door.knock")
		a.loadSet("day")
		ready(t, a)
		if a.setFile != in("day.glicol") {
			t.Fatalf("%s is open", a.setFile)
		}
	})
	t.Run("in the set list", func(t *testing.T) {
		a := start(t)
		a.setlist = []string{"door.knock"}
		a.goLive(0)
		waits(t, a)
		ready(t, a)
		is(t, a) // and it says why it is not played: it has no engine
		if !a.statusErr || !strings.Contains(a.status, "its sets can be read, and not played") {
			t.Fatalf("it says %q", a.status)
		}
	})
	t.Run("by its state, and from its pack", func(t *testing.T) {
		a := start(t)
		os.WriteFile(in("door.knock.state"), []byte(`{"version":1}`), 0o644)
		a.openStateFile(in("door.knock.state"))
		waits(t, a)
		ready(t, a)
		is(t, a)
		b := start(t)
		os.Remove(in("door.knock"))
		at := filepath.Join(t.TempDir(), "door.knock"+songpack.Ext)
		if _, err := songpack.Write(at, songpack.Song{Name: "door.knock", Text: knocktest.Set}); err != nil {
			t.Fatal(err)
		}
		b.loadSet(at)
		waits(t, b)
		ready(t, b)
		is(t, b)
	})
	t.Run("as susynth starts", func(t *testing.T) {
		a := start(t)
		for _, o := range []Options{{File: in("door.knock")}, {}} {
			b := start(t)
			b.cfg.AutoLoad, b.cfg.Set = true, "door.knock"
			if o.File != "" {
				o.File = in("door.knock")
			}
			b.loadInitial(o, false)
			if b.ed.Text() != a.firstSet() || !strings.Contains(b.status, "is ready: the first time") {
				t.Fatalf("it is not waited for: %q", b.status)
			}
			ready(t, b)
			is(t, b)
		}
	})
}
