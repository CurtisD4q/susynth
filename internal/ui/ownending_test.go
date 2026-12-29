package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/songpack"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
)

// A set of another language is listed, opened, saved and packed under its
// own ending, and is read in its own language. It is not played, and what
// plays goes on. The Glicol set of the same name is another set, and
// nothing of one is taken for the other's.
func TestASetOfAnotherLanguageHasItsOwnEnding(t *testing.T) {
	if testing.Short() {
		t.Skip("a module is built and compiled")
	}
	chosen.Start = 10 * time.Minute // its reader is compiled first: slow under the race detector
	defer func() { chosen.Start = 0 }()
	a := stateApp(t)
	if _, err := modules.Add(modules.Dir(), knocktest.Module(t), false); err != nil {
		t.Fatal(err)
	}
	const glicol = "// bpm 120\nbass: saw 55 >> mul 0.3\n"
	in := func(name string) string { return filepath.Join(paths.SetsDir(), name) }
	files := func(dir string) string {
		ents, _ := os.ReadDir(dir)
		var names []string
		for _, e := range ents {
			names = append(names, e.Name())
		}
		return strings.Join(names, " ")
	}
	os.WriteFile(in("door.knock"), []byte(knocktest.Set), 0o644)
	os.WriteFile(in("door.glicol"), []byte(glicol), 0o644)
	os.WriteFile(in("notes.txt"), []byte("not a set\n"), 0o644)
	ok := func(what string) {
		t.Helper()
		if a.statusErr {
			t.Fatalf("%s: %s", what, a.status)
		}
	}

	// listed: on the Sets page, at ^O, and by Tab
	a.refreshSets()
	listed := map[string]int{}
	for _, s := range a.ps.sets {
		listed[s.name] = s.tracks
	}
	if len(listed) != 2 || listed["door"] != 1 || listed["door.knock"] != -1 {
		t.Errorf("the Sets page has %v", listed)
	}
	if got := a.listSets(); got != "door  door.knock" {
		t.Errorf("^O lists %s", got)
	}
	if got, _ := complete("door.k"); got != "door.knock" {
		t.Errorf("Tab gives %s", got)
	}
	if got, _ := complete(paths.SetsDir() + "/door.k"); got != in("door.knock") {
		t.Errorf("Tab gives the path %s", got)
	}

	// opened, by its name and by its path
	for _, name := range []string{"door.knock", in("door.knock")} {
		a.loadSet("door")
		ok("the Glicol set")
		if a.ed.Text() != glicol || a.lang != nil || a.notPlayed != nil {
			t.Fatalf("the Glicol set is opened in %s", a.language().Describe().Name)
		}
		a.loadSet(name)
		ok(name)
		if a.ed.Text() != knocktest.Set || a.setName != "door.knock" || a.setFile != in("door.knock") || a.language().Describe().Name != "knock" {
			t.Fatalf("opened %q (%s) in %s", a.setName, a.setFile, a.language().Describe().Name)
		}
		if !strings.Contains(a.status, "its sets can be read, and not played") || strings.Contains(a.status, "runs it") {
			t.Errorf("opened, it says %q", a.status)
		}
		if got := strings.Join(a.song().HeardParts(), " "); got != "front back" || a.mark() != "#" || a.partWord() != "door" {
			t.Errorf("its parts are %q", got)
		}
	}
	a.refreshSets()
	for _, s := range a.ps.sets {
		if want := map[string]int{"door": 1, "door.knock": 2}[s.name]; s.tracks != want {
			t.Errorf("with it open the page counts %d in %s, want %d", s.tracks, s.name, want)
		}
	}

	// saved: under its own name, under another, and what is kept beside it
	a.eng.SetMixer(engine.MixerSet{"volume": 0.6})
	a.ed.SetText(knocktest.Set + "side: x x\n")
	a.dirty = true
	a.saveSet(a.setName)
	ok("saving it")
	a.saveSet("porch")
	ok("saving it as another")
	if a.setName != "porch.knock" || a.language().Describe().Name != "knock" {
		t.Errorf("saved as porch it is %s", a.setName)
	}
	if got := files(paths.SetsDir()); got != "door.glicol door.knock door.knock.state notes.txt porch.knock porch.knock.state" {
		t.Errorf("the sets folder has %s", got)
	}
	if b, _ := os.ReadFile(in("door.glicol")); string(b) != glicol {
		t.Errorf("the Glicol set of the same name is now %q", b)
	}
	if got := filepath.Base(soundfile.Path(a.setFile)); got != "porch.knock.sound" {
		t.Errorf("its sound file is %s", got)
	}
	if got := songstate.SetPath(in("porch.knock.state")); got != in("porch.knock") {
		t.Errorf("its state is of %s", got)
	}
	elsewhere := t.TempDir()
	a.saveSet(filepath.Join(elsewhere, "gate"))
	ok("saving it elsewhere")
	if got := files(elsewhere); got != "gate.knock gate.knock.state" {
		t.Errorf("elsewhere there is %s", got)
	}

	// not played, exported or put on after another: it says why, and what
	// plays goes on
	seq := live.New(a.eng, t.TempDir())
	defer seq.Close()
	a.seq = seq
	for what, do := range map[string]func(){
		"^E": func() { a.eval(false) }, "^P": func() { a.eval(true) },
		"a MIDI file": func() { a.exportMIDI(1) }, "a sound file": func() { a.exportFile = filepath.Join(elsewhere, "x.wav"); a.exportSound("1") },
		"the set list": func() { a.setlist = []string{"door.knock"}; a.goLive(0) },
	} {
		a.say("", false)
		if do(); !a.statusErr || !strings.Contains(a.status, "its sets can be read, and not played") || a.lastRunID != 0 {
			t.Errorf("%s: %q", what, a.status)
		}
	}
	a.seq = nil

	// packed, and opened where there is none of it; then where another set
	// has its name
	a.loadSet("door.knock")
	pack := filepath.Join(elsewhere, "door.knock.to-share"+songpack.Ext)
	a.packSong(elsewhere)
	ok("packing it")
	if p, err := songpack.Open(pack); err != nil || p.Manifest.Set != "door.knock" || p.Manifest.Files[0].Name != "door.knock" || p.Manifest.Files[1].Name != "door.knock.state" {
		t.Fatalf("the pack: %+v, %v", p, err)
	}
	module := modules.Dir()
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	a = testApp()
	a.cfg = config.Default()
	a.loadSet(pack)
	if !a.statusErr || !strings.Contains(a.status, "holds the set door.knock, in a language that has not been added") {
		t.Errorf("opened without the language: %q", a.status)
	}
	if err := os.Symlink(module, modules.Dir()); err != nil {
		t.Fatal(err)
	}
	a.loadSet(pack)
	ok("opening the pack")
	if a.setName != "door.knock" || a.ed.Text() != knocktest.Set+"side: x x\n" || a.language().Describe().Name != "knock" || a.eng.Mixer().Amp != 0.6 {
		t.Errorf("the pack opened as %s, in %s, master %g", a.setName, a.language().Describe().Name, a.eng.Mixer().Amp)
	}
	os.WriteFile(in("door.knock"), []byte(knocktest.Set), 0o644)
	a.loadSet(pack)
	ok("opening the pack beside another")
	if a.setName != "door-2.knock" || files(paths.SetsDir()) != "door-2.knock door-2.knock.state door.knock door.knock.state" {
		t.Errorf("beside another it is %s, and there are %s", a.setName, files(paths.SetsDir()))
	}

	// the set that was open is the one that is opened next time
	b := testApp()
	b.cfg = config.Default()
	b.cfg.AutoLoad, b.cfg.Set = true, "door.knock"
	b.loadInitial(Options{}, false)
	if b.setFile != in("door.knock") || b.language().Describe().Name != "knock" {
		t.Errorf("next time %q is opened, in %s", b.setFile, b.language().Describe().Name)
	}
	b.loadInitial(Options{File: filepath.Join(elsewhere, "gate.knock")}, false)
	if b.setName != "gate.knock" || b.language().Describe().Name != "knock" {
		t.Errorf("named as susynth starts it is %q, in %s", b.setName, b.language().Describe().Name)
	}
	// a new set is in the language last used, and saved as one
	b.page = pageSets
	b.handleKey(key{kind: kRune, r: 'n'})
	b.saveSet("fresh")
	if b.tongue().name != "knock" || b.setFile != in("fresh.knock") {
		t.Errorf("a new set is in %s, saved in %s", b.language().Describe().Name, b.setFile)
	}
}
