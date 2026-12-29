package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/songstate"
)

// stateApp is an app with folders of its own, its bass turned down and
// filtered, the master turned down, and two edits to undo.
func stateApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	t.Setenv("SUSYNTH_CONFIG", t.TempDir())
	if _, err := paths.Ensure(paths.SetsDir()); err != nil {
		t.Fatal(err)
	}
	a := testApp()
	a.cfg = config.Default()
	return a
}

func mixed(t *testing.T, a *App) {
	t.Helper()
	for _, tr := range a.eng.Snapshot().Tracks {
		if tr.Name == "bass" {
			a.eng.AdjustLevel(tr.ID, -0.3)
			a.eng.AdjustFilter(tr.ID, -4)
			a.eng.ToggleMute(tr.ID)
		}
	}
	a.eng.SetMixer(engine.MixerSet{"volume": 0.6, "mono": 1})
	a.cfg.BPM, a.cfg.ChangeOn = 97, "now"
	a.side = sideMixer
	for _, r := range "xy" {
		a.ed.row, a.ed.col = 5, 3
		a.ed.BreakRun()
		a.ed.Checkpoint("type")
		a.ed.Insert(r)
		a.edited()
	}
	a.ed.row, a.ed.col = 2, 5
}

func bassMix(a *App) engine.TrackMix { return a.eng.TrackMixes()["bass"] }

