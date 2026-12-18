package ui

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/live"
)

func lastSaid(a *App) string {
	if len(a.log) == 0 {
		return ""
	}
	return a.log[len(a.log)-1].Text
}

// said reports whether the log has a line with text in it.
func said(a *App, text string) bool {
	for _, l := range a.log {
		if strings.Contains(l.Text, text) {
			return true
		}
	}
	return false
}

// Alt+e gives Glicol the cursor's chain as it is now and the others as
// they were last run; from silence, the cursor's chain alone.
func TestAltERunsTheCursorsChainAlone(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	a := testApp()
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.ed = newEditor("// two chains\nkick: seq 60 60 >> bd 0.3\nbass: seq 36 _ >> sawsynth 0.01 0.2\n  >> mul ~amp\n~amp: sig 0.3\n")
	a.lineSnap = a.ed.Lines()
	altE := key{kind: kRune, r: 'e', alt: true}

	// the cursor in no chain
	a.handleKey(altE)
	if a.seq.Running() || !strings.Contains(lastSaid(a), "put the cursor in a chain") {
		t.Fatalf("in no chain: %q", lastSaid(a))
	}

	// from silence: the bass, and the ~amp it uses, and no kick
	a.ed.row = 3
	a.handleKey(altE)
	a.pollSeq()
	if !a.seq.Running() || len(a.errs) != 0 {
		t.Fatalf("the bass alone did not run: %+v", a.errs)
	}
	if strings.Contains(a.lastRunText, "kick:") || !strings.Contains(a.lastRunText, "bass: seq 36") || !strings.Contains(a.lastRunText, "~amp: sig 0.3") {
		t.Errorf("Glicol was given\n%s", a.lastRunText)
	}
	if !said(a, "bass (with ~amp) runs alone") {
		t.Errorf("it says %q", lastSaid(a))
	}

	// everything, then both edited, and the kick alone
	a.handleKey(key{kind: kEnter, alt: true})
	a.pollSeq()
	text := strings.Replace(a.ed.Text(), "seq 60 60", "seq 60 60 60 60", 1)
	text = strings.Replace(text, "seq 36 _", "seq 36 39", 1)
	a.ed.SetText(text)
	a.ed.row = 1
	a.edited()
	a.handleKey(altE)
	a.pollSeq()
	if len(a.errs) != 0 {
		t.Fatalf("the kick alone: %+v", a.errs)
	}
	if !strings.Contains(a.lastRunText, "seq 60 60 60 60") || !strings.Contains(a.lastRunText, "seq 36 _") || strings.Contains(a.lastRunText, "seq 36 39") {
		t.Errorf("Glicol was given\n%s", a.lastRunText)
	}
	if !said(a, "kick runs as it is now; the other chains play on as they were") {
		t.Errorf("it says %q", lastSaid(a))
	}
	if a.ed.Text() != text {
		t.Error("running a chain alone changed the editor's text")
	}
	// the lines Glicol has are the editor's lines, by number
	given := strings.Split(a.lastRunText, "\n")
	for i, l := range a.ed.Lines() {
		if i != 2 && given[i] != l {
			t.Errorf("line %d: Glicol has %q, the editor %q", i+1, given[i], l)
		}
	}

	// what cannot be cut
	a.ed.SetText("a: sin 440; b: sin 220")
	a.handleKey(altE)
	if !strings.Contains(lastSaid(a), "cannot be run alone") {
		t.Errorf("it says %q", lastSaid(a))
	}
}

// Alt+S solos the cursor's chain, and no other; again, it clears the solo.
func TestAltSSolosTheCursorsChain(t *testing.T) {
	a := testApp()
	altS := key{kind: kRune, r: 'S', alt: true}
	solos := func() string {
		var out []string
		for _, tr := range a.eng.Snapshot().Tracks {
			if tr.Solo {
				out = append(out, tr.Name)
			}
		}
		return strings.Join(out, " ")
	}
	a.ed.row = 0 // a comment
	a.handleKey(altS)
	if solos() != "" || !strings.Contains(lastSaid(a), "put the cursor in a chain") {
		t.Fatalf("in no chain: %q solo, %q", solos(), lastSaid(a))
	}
	a.ed.row = 2 // in the bass
	a.handleKey(altS)
	if solos() != "bass" {
		t.Fatalf("solo: %q", solos())
	}
	a.handleKey(altS)
	if solos() != "" || lastSaid(a) != "solo cleared" {
		t.Fatalf("again: %q solo, %q", solos(), lastSaid(a))
	}
	// another track soloed before: the cursor's takes its place
	for _, tr := range a.eng.Snapshot().Tracks {
		if tr.Name == "drums" {
			a.eng.SetSolo(tr.ID)
		}
	}
	a.handleKey(altS)
	if solos() != "bass" {
		t.Fatalf("after the drums: %q", solos())
	}
	// a chain that is not playing
	a.ed.SetText("lead: sin 440")
	a.handleKey(altS)
	if solos() != "bass" || !strings.Contains(lastSaid(a), "is not playing") {
		t.Errorf("not playing: %q solo, %q", solos(), lastSaid(a))
	}
}
