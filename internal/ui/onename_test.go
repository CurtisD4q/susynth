package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/songpack"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// knockApp is an editor with the example language added, whose sets end in
// .knock and here in .rb too.
func knockApp(t *testing.T) *App {
	t.Helper()
	if testing.Short() {
		t.Skip("a module is built and compiled")
	}
	chosen.Start = 10 * time.Minute // its reader is compiled first: slow under the race detector
	t.Cleanup(func() { chosen.Start = 0 })
	a := stateApp(t)
	a.cfg.AskState = false
	from := knocktest.Module(t)
	manifest := filepath.Join(from, modules.ManifestFile)
	b, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(manifest, []byte(strings.Replace(string(b), `[".knock"]`, `[".knock",".rb"]`, 1)), 0o644)
	if _, err := modules.Add(modules.Dir(), from, false); err != nil {
		t.Fatal(err)
	}
	return a
}

// in is a file of the sets folder, and has what is in it ("" where it is not
// there).
func in(name string) string { return filepath.Join(paths.SetsDir(), name) }

func has(name string) string { b, _ := os.ReadFile(in(name)); return string(b) }

// askAndEnter presses a key that asks something, and Enter on what is offered.
func askAndEnter(t *testing.T, a *App, k key) {
	t.Helper()
	if a.handleKey(k); a.prompt == nil {
		t.Fatalf("nothing is asked: %s", a.status)
	}
	if a.handleKey(key{kind: kEnter}); a.statusErr {
		t.Fatalf("it says %s", a.status)
	}
}

var (
	ctrlS = key{kind: kCtrl, r: 's'}
	altP  = key{kind: kRune, r: 'P', alt: true}
)

// A Glicol set whose name ends in another language's ending is a set of its
// own beside the other's: it is saved to its own file, with a state and a
// pack of its own (#215).
func TestAGlicolSetNamedAsAnothersIsItsOwn(t *testing.T) {
	a := knockApp(t)
	const glicol = "// bpm 120\nbass: saw 55 >> mul 0.3\n"
	for _, other := range []string{"door.knock", "beat.rb"} {
		mine := other + ".glicol"
		os.WriteFile(in(other), []byte(knocktest.Set), 0o644)
		os.WriteFile(in(mine), []byte(glicol), 0o644)
		// the other set, saved with a mix of its own and packed
		a.loadSet(in(other))
		if a.setName != other || a.language().Describe().Name != "knock" {
			t.Fatalf("%s opened as %s, in %s", other, a.setName, a.language().Describe().Name)
		}
		a.eng.SetMixer(engine.MixerSet{"volume": 0.3})
		askAndEnter(t, a, ctrlS)
		askAndEnter(t, a, altP)

		a.loadSet(in(mine))
		if a.lang != nil || a.setName == other {
			t.Errorf("%s opened as %s, in %s", mine, a.setName, a.language().Describe().Name)
		}
		a.eng.SetMixer(engine.MixerSet{"volume": 0.8})
		a.ed.SetText(glicol + "// mine\n")
		a.dirty = true
		askAndEnter(t, a, ctrlS)
		askAndEnter(t, a, altP)
		if has(other) != knocktest.Set || has(mine) != glicol+"// mine\n" {
			t.Errorf("saved, %s is %q and %s %q", other, has(other), mine, has(mine))
		}
		for file, volume := range map[string]float64{other: 0.3, mine: 0.8} {
			if st, err := songstate.Read(songstate.Path(in(file))); err != nil || st.Mix.Master["volume"] != volume {
				t.Errorf("the state of %s: %+v, %v", file, st, err)
			}
			if p, err := songpack.Open(in(file + ".to-share" + songpack.Ext)); err != nil || p.Manifest.Files[0].Name != file {
				t.Errorf("the pack of %s: %+v, %v", file, p, err)
			}
		}
		// each is opened by the name it is listed under
		for _, file := range []string{other, mine} {
			a.loadSet(chosen.SetName(file))
			if a.setFile != in(file) {
				t.Errorf("the set called %s is %s", chosen.SetName(file), a.setFile)
			}
		}
		// and from its pack, beside both
		os.WriteFile(in(mine), []byte(glicol), 0o644)
		if a.loadSet(in(mine + ".working" + songpack.Ext)); a.statusErr || a.ed.Text() != glicol+"// mine\n" || a.setFile == in(mine) || a.lang != nil {
			t.Errorf("unpacked as %s: %s", a.setFile, a.status)
		}
		if has(other) != knocktest.Set || has(mine) != glicol {
			t.Errorf("unpacking wrote over %s or %s", other, mine)
		}
	}
}

