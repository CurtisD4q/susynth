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
	if !unsaved || c.Kind != codeKind || c.Title != "the set groove" || !strings.Contains(string(c.Work), "live_loop :bass") {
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
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	a := testApp()
	if r := a.recovery(Options{NoRecovery: true}); r != nil {
		t.Fatal("on with -no-recovery")
	}
	r := a.recovery(Options{})
	if r == nil || r.Store.Dir != filepath.Join(state, "susynth-sonicpi", "recovery") || r.Work == nil || r.Restore[codeKind] == nil {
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