// ^S keeps the song's state beside the set, and ^O brings it back: the
// mix, the settings, where the cursor was, and what could be undone.
func TestASongsStateIsSavedAndOpenedWithIt(t *testing.T) {
	a := stateApp(t)
	mixed(t, a)
	text := a.ed.Text()
	os.WriteFile(filepath.Join(paths.SetsDir(), "song.plugins.json"), []byte(`{"version":1,"plugins":{"Dexed":{"state":"b2xk"}}}`), 0o644)
	a.saveSet("song")
	statePath := filepath.Join(paths.SetsDir(), "song.state")
	st, err := songstate.Read(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Set != "song.glicol" || st.Mix.Master["volume"] != 0.6 || st.Mix.Tracks["bass"] != (engine.TrackMix{Level: 0.7, Mute: true, Filter: 4}) ||
		st.Settings.BPM != 97 || st.Settings.ChangeOn != "now" || st.View.Row != 2 || st.View.Side != "mixer" || len(st.Undo) != 2 {
		t.Errorf("the state saved: %+v mix %+v view %+v", st, st.Mix, st.View)
	}
	if _, has := st.Mix.Tracks["drums"]; has {
		t.Error("a track the set has no chain for was saved")
	}
	if _, err := os.Stat(plughost.SavedPath(a.setFile)); err == nil {
		t.Error("the file the plug-ins' sounds used to be in is still there")
	}
	if !said(a, "and its state (song.state)") {
		t.Errorf("it says %q", lastSaid(a))
	}
	// the set itself is the text, and nothing else
	if b, _ := os.ReadFile(a.setFile); string(b) != text {
		t.Errorf("the set file:\n%s", b)
	}

	// another session: everything at its defaults, then the set is opened
	b := testApp()
	b.cfg = config.Default()
	b.loadSet("song")
	if b.prompt != nil {
		t.Fatalf("a question, with a state file there: %+v", b.prompt)
	}
	if m := b.eng.Mixer(); m.Amp != 0.6 || !m.ForceMono {
		t.Errorf("master: %+v", m)
	}
	if b.cfg.BPM != 97 || b.eng.BPM() != 97 || b.cfg.ChangeOn != "now" || b.side != sideMixer {
		t.Errorf("settings: %v %v %s, side %d", b.cfg.BPM, b.eng.BPM(), b.cfg.ChangeOn, b.side)
	}
	if b.ed.row != 2 || b.ed.col != 5 {
		t.Errorf("cursor %d:%d", b.ed.row, b.ed.col)
	}
	// its tracks begin where they were, each time they start
	b.eng.Stop()
	b.eng.Play()
	b.eng.ThreadStarted("bass", true)
	if got := bassMix(b); got != (engine.TrackMix{Level: 0.7, Mute: true, Filter: 4}) {
		t.Errorf("the bass begins at %+v", got)
	}
	// and what was done before the save can be undone after it
	first, second, third := b.ed.Undo(), b.ed.Undo(), b.ed.Undo()
	if !first || !second || third || strings.Contains(b.ed.Text(), "x") {
		t.Errorf("undo after opening:\n%s", b.ed.Text())
	}
	if !said(b, "loaded song with its state") {
		t.Errorf("it says %q", lastSaid(b))
	}
}

// A state whose set has changed since (edited elsewhere) keeps its mix,
// and leaves out what belonged to the old text; so with a track the set
// no longer has.
func TestWhatDoesNotFitTheSetIsLeftOut(t *testing.T) {
	a := stateApp(t)
	mixed(t, a)
	a.saveSet("song")
	os.WriteFile(a.setFile, []byte("// rewritten elsewhere\nlead: sin 440 >> mul 0.1\n"), 0o644)
	b := testApp()
	b.cfg = config.Default()
	b.loadSet("song")
	if b.ed.row != 0 || len(b.ed.undo) != 0 || b.eng.Mixer().Amp != 0.6 || len(b.startMix) != 0 {
		t.Errorf("cursor row %d, %d undo steps, master %+v, mix %+v", b.ed.row, len(b.ed.undo), b.eng.Mixer(), b.startMix)
	}
	if !said(b, "with its state (2 things in it did not fit this set and were left out)") {
		t.Errorf("it says %q", lastSaid(b))
	}
}

// A set with no state file: its author is asked for one, and can name a
// file or the folder it is in. The file is read and left where it is.
func TestASetWithNoStateIsAskedAbout(t *testing.T) {
	a := stateApp(t)
	mixed(t, a)
	a.saveSet("song")
	elsewhere := t.TempDir()
	os.Rename(filepath.Join(paths.SetsDir(), "song.state"), filepath.Join(elsewhere, "song.state"))

	open := func() *App {
		b := testApp()
		b.cfg = config.Default()
		b.loadSet("song")
		return b
	}
	b := open()
	if b.prompt == nil || b.prompt.kind != "stateask" || !strings.Contains(b.prompt.label, "no state file for song. Load one?") {
		t.Fatalf("no question: %+v", b.prompt)
	}
	if !said(b, "it has no state file") || b.eng.Mixer().Amp != 1 {
		t.Errorf("before the answer: %q, master %+v", lastSaid(b), b.eng.Mixer())
	}
	typeLine(b, "n")
	if b.prompt != nil || b.eng.Mixer().Amp != 1 {
		t.Fatalf("after no: %+v", b.prompt)
	}

	// yes, and the folder it is in
	b = open()
	typeLine(b, "y")
	if b.prompt == nil || b.prompt.kind != "statefile" {
		t.Fatalf("no box for the path: %+v", b.prompt)
	}
	typeLine(b, elsewhere)
	if b.eng.Mixer().Amp != 0.6 || b.startMix["bass"].Level != 0.7 || len(b.ed.undo) != 2 || !said(b, "^S keeps a copy beside the set") {
		t.Errorf("the state from elsewhere: master %+v, mix %+v, said %q", b.eng.Mixer(), b.startMix, lastSaid(b))
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "song.state")); err != nil {
		t.Error("the file was moved")
	}
	// ^S then keeps the set's own copy
	b.saveSet("song")
	if st, err := songstate.Read(filepath.Join(paths.SetsDir(), "song.state")); err != nil || st.Mix.Master["volume"] != 0.6 {
		t.Errorf("the copy beside the set: %v", err)
	}
	os.Remove(filepath.Join(paths.SetsDir(), "song.state"))

	// yes, and the file by its name; then one that is not there
	b = open()
	typeLine(b, "yes")
	typeLine(b, filepath.Join(elsewhere, "song"))
	if b.eng.Mixer().Amp != 0.6 {
		t.Errorf("by the file's name: %+v", b.eng.Mixer())
	}
	b = open()
	typeLine(b, "y")
	typeLine(b, filepath.Join(elsewhere, "nope.state"))
	if b.eng.Mixer().Amp != 1 || !said(b, "there is no state file") {
		t.Errorf("a file that is not there: %q", lastSaid(b))
	}

	// the question turned off on the Sets page, and brought in while performing
	b = testApp()
	b.cfg = config.Default()
	b.page = pageSets
	b.pageKey(key{kind: kRune, r: 's'})
	if b.cfg.AskState || !said(b, "is not asked about") {
		t.Fatalf("s on the Sets page: %v %q", b.cfg.AskState, lastSaid(b))
	}
	b.page = pagePlay
	b.loadSet("song")
	if b.prompt != nil {
		t.Errorf("asked, with the question off: %+v", b.prompt)
	}
	b = testApp()
	b.cfg = config.Default()
	b.loadSetAs("song", performed)
	if b.prompt != nil {
		t.Errorf("asked while performing: %+v", b.prompt)
	}
}