// A pack made of a Glicol set before the other language was added opens.
func TestAPackFromBeforeALanguageWasAdded(t *testing.T) {
	a := knockApp(t)
	const glicol = "// bpm 120\nbass: saw 55 >> mul 0.3\n"
	os.WriteFile(in("door.knock"), []byte(knocktest.Set), 0o644)
	at := filepath.Join(t.TempDir(), "door.knock"+songpack.Ext)
	if _, err := songpack.Write(at, songpack.Song{Name: "door.knock.glicol", Text: glicol}); err != nil {
		t.Fatal(err)
	}
	if p, err := songpack.Open(at); err != nil || p.Manifest.Set != "door.knock" { // as 2.0.0 names it
		t.Fatalf("the pack names its set %+v, %v", p, err)
	}
	if a.loadSet(at); a.statusErr || a.setFile != in("door.knock.glicol") || a.ed.Text() != glicol || has("door.knock") != knocktest.Set {
		t.Errorf("opened as %s: %s", a.setFile, a.status)
	}
}

// A set that is open keeps its file, its state and its language when the
// language's module is taken away, until it is closed (#216).
func TestAnOpenSetKeepsItsFileAndLanguage(t *testing.T) {
	a := knockApp(t)
	os.WriteFile(in("door.knock"), []byte(knocktest.Set), 0o644)
	os.WriteFile(in("door.glicol"), []byte("a: sin 440\n"), 0o644)
	os.WriteFile(in("door.state"), []byte("the other set's\n"), 0o644)
	a.loadSet("door.knock")
	if err := modules.Remove(modules.Dir(), "knock"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		a.ed.SetText(a.ed.Text() + "side: x x\n")
		a.dirty = true
		askAndEnter(t, a, ctrlS)
	}
	const now = knocktest.Set + "side: x x\nside: x x\n"
	if has("door.knock") != now || has("door.knock.knock") != "" || a.setName != "door.knock" || a.setFile != in("door.knock") {
		t.Errorf("saved, it is %s in %s: %q", a.setName, a.setFile, has("door.knock"))
	}
	if has("door.knock.state") == "" || has("door.state") != "the other set's\n" {
		t.Error("its state is not in its own file")
	}
	if a.say("", false); a.language().Describe().Name != "knock" {
		t.Errorf("it is read in %s", a.language().Describe().Name)
	}
	if a.eval(true); !strings.Contains(a.status, "its sets can be read, and not played") {
		t.Errorf("Alt+Enter says %q", a.status)
	}
	a.loadSet("door")
	if a.loadSet("door.knock"); a.statusErr || a.ed.Text() != now || a.language().Describe().Name != "knock" {
		t.Errorf("opened again: %s", a.status)
	}
}

// A set is saved to the file it was opened from, where another file is
// called the same: one in a folder of the sets folder, one with no set's
// ending, one that is not there yet, and one whose copy was kept.
func TestASetIsSavedWhereItCameFrom(t *testing.T) {
	a := stateApp(t)
	const text = "a: sin 440 >> mul 0.1\n"
	elsewhere := t.TempDir()
	for what, file := range map[string]string{
		"in a folder of the sets folder": in("sub/door.glicol"), "with no ending": in("door"), "with another ending": in("door.txt"),
		"elsewhere": filepath.Join(elsewhere, "door.glicol"), "elsewhere, with no ending": filepath.Join(elsewhere, "door"), "not there yet": filepath.Join(elsewhere, "new", "door.glicol"),
	} {
		os.RemoveAll(paths.SetsDir())
		os.MkdirAll(filepath.Dir(file), 0o755)
		os.MkdirAll(paths.SetsDir(), 0o755)
		others := []string{"door.glicol", "door.txt.glicol", "door.state"}
		for _, o := range others {
			os.WriteFile(in(o), []byte("not "+o+"\n"), 0o644)
		}
		if what != "not there yet" {
			os.WriteFile(file, []byte(text), 0o644)
		}
		a = testApp()
		a.cfg = config.Default()
		a.cfg.AskState = false
		a.loadInitial(Options{File: file}, false)
		edit := func() {
			t.Helper()
			a.ed.SetText(text + "// mine\n")
			a.dirty = true
			askAndEnter(t, a, ctrlS)
			if b, _ := os.ReadFile(file); string(b) != text+"// mine\n" {
				t.Errorf("%s: %s has %q: %s", what, file, b, a.status)
			}
			for _, o := range others {
				if has(o) != "not "+o+"\n" {
					t.Errorf("%s: %s was written over with %q", what, o, has(o))
				}
			}
		}
		edit()
		// a crash, and its copy put back in an editor with nothing open
		a.ed.SetText(text)
		a.dirty = true
		kept, _ := a.snapshotCode()
		a = testApp()
		a.cfg = config.Default()
		a.cfg.AskState = false
		if _, err := a.restoreCode(kept); err != nil {
			t.Fatal(err)
		}
		edit()
	}
}

