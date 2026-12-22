package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A script rewrites the open set: it is taken in when nothing is unsaved,
// and asked about when something is.
func TestASetChangedOnDiskIsTakenIn(t *testing.T) {
	a := testApp()
	p := filepath.Join(t.TempDir(), "song.glicol")
	write := func(text string) {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		// a file written in the same instant with the same size is told apart by its time
		later := time.Now().Add(time.Duration(len(text)) * time.Second)
		_ = os.Chtimes(p, later, later)
	}
	write("a: sin 440\n")
	a.loadSet(p)
	text := func() string { return strings.TrimRight(a.ed.Text(), "\n") }
	tick := 0
	poll := func() { tick += 2; a.pollSet(time.Now().Add(time.Duration(tick) * soundEvery)) }
	poll()
	if text() != "a: sin 440" || a.dirty {
		t.Fatalf("%q", text())
	}
	write("a: sin 220\nb: sin 330\n")
	poll()
	if text() != "a: sin 220\nb: sin 330" || a.dirty || !said(a, "taken in") {
		t.Errorf("not taken in: %q, said %q", text(), lastSaid(a))
	}
	if !a.ed.Undo() || text() != "a: sin 440" {
		t.Error("^Z does not bring the set back")
	}
	a.ed.Redo()
	// with something unsaved: asked, and no is the answer Enter gives
	a.handleKey(key{kind: kRune, r: 'x'})
	mine := text()
	write("a: sin 110\n")
	poll()
	asked := func() bool { return a.prompt != nil && a.prompt.kind == "diskset" }
	if text() != mine || !asked() {
		t.Fatalf("asked? %v; text %q", asked(), text())
	}
	a.prompt = nil
	a.finishPrompt("diskset", "")
	if text() != mine || !strings.Contains(lastSaid(a), "kept what is here") {
		t.Errorf("%q, said %q", text(), lastSaid(a))
	}
	poll() // not asked again for the same file
	if asked() {
		t.Error("asked twice")
	}
	write("a: sin 55\n")
	poll()
	a.prompt = nil
	a.finishPrompt("diskset", "y")
	if text() != "a: sin 55" || a.dirty {
		t.Errorf("yes: %q", text())
	}
	// its own save is not a change
	a.handleKey(key{kind: kRune, r: 'y'})
	a.saveSet(p)
	poll()
	if asked() || strings.Contains(lastSaid(a), "taken in") {
		t.Errorf("its own save was taken for a change: %q", lastSaid(a))
	}
}
