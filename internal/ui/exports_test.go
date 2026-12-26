package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/live"
)

// Exports that are being written when susynth closes are stopped and waited
// for, so that each takes away what it has written; one that does not end
// is not waited for longer than was said.
func TestExportsAreStoppedAndWaitedFor(t *testing.T) {
	var x exports
	x.end(time.Second) // none was begun: nothing to do
	if x.writing() {
		t.Fatal("writing, and none was begun")
	}
	cleared := make(chan struct{})
	for range 2 {
		ctx, done := x.begin()
		go func() {
			<-ctx.Done()
			time.Sleep(50 * time.Millisecond) // clearing up
			cleared <- struct{}{}
			done()
		}()
	}
	if !x.writing() {
		t.Fatal("two were begun, and none is being written")
	}
	go x.end(10 * time.Second)
	for range 2 {
		select {
		case <-cleared:
		case <-time.After(5 * time.Second):
			t.Fatal("an export was not stopped")
		}
	}
	for range 200 {
		if !x.writing() {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if x.writing() {
		t.Error("both have ended, and one is said to be written still")
	}
	_, never := x.begin() // one that does not end
	defer never()
	began := time.Now()
	if x.end(100 * time.Millisecond); time.Since(began) > 3*time.Second {
		t.Errorf("waited %v for one that does not end", time.Since(began))
	}
}

// An export of sound that is still written when the editor closes is
// stopped: no file of it is left, hidden or not, and the editor does not
// wait for the song's hour to be rendered.
func TestAnExportIsStoppedWhenTheEditorCloses(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	a := stateApp(t)
	t.Setenv("SUSYNTH_CACHE", engineCache)
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.ed = newEditor("// bpm 120\n// master -14 lufs\ntone: sin 440 >> mul 0.4\n")
	a.lineSnap = a.ed.Lines()
	a.setName = "song"
	a.laterMsgs = make(chan laterMsg, 8)
	dir := t.TempDir()
	a.handleKey(key{kind: kRune, r: 'X', alt: true})
	a.prompt.buf = []rune(filepath.Join(dir, "take.wav"))
	a.handleKey(key{kind: kEnter})
	a.prompt.buf = []rune("3600")
	a.handleKey(key{kind: kEnter})
	for range 400 { // until it writes
		if there, _ := filepath.Glob(filepath.Join(dir, ".*-*")); len(there) > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !a.exports.writing() {
		t.Fatalf("no export is being written: %q", lastSaid(a))
	}
	began := time.Now()
	a.exports.end(10 * time.Second) // as shutdown does
	if took := time.Since(began); took > 5*time.Second || a.exports.writing() {
		t.Errorf("stopped, the export went on for %v (still written: %v)", took, a.exports.writing())
	}
	if all, _ := os.ReadDir(dir); len(all) != 0 {
		t.Errorf("left behind: %v", all)
	}
	select {
	case m := <-a.laterMsgs:
		if !strings.Contains(m.text, "stopped: nothing is written") {
			t.Errorf("it says %q", m.text)
		}
	case <-time.After(5 * time.Second):
		t.Error("nothing was said of the export")
	}
}
