package ui

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/tapstest"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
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
		// one look at each, and then whether the other was still to take its place: it
		// may do so between two looks
		plays, running := heard(a), a.seq.Running()
		if a.seq.Waiting() && (plays != "bass" || !running) {
			t.Fatalf("turn %d: what plays stops before the other is ready: %q, running %v", turn, plays, running)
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

// A set in a language of notes is not mixed into another: that is said before anything is touched, on Play and
// on Perform, and what plays goes on, the editor as it was.
func TestASetOfNotesIsNotMixedIn(t *testing.T) {
	a, goes := playingApp(t)
	open := func() (lang.NotePlayer, io.Closer, error) { return rounds.New(), nil, nil }
	t.Cleanup(chosen.Shelve("rounds", []string{".rounds"}, ahead.Runner(rounds.New(), open, ahead.Options{})))
	for name, part := range map[string]string{"one.rounds": "lead", "two.rounds": "side"} {
		if err := os.WriteFile(in(name), []byte("tempo 120\n\n"+part+":\n  play 60 for 0.1\n  rest 0.25\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.setlist = []string{"one.rounds", "two.rounds", "night"}
	a.goLive(0)
	goes("the first set", func() bool { return a.seq.Language() == "rounds" && a.seq.Running() && heard(a) == "lead" })
	a.ed.Replace(a.ed.Text()+"\n", 0, 0)
	a.edited()
	text, run := a.ed.Text(), a.lastRunID
	for what, mix := range map[string]func(){
		"Alt+i":        func() { a.mixStep(1) },
		"i on Perform": func() { a.gotoPage(pagePerform); a.ps.sel = 1; a.pageKey(key{kind: kRune, r: 'i'}) },
	} {
		a.say("", false)
		mix()
		if !a.statusErr || !strings.HasPrefix(a.status, "a rounds set can't be mixed in yet") {
			t.Errorf("%s: it says %q", what, a.status)
		}
		if a.ed.Text() != text || a.lastRunID != run || a.live != 0 || !a.seq.Running() || heard(a) != "lead" || a.eng.HasOld() {
			t.Errorf("%s: something was touched: %q plays, set %d is live", what, heard(a), a.live)
		}
	}
	if a.mixIn(2); !strings.Contains(a.status, "two languages are not mixed") || heard(a) != "lead" {
		t.Errorf("a Glicol set mixed in: %q", a.status)
	}
	if a.fadeOld(); !strings.Contains(a.status, "can't be mixed in yet") {
		t.Errorf("Alt+o says %q", a.status)
	}
	if hint := a.hints(pagePerform); strings.Contains(hint, "mix in") {
		t.Errorf("the page offers it: %q", hint)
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
	a = b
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

// A real module that is not played: the example whose language gives no
// notes. Its sets are opened by each road, in turn with a Glicol set, and read; and the music goes on.
func TestSetsOfAModuleThatIsNotPlayedOpenedInTurn(t *testing.T) {
	if testing.Short() {
		t.Skip("a module is built and compiled")
	}
	chosen.Start = 10 * time.Minute
	t.Cleanup(func() { chosen.Start = 0 })
	a, goes := playingApp(t)
	if _, err := modules.Add(modules.Dir(), knocktest.Module(t), false); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(in("doors.knock"), []byte(knocktest.Set), 0o644)
	a.loadSet("night")
	a.eval(true)
	goes("the first set", func() bool { return a.seq.Running() && heard(a) == "bass" })
	a.setlist = []string{"night", "doors.knock"}
	first := a.lastRunID
	for turn := range 20 {
		switch turn % 3 {
		case 0:
			a.loadSet("doors.knock")
		case 1:
			a.live = 0
			a.liveStep(1)
		case 2:
			a.openStateFile(in("doors.knock.state"))
		}
		for a.setFile != in("doors.knock") { // its reader is loaded beside the keys, the first time
			select {
			case fn := <-a.uiDo:
				fn()
			case <-time.After(5 * time.Minute):
				t.Fatal("it is not opened")
			}
		}
		if turn == 0 { // the state the third road opens
			askAndEnter(t, a, ctrlS)
		}
		var parts []string
		for _, p := range a.song().Parts {
			parts = append(parts, p.Name)
		}
		if strings.Join(parts, " ") != "front back" || a.tongue().name != "knock" {
			t.Fatalf("turn %d: its parts are %q, in %s", turn, parts, a.tongue().name)
		}
		if a.eval(true); !a.statusErr || !strings.Contains(a.status, "its sets can be read, and not played") {
			t.Fatalf("turn %d: run, it says %q", turn, a.status)
		}
		a.loadSet("night")
		if a.eng.Render(4800); !a.seq.Running() || heard(a) != "bass" || a.lastRunID != first || a.statusErr {
			t.Fatalf("turn %d: the music did not go on: %q, %s", turn, heard(a), a.status)
		}
	}
}

// A module that is both a language and effects, whose language runs in its
// helper: a set in it is opened and played, in turn with a Glicol set, and a
// mistake in it leaves the music alone.
func TestASetOfALanguageInAHelperIsPlayed(t *testing.T) {
	if testing.Short() {
		t.Skip("a module is built")
	}
	a, goes := playingApp(t)
	if _, err := modules.Add(modules.Dir(), knocktest.Both(t), false); err != nil {
		t.Fatal(err)
	}
	const set = "tempo 96\n\nlead:\n  play 60 for 0.5\n  rest 1\n\nkick:\n  hit bd\n  rest 1\n"
	os.WriteFile(in("canon.rounds"), []byte(set), 0o644)
	os.WriteFile(in("wrong.rounds"), []byte(set+"\nside:\n  what\n"), 0o644)
	open := func(name string) {
		t.Helper()
		a.loadSet(name)
		for a.setFile != in(name) { // its helper is started beside the keys, the first time
			select {
			case fn := <-a.uiDo:
				fn()
			case <-time.After(time.Minute):
				t.Fatalf("%s is not opened: %s", name, a.status)
			}
		}
	}
	for turn := range 3 {
		a.loadSet("night")
		a.eval(true)
		goes("the set in Glicol", func() bool { return a.seq.Language() == chosen.Name && a.seq.Running() && heard(a) == "bass" })
		open("canon.rounds")
		a.eval(true)
		goes("the set in the helper", func() bool { return a.seq.Language() == "rounds" && a.seq.Running() && heard(a) == "lead kick" })
		if last := a.log[len(a.log)-1].Text; strings.Contains(last, "running lines") && strings.Contains(last, "next bar") {
			t.Errorf("turn %d: it begins at once, and is said to begin otherwise: %q", turn, last)
		}
		if a.eval(true); turn == 0 {
			goes("the same set again", func() bool {
				return slices.ContainsFunc(a.log, func(l logLine) bool { return strings.HasSuffix(l.Text, " as rounds takes it") })
			})
		}
		if a.eng.BPM() != 96 || a.statusErr {
			t.Fatalf("turn %d: at %g: %s", turn, a.eng.BPM(), a.status)
		}
		open("wrong.rounds")
		a.eval(true)
		goes("a mistake", func() bool { return len(a.errs) > 0 })
		if a.errs[0].Line != 11 || !a.seq.Running() || heard(a) != "lead kick" {
			t.Errorf("turn %d: a set with a mistake: %v, and %q plays: %s", turn, a.errs, heard(a), a.status)
		}
	}
}

// Which set each run is of: a file opened again is the set it was, whatever was
// saved or opened between, and what is run again is of the set it was run as.
func TestWhichSetARunIsOf(t *testing.T) {
	a, _ := playingApp(t)
	open := func(name string) int {
		t.Helper()
		if a.loadSet(name); a.statusErr {
			t.Fatal(a.status)
		}
		a.eval(true)
		if a.lastRunSet != a.which {
			t.Errorf("%s is %d, and is run as %d", name, a.which, a.lastRunSet)
		}
		return a.which
	}
	night, door := open("night"), open("door.taps")
	if night == door {
		t.Error("two sets are one")
	}
	if again := open("night"); again != night {
		t.Error("a file opened again is another set")
	}
	a.saveSet("later")
	if a.statusErr || a.which != night {
		t.Errorf("saved under another name, it is another set: %s", a.status)
	}
	if open("later") != night {
		t.Error("the file it was saved in is another set")
	}
	if a.loadSet("night"); a.which == night {
		t.Error("the file it was saved in before is the same set")
	}
	open("later")
	if a.loadSet("night"); !a.runAgain() || a.lastRunSet != night || a.which == night {
		t.Errorf("what plays, run again, is of set %d, and %d is open", a.lastRunSet, a.which)
	}
	if a.newSet(); a.which == night || a.which == door {
		t.Error("a new set is one there was")
	}
}

// A file is the set it was as long as its text is what was last run, or it is
// taken in as it plays; opened with another text it is another set.
func TestAFileWithAnotherTextIsAnotherSet(t *testing.T) {
	a, _ := playingApp(t)
	open := func(name string) int {
		t.Helper()
		if a.loadSet(name); a.statusErr {
			t.Fatal(a.status)
		}
		return a.which
	}
	night := open("night")
	a.eval(true)
	if open("night") != night {
		t.Error("opened again, it is another set")
	}
	file := a.setFile
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(glicolSet + "// changed\n")
	a.takeSetFromDisk(glicolSet + "// changed\n")
	if a.eval(true); a.which != night || open("night") != night {
		t.Error("changed as it is open, and taken in, it is another set")
	}
	if open("door.taps") == night {
		t.Error("two sets are one")
	}
	write(glicolSet + "// changed again\n")
	again := open("night")
	if again == night {
		t.Error("with a text that was not run it is the same set")
	}
	a.eval(true)
	if open("night") != again {
		t.Error("run, and opened again, it is another set")
	}
}
