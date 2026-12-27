package ui

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/tapstest"
)

const (
	glicolSet = "// bpm 120\nbass: seq 36 _ 43 _ >> sawsynth 0.01 0.1 >> mul 0.3\n"
	tapsSet   = "# two taps\ntempo 90\nlead: 72 _ 76 _\n"
)

// playingApp is an editor whose sets are played, in Glicol and in a second
// language that plays, whose sets end in .taps. goes renders until what it
// is given is so.
func playingApp(t *testing.T) (a *App, goes func(what string, is func() bool)) {
	t.Helper()
	a = stateApp(t)
	a.cfg.AskState = false
	t.Cleanup(chosen.Shelve(tapstest.Name, []string{tapstest.Ending}, tapstest.Runner()))
	a.uiDo, a.laterMsgs = make(chan func(), 8), make(chan laterMsg, 8)
	a.eng.Stop()
	a.seq = live.New(a.eng, engineCache)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); a.seq.Close() })
	a.seq.Start(ctx)
	if <-a.seq.Ready(); a.seq.Err() != nil {
		t.Fatal(a.seq.Err())
	}
	for name, text := range map[string]string{"night.glicol": glicolSet, "door.taps": tapsSet, "wrong.taps": tapsSet + "side: 60 what\n"} {
		if err := os.WriteFile(in(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return a, func(what string, is func() bool) {
		t.Helper()
		for end := time.Now().Add(time.Minute); ; time.Sleep(time.Millisecond) {
			a.eng.Render(480)
			a.pollSeq()
			if is() {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("%s: it is not so. %s plays, running %v, waiting %v: %s", what, a.seq.Language(), a.seq.Running(), a.seq.Waiting(), a.status)
			}
		}
	}
}

// heard are the names of the parts that play.
func heard(a *App) string {
	var names []string
	for _, tr := range a.eng.Snapshot().Tracks {
		names = append(names, tr.Name)
	}
	return strings.Join(names, " ")
}

// Sets of two languages opened in turn, twenty times, by each road there
// is: each plays in its own language, and the one before it until then.
func TestSetsOfTwoLanguagesOpenedInTurn(t *testing.T) {
	a, goes := playingApp(t)
	altEnter := func(set string) func() {
		return func() {
			if a.loadSet(set); a.statusErr {
				t.Fatalf("%s: %s", set, a.status)
			}
			a.eval(true)
		}
	}
	page := func(set string) func() {
		return func() {
			a.gotoPage(pageSets)
			for i, s := range a.ps.sets {
				if s.name == set {
					a.ps.sel = i
				}
			}
			a.handleKey(key{kind: kEnter})
			if a.page != pagePlay {
				t.Fatalf("%s is not opened from the Sets page: %s", set, a.status)
			}
			a.eval(true)
		}
	}
	a.setlist = []string{"night", "door.taps"}
	a.live = -1
	next, before := func() { a.liveStep(1) }, func() { a.liveStep(-1) }
	roads := []struct{ taps, glicol func() }{
		{altEnter("door.taps"), altEnter("night")},
		{page("door.taps"), page("night")},
		{func() { a.live = 0; next() }, before},
	}
	altEnter("night")()
	goes("the first set", func() bool { return a.seq.Running() && heard(a) == "bass" })
	for turn := range 20 {
		r := roads[turn%len(roads)]
		r.taps()
		if a.seq.Language() == chosen.Name && (heard(a) != "bass" || !a.seq.Running()) {
			t.Fatalf("turn %d: what plays stops before the other is ready: %q", turn, heard(a))
		}
		goes("the set in taps", func() bool { return a.seq.Language() == tapstest.Name && a.seq.Running() && heard(a) == "lead" })
		if a.eng.BPM() != 90 || a.statusErr || a.language().Describe().Name != "taps" {
			t.Fatalf("turn %d: at %g: %s", turn, a.eng.BPM(), a.status)
		}
		r.glicol()
		goes("the set in Glicol", func() bool { return a.seq.Language() == chosen.Name && a.seq.Running() && heard(a) == "bass" })
		if a.eng.BPM() != 120 || a.statusErr {
			t.Fatalf("turn %d: at %g: %s", turn, a.eng.BPM(), a.status)
		}
	}
	if len(a.errs) > 0 {
		t.Errorf("it says %v", a.errs)
	}
}

// What the other set is does not reach the one that plays: a mistake in it
// is marked and the music goes on, the two are not mixed, and what changes
// beside one is not given to the other.
func TestTheOtherLanguagesSetLeavesTheMusicAlone(t *testing.T) {
	a, goes := playingApp(t)
	a.loadSet("night")
	a.eval(true)
	goes("the first set", func() bool { return a.seq.Running() && heard(a) == "bass" })
	a.loadSet("wrong.taps")
	a.eval(true)
	goes("a mistake", func() bool { return len(a.errs) > 0 })
	if a.errs[0].Line != 3 || a.seq.Language() != chosen.Name || !a.seq.Running() || heard(a) != "bass" {
		t.Errorf("a set with a mistake: %v, and %q plays", a.errs, heard(a))
	}
	a.loadSet("door.taps")
	if a.lastRunText = glicolSet; a.lastRunIn != "taps" {
		t.Fatalf("the last run was in %q", a.lastRunIn)
	}
	a.lastRunIn = chosen.Name
	if a.runAgain() {
		t.Error("a Glicol set is run again for what changed beside one in taps")
	}
	a.setlist = []string{"door.taps"}
	a.loadSet("night")
	a.mixIn(0)
	if !a.statusErr || !strings.Contains(a.status, "door.taps is in taps, and what plays is in glicol: two languages are not mixed") || a.setName != "night" {
		t.Errorf("mixed in, %s is open and it says %q", a.setName, a.status)
	}
	// exported, it is rendered in its own language
	a.loadSet("door.taps")
	a.exportMIDI(2)
	goes("its notes", func() bool { return strings.Contains(a.status, "MIDI →") || a.statusErr })
	if a.statusErr || !strings.Contains(a.status, "90 bpm") {
		t.Errorf("exported, it says %q", a.status)
	}
}

// A new set is in the language last used, and so is the one susynth starts
// with when it opens none; one whose module is gone is not.
func TestANewSetIsInTheLanguageLastUsed(t *testing.T) {
	a, _ := playingApp(t)
	is := func(what, language, ending string) {
		t.Helper()
		if a.tongue().name != language || a.ending() != ending || a.setFile != "" || strings.TrimSpace(a.ed.Text()) != strings.TrimSpace(a.firstSet()) {
			t.Errorf("%s: it is in %s, saved as %s, and holds %q", what, a.tongue().name, a.ending(), a.ed.Text())
		}
	}
	a.newSet()
	is("the first", chosen.Name, ".glicol")
	a.loadSet("door.taps")
	a.newSet()
	is("after a set in taps", "taps", ".taps")
	b := testApp()
	b.cfg = a.cfg
	b.cfg.AutoLoad = false
	b.loadInitial(Options{}, false)
	a, b = b, a
	is("as susynth starts", "taps", ".taps")
	a.loadSet("night")
	a.newSet()
	is("after a Glicol set", chosen.Name, ".glicol")
	a.cfg.Language = "gone"
	a.newSet()
	is("a module that is gone", chosen.Name, ".glicol")
}

// A set whose language is added while it is open is played in it at the
// next run.
func TestALanguageAddedMeanwhileIsUsed(t *testing.T) {
	a, goes := playingApp(t)
	os.WriteFile(in("late.lates"), []byte(tapsSet), 0o644)
	a.loadSet(in("late.lates"))
	a.eval(true)
	goes("Glicol refuses it", func() bool { return len(a.errs) > 0 })
	t.Cleanup(chosen.Shelve("lates", []string{".lates"}, tapstest.Runner()))
	a.eval(true)
	goes("it plays", func() bool { return a.seq.Language() == "lates" && a.seq.Running() && heard(a) == "lead" })
}
