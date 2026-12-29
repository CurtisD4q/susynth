package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/min-base/recovery"
)

func TestSnapshotAndRestoreCode(t *testing.T) {
	a := testApp()
	a.setName = "groove"
	if _, unsaved := a.snapshotCode(); unsaved {
		t.Fatal("saved code reported as unsaved")
	}
	a.dirty = true
	c, unsaved := a.snapshotCode()
	if !unsaved || c.Kind != codeKind || c.Title != "the set groove" || !strings.Contains(string(c.Work), "bass: saw 55") {
		t.Fatalf("%v %+v", unsaved, c)
	}

	b := testApp()
	b.errs = []codeErr{{}}
	if scr, err := b.restoreCode(c); err != nil || scr != nil {
		t.Fatalf("%v %v", scr, err)
	}
	if b.ed.Text() != a.ed.Text() || b.setName != "groove" || !b.dirty || b.errs != nil {
		t.Fatalf("not restored: %q %q dirty=%v", b.ed.Text(), b.setName, b.dirty)
	}
	if _, err := b.restoreCode(recovery.Copy{Kind: codeKind, Work: []byte("{oops")}); err == nil {
		t.Fatal("restored a damaged copy")
	}
}

func TestRecoveryOnAndOff(t *testing.T) {
	state, data := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	// whoever has a data folder of their own has their copies in it, and is offered no other's
	t.Setenv("SUSYNTH_DATA", data)
	if r := testApp().recovery(Options{}); r == nil || r.Store.Dir != filepath.Join(data, "recovery") {
		t.Fatalf("with a data folder: %+v", r)
	}
	t.Setenv("SUSYNTH_DATA", "")
	a := testApp()
	if r := a.recovery(Options{NoRecovery: true}); r != nil {
		t.Fatal("on with -no-recovery")
	}
	r := a.recovery(Options{})
	if r == nil || r.Store.Dir != filepath.Join(state, "susynth", "recovery") || r.Work == nil || r.Restore[codeKind] == nil {
		t.Fatalf("%+v", r)
	}
	// With recovery on Mint asks on quit, so the page does not ask too.
	a.rec = r
	if a.screen(pagePlay).CanLeave != nil {
		t.Fatal("CanLeave set with recovery on")
	}
	a.rec = nil
	if a.screen(pagePlay).CanLeave == nil {
		t.Fatal("no CanLeave with recovery off")
	}
	if a.app().Recovery != nil {
		t.Fatal("app has recovery while off")
	}
}

// A set given on the command line waits for the question about unsaved work, and that is
// what is said of it, not that its language takes a while.
func TestASetThatWaitsForTheQuestion(t *testing.T) {
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	a := testApp()
	a.rec = a.recovery(Options{})
	a.loading, a.status = "song.rounds", "opening"
	if a.sayAskedFirst(); a.status != "opening" {
		t.Errorf("with nothing to ask: %s", a.status)
	}
	s, err := a.rec.Store.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Save(recovery.Copy{Kind: codeKind, Work: []byte("{}")}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if a.sayAskedFirst(); !strings.Contains(a.status, "song.rounds opens once you have answered the question about unsaved work") {
		t.Errorf("with a question: %s", a.status)
	}
}

// Work that was taken back and saved is not offered again, however soon it was saved.
func TestWorkThatWasTakenBackAndSaved(t *testing.T) {
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	a := testApp()
	a.rec = a.recovery(Options{})
	a.dirty = true
	c, _ := a.snapshotCode()
	s, err := a.rec.Store.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Save(c); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := a.restoreCode(c); err != nil {
		t.Fatal(err)
	}
	if a.snapshotCode(); a.tookBack == "" {
		t.Fatal("the copy is gone before the work is saved")
	}
	a.dirty = false
	a.snapshotCode()
	if left, _ := a.rec.Store.List(); len(left) != 0 {
		t.Errorf("it is offered again: %+v", left)
	}
}