// With nothing playing the Tracks pane shows a line of the set's own
// language, or why the set is not played; never another language's line.
func TestTheEmptyTracksPaneSpeaksTheSetsLanguage(t *testing.T) {
	a := knockApp(t)
	pane := func() string {
		rows := paintText(func(p *mint.Paint, _ bool) { a.paintTracks(p, engine.View{}, a.sidePlace()) }, 40, 8)
		return strings.Join(strings.Fields(strings.Join(rows, " ")), " ") // a long line goes over rows
	}
	line := a.example(lang.ExamplePart, "")
	if got := pane(); line == "" || !strings.Contains(got, line) || !strings.Contains(got, "nothing playing") {
		t.Errorf("with a Glicol set it does not show %q:\n%s", line, got)
	}
	os.WriteFile(in("door.knock"), []byte(knocktest.Set), 0o644)
	a.loadSet("door.knock")
	if got := pane(); strings.Contains(got, ">>") || !strings.Contains(got, a.notPlayed.Error()) {
		t.Errorf("with a set in knock:\n%s", got)
	}
}

// What is wrong with a set's name is what is said of it.
func TestASetsNameThatCannotBe(t *testing.T) {
	isolate(t)
	a := testApp()
	most := strings.Repeat("a", 61)
	for _, c := range []struct{ name, says string }{
		{most + "a", "too long: it has 62 characters, and a set's has 61 at most"},
		{most + "a.glicol", "too long: it has 62 characters"},
		{"a:b", "use letters, digits"},
		{most + "a:b", "use letters, digits"},
		{most, ""},
	} {
		a.saveSet(c.name)
		if a.statusErr != (c.says != "") || !strings.Contains(a.status, c.says) {
			t.Errorf("%s: it says %q, want %q", c.name, a.status, c.says)
		}
	}
	os.Mkdir(in("songs.glicol"), 0o755) // a folder is no set
	a.refreshSets()
	if _, fits := complete("so"); len(a.ps.sets) != 1 || strings.Contains(a.listSets(), "songs") || len(fits) != 0 {
		t.Errorf("a folder is listed as a set: %v, %s, %v", a.ps.sets, a.listSets(), fits)
	}
}

// A set saved before a language was added whose ending its name has keeps
// its mix and its sound file, and says which files they are (#228). A set
// saved as that name later has its own, and leaves it those.
func TestASetKeepsItsStateWhenALanguageIsAdded(t *testing.T) {
	a := knockApp(t)
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(in(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const glicol = "// bpm 120\nbass: saw 55 >> mul 0.3\n"
	put("beat.knock.glicol", glicol)
	put("beat.knock.state", `{"version":1,"mix":{"master":{"amp":0.4}}}`)
	put("beat.knock.sound", "mix master drive 0.1\n")

	for _, open := range []func(){func() { a.loadSet("beat.knock") }, func() { a.openStateFile(in("beat.knock.state")) }} {
		a.eng.SetMixer(engine.MixerSet{"amp": 1})
		open()
		if a.setName != "beat.knock.glicol" || a.statusErr || !strings.Contains(a.status, "its state (beat.knock.state and beat.knock.sound, from before its name changed)") {
			t.Fatalf("%s opened, and it says %s", a.setName, a.status)
		}
		if v := a.eng.Mixer().Amp; v != 0.4 {
			t.Errorf("the level is %v, want the state's 0.4", v)
		}
	}
	askAndEnter(t, a, ctrlS) // it is written where it is
	if !strings.Contains(a.status, "(beat.knock.state)") || has("beat.knock.glicol.state") != "" {
		t.Errorf("saved, and it says %s", a.status)
	}

	was := has("beat.knock.state")
	put("other.knock", knocktest.Set)
	a.loadSet("other.knock")
	a.saveSet("beat.knock")
	if a.statusErr || !strings.Contains(a.status, "its files are now beat.knock.glicol.state and beat.knock.glicol.sound") {
		t.Errorf("a knock set saved as beat.knock, and it says %s", a.status)
	}
	if has("beat.knock.glicol.state") != was || has("beat.knock.glicol.sound") == "" || has("beat.knock.sound") != "" || has("beat.knock.state") == was {
		t.Error("the new set has the old one's files")
	}
	a.loadSet("beat.knock.glicol")
	if a.statusErr || strings.Contains(a.status, "before its name") || !strings.Contains(a.status, "with its state") {
		t.Errorf("opened again, and it says %s", a.status)
	}
}