// While performing, a set's own tracks begin where its state has them,
// and the master mixer and the settings stay the performer's.
func TestPerformingKeepsThePerformersMaster(t *testing.T) {
	a := stateApp(t)
	mixed(t, a)
	a.saveSet("song")
	b := testApp()
	b.cfg = config.Default()
	b.eng.SetMixer(engine.MixerSet{"volume": 0.9})
	b.loadSetAs("song", performed)
	if b.eng.Mixer().Amp != 0.9 || b.cfg.BPM != 120 || b.side != sideTracks || b.startMix["bass"].Level != 0.7 {
		t.Errorf("master %+v, bpm %v, side %d, mix %+v", b.eng.Mixer(), b.cfg.BPM, b.side, b.startMix)
	}
}

// The Sets page's o opens a state file and the set of its name beside it.
func TestOpeningAStateFileOpensItsSet(t *testing.T) {
	a := stateApp(t)
	mixed(t, a)
	dir := t.TempDir()
	a.saveSet(filepath.Join(dir, "away.glicol"))
	text := a.ed.Text()

	b := testApp()
	b.cfg = config.Default()
	b.page = pageSets
	b.pageKey(key{kind: kRune, r: 'o'})
	if b.prompt == nil || b.prompt.kind != "openstate" {
		t.Fatalf("no box: %+v", b.prompt)
	}
	typeLine(b, filepath.Join(dir, "away.state"))
	if b.ed.Text() != text || b.setName != "away" || b.setFile != filepath.Join(dir, "away.glicol") || b.eng.Mixer().Amp != 0.6 || b.prompt != nil {
		t.Errorf("opened %q from %q, master %+v", b.setName, b.setFile, b.eng.Mixer())
	}
	if !said(b, "opened away and its state") {
		t.Errorf("it says %q", lastSaid(b))
	}

	// a state file whose set is not beside it opens nothing
	os.Rename(filepath.Join(dir, "away.glicol"), filepath.Join(dir, "moved.glicol"))
	b = testApp()
	b.cfg = config.Default()
	before := b.ed.Text()
	b.openStateFile(filepath.Join(dir, "away.state"))
	if b.ed.Text() != before || b.eng.Mixer().Amp != 1 || !said(b, "its set away.glicol is not beside it") || !said(b, "nothing was opened") {
		t.Errorf("without its set: %q", lastSaid(b))
	}
	// and what is no state file says so
	os.WriteFile(filepath.Join(dir, "words.state"), []byte("hello"), 0o644)
	b.openStateFile(filepath.Join(dir, "words.state"))
	b.openStateFile(filepath.Join(dir, "none.state"))
	if b.ed.Text() != before || !said(b, "is not a state file") || !said(b, "there is no state file") {
		t.Errorf("not a state file: %q", lastSaid(b))
	}
}

// Deleting a set on the Sets page takes its state with it; a new set
// begins with no mix of another's.
func TestDeletingASetTakesItsState(t *testing.T) {
	a := stateApp(t)
	mixed(t, a)
	a.saveSet("song")
	a.page = pageSets
	a.refreshSets()
	a.ps.sel = 0
	a.pageKey(key{kind: kRune, r: 'd'})
	a.pageKey(key{kind: kRune, r: 'd'})
	for _, f := range []string{"song.glicol", "song.state"} {
		if _, err := os.Stat(filepath.Join(paths.SetsDir(), f)); err == nil {
			t.Errorf("%s is still there", f)
		}
	}
	a.pageKey(key{kind: kRune, r: 'n'})
	if len(a.startMix) != 0 || len(a.ed.undo) != 0 || a.setFile != "" {
		t.Errorf("a new set: mix %+v, %d undo steps, file %q", a.startMix, len(a.ed.undo), a.setFile)
	}
}

