package ui

import (
	"github.com/susynth/susynth-glicol/internal/live"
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
	poll := func() { // twice: a file is taken in once it has stopped changing
		for range 2 {
			tick += 2
			a.pollSet(time.Now().Add(time.Duration(tick) * soundEvery))
		}
	}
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

// While nothing on the screen moves by itself it is drawn a few times a
// second, not at the frame rate; a message, or a change to the code, is
// drawn at once.
func TestAnIdleScreenIsDrawnSeldom(t *testing.T) {
	a := testApp()
	a.eng.Stop() // the test app starts playing
	a.audioFail = make(chan error, 1)
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	s := a.screen(pagePlay)
	if a.poll(s) || s.Every != idleEvery {
		t.Errorf("idle: drawn every %v", s.Every)
	}
	a.say("hello", false)
	if a.poll(s) {
		t.Error("a message said before the poll is drawn by its key, not again")
	}
	a.laterMsgs = make(chan laterMsg, 2)
	a.later("done", false)
	if !a.poll(s) {
		t.Error("a message from a background job is not drawn")
	}
	a.learning = "track:bass"
	if !a.poll(s) || s.Every != a.frameEvery() {
		t.Errorf("waiting for a knob: drawn every %v", s.Every)
	}
}

// A set that plays is drawn at the frame rate.
func TestAPlayingScreenIsDrawnAtTheFrameRate(t *testing.T) {
	a := testApp()
	a.audioFail = make(chan error, 1)
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	s := a.screen(pagePlay)
	if !a.poll(s) || s.Every != a.frameEvery() {
		t.Errorf("playing: drawn every %v", s.Every)
	}
}

// Saving over a file a script has just written asks first; a file whose
// time alone changed is not asked about; and one still being written is
// left until it is whole.
func TestSavingOverAChangedFileAsks(t *testing.T) {
	a := testApp()
	p := filepath.Join(t.TempDir(), "song.glicol")
	n := 0
	write := func(text string) {
		n++
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, time.Now().Add(time.Duration(n)*time.Minute), time.Now().Add(time.Duration(n)*time.Minute))
	}
	disk := func() string { b, _ := os.ReadFile(p); return string(b) }
	write("a: sin 440\n")
	a.loadSet(p)
	a.handleKey(key{kind: kRune, r: 'x'})
	write("a: sin 440\n") // touched
	a.saveSet(p)
	if a.prompt != nil || !strings.HasPrefix(disk(), "xa:") {
		t.Fatalf("a touched file: asked %v, holds %q", a.prompt != nil, disk())
	}
	a.handleKey(key{kind: kRune, r: 'y'})
	write("a: sin 220\n")
	a.saveSet(p)
	if a.prompt == nil || a.prompt.kind != "diskset" || disk() != "a: sin 220\n" {
		t.Fatalf("a script's change was saved over: %q", disk())
	}
	a.prompt = nil
	a.finishPrompt("diskset", "n")
	a.saveSet(p)
	if !strings.HasPrefix(disk(), "xya:") {
		t.Errorf("after keeping mine: %q", disk())
	}
	// seen once, it is not taken in: it may be half written
	write("a: ")
	a.pollSet(time.Now().Add(time.Hour))
	if !strings.HasPrefix(a.ed.Text(), "xya:") {
		t.Errorf("half a file was taken in: %q", a.ed.Text())
	}
}
