package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// withoutGlicol is set in the program that TestTheEditorWithoutGlicol starts: this
// one again, with another language added and no Glicol.
const withoutGlicol = "SUSYNTH_TEST_WITHOUT_GLICOL"

// The editor opens with whichever language there is: a set in it is opened and
// played, a new one is in it, and one of Glicol's says which module plays it.
func TestTheEditorWithoutGlicol(t *testing.T) {
	if testing.Short() {
		t.Skip("a module is built")
	}
	if os.Getenv(withoutGlicol) == "" {
		dir := t.TempDir()
		if _, err := modules.Add(filepath.Join(dir, "data", "modules"), knocktest.Both(t), false); err != nil {
			t.Fatal(err)
		}
		c := exec.Command(os.Args[0], "-test.run=^TestTheEditorWithoutGlicol$", "-test.v")
		c.Env = append(os.Environ(), withoutGlicol+"=1", chosen.Env+"=module", "SUSYNTH_DATA="+filepath.Join(dir, "data"),
			"SUSYNTH_CONFIG="+filepath.Join(dir, "config"), "SUSYNTH_CACHE="+filepath.Join(dir, "cache"))
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	if l := chosen.Else(); chosen.Why() == nil || l == nil || l.Name != "rounds" {
		t.Fatalf("there is %v, and %v", chosen.Why(), l)
	}
	a := testApp()
	a.uiDo, a.laterMsgs = make(chan func(), 64), make(chan laterMsg, 8)
	a.eng.Stop()
	a.seq = live.New(a.eng, "")
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); a.seq.Close() })
	a.seq.Start(ctx)
	until := func(what string, is func() bool) {
		t.Helper()
		for end := time.Now().Add(time.Minute); !is(); {
			select {
			case fn := <-a.uiDo:
				fn()
			case <-time.After(time.Millisecond):
				a.pollSeq()
				a.eng.Render(480)
			}
			if time.Now().After(end) {
				t.Fatalf("not within a minute: %s; it says %q", what, a.status)
			}
		}
	}
	if <-a.seq.Ready(); a.seq.Err() != nil {
		t.Fatal(a.seq.Err())
	}
	dir := t.TempDir()
	song, night := filepath.Join(dir, "canon.rounds"), filepath.Join(dir, "night.glicol")
	write(t, song, "tempo 96\n\nlead:\n  play 60 for 0.5\n  rest 1\n")
	write(t, night, "o: sin 440\n")

	a.loadInitial(Options{File: night}, true)
	until("what is typed is in the language there is", func() bool { return a.tongue().name == "rounds" })
	if !strings.Contains(a.status, "night.glicol is a Glicol set") {
		t.Errorf("of the set it was started with it says %q", a.status)
	}
	a.loadInitial(Options{}, true)
	until("a new set, in the language there is", func() bool { return a.tongue().name == "rounds" })
	a.loadSet(song)
	until("it is opened", func() bool { return a.setFile == song })
	a.eval(true)
	until("it plays", func() bool { return a.seq.Running() && a.seq.Language() == "rounds" })
	a.loadSet(night)
	if a.setFile != song || !a.statusErr || !strings.Contains(a.status, "night.glicol is a Glicol set, and the glicol module, which plays .glicol sets, is not added") {
		t.Errorf("a Glicol set: %q is open, and it says %q", a.setFile, a.status)
	}
	if a.newSet(); a.tongue().name != "rounds" || a.statusErr {
		t.Errorf("a new set is in %s: %s", a.tongue().name, a.status)
	}
}
