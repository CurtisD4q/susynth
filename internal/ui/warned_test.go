package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/live"
)

// A comment line that cannot be done is said on the message row when the
// set is run, with its line, and the set plays: "running lines" does not
// cover it, and running it again says it again.
func TestACommentThatCannotBeDoneIsSaidWhenTheSetIsRun(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	a := testApp()
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.ed = newEditor("// bpm 120x\nkick: seq 60 60 >> bd 0.3\n")
	a.lineSnap = a.ed.Lines()
	for run := range 2 {
		a.status, a.statusAt = "", time.Time{} // some seconds on
		a.handleKey(key{kind: kEnter, alt: true})
		for wait := time.Now(); a.status == "" && time.Since(wait) < 5*time.Second; time.Sleep(5 * time.Millisecond) {
			a.pollSeq()
		}
		a.pollSeq()
		if !strings.HasPrefix(a.status, "line 1: a tempo is from 20 to 999: write // bpm 120") || a.statusErr {
			t.Errorf("run %d: the message row has %q (an error: %v)", run+1, a.status, a.statusErr)
		}
		if !a.seq.Running() || len(a.errs) != 0 {
			t.Errorf("run %d: it does not play: %+v", run+1, a.errs)
		}
	}
}

// Of several the first is shown, with how many more the log has. What the
// last run warned of does not cover what the person has just done; what is
// new does.
func TestWarningsAndTheMessageRow(t *testing.T) {
	a := testApp()
	a.warnRow([]string{"one", "two", "three"}, false)
	if a.status != "one (and 2 more: Alt+l shows the log)" {
		t.Errorf("three warnings: %q", a.status)
	}
	a.say("cutoff 440", false)
	a.warnRow([]string{"one"}, true)
	if a.status != "cutoff 440" {
		t.Errorf("a warning said before covers a nudge: %q", a.status)
	}
	a.warnRow([]string{"four"}, true)
	if a.status != "four" {
		t.Errorf("a new warning is not shown: %q", a.status)
	}
	a.warnRow(nil, false)
	if a.status != "four" {
		t.Errorf("no warnings clear the row: %q", a.status)
	}
}
