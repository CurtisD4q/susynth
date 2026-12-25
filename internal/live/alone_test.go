package live

import (
	"math"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// One chain run alone (lang.PartMover's Alone) is the only one that changes: the
// others play on as they were, though the editor has them otherwise. From
// silence, it is the only one that plays.
func TestOneChainRunAloneIsTheOnlyOneThatChanges(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	before := "a: sin 440 >> mul 0.1\nb: sin 313 >> mul 0.1\n"
	now := "a: sin 440 >> mul 0.3\nb: sin 313\n  >> mul 0.3\nc: sin 880 >> mul 0.3\n"
	s.Run(before, 1)
	if p := peak(play(s, 1)[engine.SampleRate:]); math.Abs(p-0.2) > 0.02 {
		t.Fatalf("both as written: peak %v, want 0.2", p)
	}
	mover, ok := lang.As[lang.PartMover](glicoltest.Lang())
	if !ok {
		t.Fatal("Glicol moves no parts")
	}
	code, _, ok := mover.Alone(now, before, "a")
	if !ok {
		t.Fatal("a cannot be run alone")
	}
	s.Run(code, 2)
	out := play(s, 1)
	for _, n := range s.Notes() {
		if n.Kind == "err" || n.Warn {
			t.Errorf("line %d: %s", n.Line, n.Text)
		}
	}
	if p := peak(out[engine.SampleRate:]); math.Abs(p-0.4) > 0.03 {
		t.Errorf("a alone: peak %v, want 0.4 (a at 0.3, b still at 0.1, c not begun)", p)
	}
	if got := strings.Join(trackNames(s.Eng), " "); got != "a b" {
		t.Errorf("tracks %q, want a and b", got)
	}

	// then b alone, which has more lines now than it had
	code, _, _ = mover.Alone(now, code, "b")
	s.Run(code, 3)
	if p := peak(play(s, 1)[engine.SampleRate:]); math.Abs(p-0.6) > 0.04 {
		t.Errorf("then b alone: peak %v, want 0.6", p)
	}

	// from silence
	s.Stop(true)
	play(s, 0.5)
	code, _, _ = mover.Alone(now, "", "c")
	s.Run(code, 4)
	out = play(s, 1)
	if p := peak(out[engine.SampleRate:]); math.Abs(p-0.3) > 0.02 {
		t.Errorf("c from silence: peak %v, want 0.3", p)
	}
	playing := 0
	for _, tr := range s.Eng.Snapshot().Tracks {
		if tr.Loop {
			playing++
			if tr.Name != "c" {
				t.Errorf("%s plays, and only c was run", tr.Name)
			}
		}
	}
	if playing != 1 {
		t.Errorf("%d chains play, want c alone", playing)
	}
}
