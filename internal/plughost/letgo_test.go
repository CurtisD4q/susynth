package plughost

import (
	"fmt"
	"maps"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/min-tools/helper"

	"github.com/CurtisD4q/susynth/internal/plugin"
)

func copyNamed(i int) string { return fmt.Sprintf("Test Synth#%d", i) }

// Plug-ins the code no longer names are kept, the last keepGone of them,
// and those that went before are let go: their helpers end.
func TestPluginsThatAreGoneAreLetGo(t *testing.T) {
	for _, wait := range []bool{true, false} {
		s, _ := testSession(t, SessionConfig{Wait: wait})
		var all []*plug
		for i := range keepGone + 4 {
			s.Want(copyNamed(i))
			all = append(all, s.plug(copyNamed(i)))
			s.Use([]string{copyNamed(i)}) // and the one before is gone, while it may still be loading
		}
		s.Use(nil)
		waitFor(t, "the first four to end", func() bool {
			for i, p := range all {
				if (i < 4) != (p.life.State() == plugin.Closed) || (i >= 4) != p.life.State().Sounding() {
					return false
				}
			}
			return true
		})
		waitFor(t, "their helpers to stop", func() bool {
			return !slices.ContainsFunc(all[:4], func(p *plug) bool { return p.h.State() == helper.Running })
		})
		if n := s.Names(); len(n) != keepGone || n[0] != copyNamed(4) {
			t.Errorf("wait %v: kept %q", wait, n)
		}
		s.Tick(480) // one that is let go is asked for nothing
		if s.Status(copyNamed(0)) != plugin.Failed || s.Out(copyNamed(0)) != nil {
			t.Error("one that is let go is not there")
		}
		// brought back, it is one of its own, and plays
		was := s.Serial(copyNamed(5))
		s.Want(copyNamed(0))
		s.Want(copyNamed(5))
		s.Use([]string{copyNamed(0), copyNamed(5)})
		waitFor(t, "it to load", func() bool { return s.Status(copyNamed(0)) == plugin.Ready })
		if s.Serial(copyNamed(5)) != was || s.plug(copyNamed(5)) != all[5] {
			t.Error("one that was kept is the same one")
		}
		if s.Serial(copyNamed(0)) == all[0].serial || peakPlaying(s, copyNamed(0)) == 0 {
			t.Error("one that was let go is loaded afresh, and plays")
		}
	}
}

// One that comes back while it is kept sounds as if it had never gone.
func TestAPluginThatIsKeptGoesOnTheSame(t *testing.T) {
	play := func(goes bool) (out []float32) {
		s, _ := testSession(t, SessionConfig{Wait: true})
		use := func(names ...string) {
			if goes {
				for _, n := range names {
					s.Want(n)
				}
				s.Use(names)
			}
		}
		s.Want("Test Synth")
		s.Set("Test Synth", "gain", 0.37, 0)
		for i := range 40 {
			switch i {
			case 3:
				s.Note("Test Synth", true, 64, 0.8, 17)
			case 10:
				use()
			case 15:
				use(copyNamed(1), copyNamed(2), copyNamed(3))
			case 20:
				use("Test Synth")
			case 30:
				s.Note("Test Synth", true, 71, 0.6, 5)
			}
			s.Tick(480)
			out = append(out, s.Out("Test Synth")...)
		}
		return out
	}
	stayed, came := play(false), play(true)
	if peakOf(stayed) == 0 || !slices.Equal(stayed, came) {
		t.Error("it does not sound as it did")
	}
}

// One that is held (its window is open, or it was changed by hand and not
// saved) is not let go, however many go after it, until it is no more.
func TestAHeldPluginIsNotLetGo(t *testing.T) {
	var held atomic.Bool
	held.Store(true)
	s, _ := testSession(t, SessionConfig{Wait: true, Held: func(name string) bool { return name == copyNamed(0) && held.Load() }})
	for i := range keepGone + 3 {
		s.Want(copyNamed(i))
	}
	s.Use(nil)
	if s.Status(copyNamed(0)) != plugin.Ready || s.Status(copyNamed(1)) != plugin.Failed || s.Status(copyNamed(2)) != plugin.Failed || len(s.Names()) != keepGone+1 {
		t.Fatalf("held: %q", s.Names())
	}
	held.Store(false)
	s.Use(nil)
	if s.Status(copyNamed(0)) != plugin.Failed || len(s.Names()) != keepGone {
		t.Errorf("no longer held: %q", s.Names())
	}
}

// A sound saved with the set is given back to a plug-in that was let go
// and comes back, as it was when it was saved last.
func TestALetGoPluginComesBackAsItWasSaved(t *testing.T) {
	s, _ := testSession(t, SessionConfig{Wait: true})
	s.Want("Test Synth")
	s.Set("Test Synth", "gain", 0.3, 0)
	s.Tick(480)
	s.Kept(s.Save())
	for i := range keepGone {
		s.Want(copyNamed(i))
	}
	s.Use(nil)
	if s.Status("Test Synth") != plugin.Failed {
		t.Fatal("it should have been let go")
	}
	for range 2 { // and the set is saved again meanwhile, as the editor does
		away := s.Away()
		all := s.Save()
		maps.Copy(all, away)
		if len(away) != 1 || len(away["Test Synth"].State) == 0 {
			t.Fatalf("away: %v", away)
		}
		s.Kept(all)
	}
	s.Want("Test Synth")
	s.Use([]string{"Test Synth"})
	if len(s.Away()) != 0 {
		t.Error("it is back, and is still away")
	}
	if p := peakPlaying(s, "Test Synth"); p < 0.29 || p > 0.31 {
		t.Errorf("peak %v, want the 0.3 it was saved with", p)
	}
}

// Blocks of sound go on while others are let go, and none is late for it.
func TestLettingGoDoesNotHoldUpTheSound(t *testing.T) {
	s, _ := testSession(t, SessionConfig{Late: 2 * time.Second})
	s.Want("Test Synth")
	for i := range 2 * keepGone {
		s.Want(copyNamed(i))
	}
	waitFor(t, "all to load", func() bool {
		return !slices.ContainsFunc(s.Plugs(), func(v PlugView) bool { return v.State != "ready" })
	})
	s.Note("Test Synth", true, 69, 1, 0)
	for i := range 60 {
		if i == 20 {
			s.Use([]string{"Test Synth"})
		}
		s.Tick(480)
		if peakOf(s.Out("Test Synth")) == 0 {
			t.Fatalf("block %d is silent", i)
		}
	}
	if _, late := s.Stats(); late != 0 {
		t.Errorf("%d blocks were late", late)
	}
}