// ^S on a set whose state, or whose plug-in sounds of an earlier version,
// could not be read keeps them beside the set and says where.
func TestWhatCouldNotBeReadIsKept(t *testing.T) {
	a := stateApp(t)
	path := filepath.Join(paths.SetsDir(), "z.glicol")
	at := func(name string) string { return filepath.Join(paths.SetsDir(), name) }
	for _, c := range []struct{ name, text, kept string }{
		{"z.state", `{"version": 99}`, "z.before.state"},
		{"z.plugins.json", `{"version": 1, "plugins": {`, "z.before.plugins.json"},
	} {
		for _, old := range []string{"z.state", "z.plugins.json"} {
			os.Remove(at(old))
		}
		if err := os.WriteFile(path, []byte(a.ed.Text()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(c.name), []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		a.loadSet("z")
		if !a.statusErr && c.name == "z.state" {
			t.Errorf("%s: opened, it says %q", c.name, a.status)
		}
		a.saveSet("z")
		if !strings.Contains(a.status, "kept in "+c.kept) {
			t.Errorf("%s: saved, it says %q", c.name, a.status)
		}
		if b, err := os.ReadFile(at(c.kept)); err != nil || string(b) != c.text {
			t.Errorf("%s: kept %q, %v", c.name, b, err)
		}
		if _, err := songstate.Read(at("z.state")); err != nil {
			t.Errorf("%s: the new state: %v", c.name, err)
		}
		a.saveSet("z")
		if strings.Contains(a.status, "kept in") {
			t.Errorf("%s: said twice: %q", c.name, a.status)
		}
	}
	// one that was read goes, as before
	if err := os.WriteFile(at("z.plugins.json"), []byte(`{"version": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.saveSet("z")
	if _, err := os.Stat(at("z.plugins.json")); err == nil {
		t.Error("the old file of plug-in sounds is still there")
	}
}

// A chain whose name a script puts together has its place in the mix kept by
// ^S and given back by ^O. One that is gone has not, unless the script cannot
// be run: what was there is kept then.
func TestTheMixOfWhatJavaScriptWritesIsKept(t *testing.T) {
	for name, c := range map[string]struct {
		js  string
		all bool
	}{
		"it runs":  {`##return [1,2].map(i => "v" + i + ": saw " + (55 * i) + " >> mul 0.1").join("\n")#`, false},
		"it fails": {`##return nothing.like("v" + 1)#`, true},
	} {
		t.Run(name, func(t *testing.T) {
			a := stateApp(t)
			t.Setenv("SUSYNTH_CACHE", engineCache)
			a.ed.SetText("// bpm 120\n" + c.js + "\no: sin 440 >> mul 0.1\n")
			a.eng.ThreadStarted("v1", true) // as the set playing has it
			a.startMix = map[string]engine.TrackMix{"o": {Level: 0.9}, "secretchain": {Level: 0.2}}
			for _, tr := range a.eng.Snapshot().Tracks {
				if tr.Name == "v1" {
					a.eng.AdjustLevel(tr.ID, -0.7) // by hand
				}
			}
			a.saveSet("s")
			st, err := songstate.Read(songstate.Path(a.setFile))
			if err != nil {
				t.Fatal(err)
			}
			saved := st.Mix.Tracks["v1"].Level
			if _, there := st.Mix.Tracks["secretchain"]; saved < 0.25 || saved > 0.35 || there != c.all {
				t.Errorf("saved: %+v", st.Mix.Tracks)
			}
			b := testApp()
			b.cfg = config.Default()
			b.loadSet("s")
			if got := b.startMix["v1"].Level; got != saved || b.startMix["o"].Level != 0.9 {
				t.Errorf("opened again, v1 begins at %g, of %+v: %q", got, b.startMix, b.status)
			}
			b.saveSet("s") // saved again without having been played
			if st, _ := songstate.Read(songstate.Path(b.setFile)); st.Mix.Tracks["v1"].Level != saved {
				t.Errorf("saved again: %+v", st.Mix.Tracks)
			}
		})
	}
}
