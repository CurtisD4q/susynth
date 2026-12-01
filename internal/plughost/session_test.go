package plughost

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/susynth/susynth/internal/plugin"
)

func testSession(t *testing.T, cfg SessionConfig) (*Session, func() []string) {
	t.Helper()
	synth := buildTestSynth(t)
	exe, _ := os.Executable()
	var mu sync.Mutex
	var said []string
	cfg.Path = exe
	cfg.Env = []string{"PLUGHOST_TEST=1", "CLAP_PATH=" + filepath.Dir(synth), "HOME=" + t.TempDir()}
	cfg.Rate, cfg.MaxFrames = 48000, 480
	cfg.Log = func(text string, warn bool) {
		mu.Lock()
		said = append(said, text)
		mu.Unlock()
	}
	s := NewSession(cfg)
	t.Cleanup(s.Close)
	return s, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), said...)
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited too long for %s", what)
}

func peakOf(buf []float32) (p float64) {
	for _, v := range buf {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return p
}

// A plug-in plays through a Session with each event on its own frame, over
// shared memory and over text lines alike.
func TestSessionPlaysOnTheFrame(t *testing.T) {
	for _, noShm := range []bool{false, true} {
		s, _ := testSession(t, SessionConfig{Wait: true, NoShm: noShm})
		s.Want("test synth")
		if st := s.Status("Test Synth"); st != plugin.Ready {
			t.Fatalf("status %v: %v", st, s.Err("test synth"))
		}
		if (s.plug("test synth").mem != nil) == noShm {
			t.Fatalf("shared memory in use: %v, NoShm %v", !noShm, noShm)
		}
		s.Set("test synth", "gain", 0.8, 0)
		s.Note("test synth", true, 69, 1, 100)
		s.Tick(480)
		out := s.Out("test synth")
		if len(out) != 960 {
			t.Fatalf("%d samples", len(out))
		}
		if p := peakOf(out[:200]); p != 0 {
			t.Errorf("sound before the note's frame: %v", p)
		}
		if out[2*101] == 0 {
			t.Error("no sound right after the note's frame")
		}
		if p := peakOf(out); p < 0.75 || p > 0.81 {
			t.Errorf("peak %v, want the gain 0.8", p)
		}
		s.Note("test synth", false, 69, 0, 0)
		s.Tick(480)
		s.Tick(480)
		if p := peakOf(s.Out("test synth")); p != 0 {
			t.Errorf("sound after the note ended: %v", p)
		}
		s.Close()
	}
}

// A plug-in that crashes mid-set is started again with the parameters the
// set had given it; in between it is Pending, never Failed.
func TestSessionComesBackAfterACrash(t *testing.T) {
	s, said := testSession(t, SessionConfig{})
	s.Want("Test Synth")
	waitFor(t, "the plug-in to load", func() bool { return s.Status("test synth") == plugin.Ready })
	s.Set("test synth", "Gain", 0.25, 0)
	s.Tick(480)
	p := s.plug("test synth")
	p.lock <- struct{}{}
	p.h.Send("crash")
	<-p.lock
	waitFor(t, "the crash to be noticed", func() bool { return s.Status("test synth") != plugin.Ready })
	s.Tick(480) // a block while it is away: silent, and nothing hangs
	if s.Out("test synth") != nil {
		t.Error("a plug-in that is away should give no sound")
	}
	if s.Status("test synth") == plugin.Failed {
		t.Fatal("a crash is not a failure")
	}
	waitFor(t, "the plug-in to come back", func() bool { return s.Status("test synth") == plugin.Ready })
	s.Note("test synth", true, 60, 1, 0)
	var peak float64
	for i := 0; i < 4; i++ {
		s.Tick(480)
		time.Sleep(20 * time.Millisecond)
		peak = math.Max(peak, peakOf(s.Out("test synth")))
	}
	if peak < 0.22 || peak > 0.27 {
		t.Errorf("peak %v after the restart, want the gain 0.25 put back", peak)
	}
	waitFor(t, "the crash to be reported", func() bool { return strings.Contains(strings.Join(said(), "\n"), "crashed; it has been started again") })
}

func TestSessionFailsSoftly(t *testing.T) {
	s, said := testSession(t, SessionConfig{Wait: true})
	s.Want("No Such Synth")
	if s.Status("no such synth") != plugin.Failed {
		t.Fatal("a plug-in that is not installed should be Failed")
	}
	if !strings.Contains(strings.Join(said(), "\n"), `plug-in "No Such Synth": it is not installed`) {
		t.Errorf("said %q", said())
	}
	if s.Status("never asked for") != plugin.Failed {
		t.Error("a plug-in nobody wanted is Failed")
	}
	s.Note("no such synth", true, 60, 1, 0) // nothing to do, and no panic
	s.Tick(480)
	s.Want("test")
	if s.Status("test") != plugin.Ready {
		t.Fatalf("part of a name should find the one plug-in it fits: %v", s.Err("test"))
	}
	s.Set("test", "cutoff", 1, 0)
	s.Set("test", "gai", 1, 0)
	all := strings.Join(said(), "\n")
	if !strings.Contains(all, `has no control named "cutoff"; susynth plugins`) || !strings.Contains(all, `did you mean "Gain"?`) {
		t.Errorf("said %q", said())
	}
	if ps := s.Params("test"); len(ps) != 1 || ps[0].Name != "Gain" {
		t.Errorf("params %v", ps)
	}
}

func TestResolve(t *testing.T) {
	found := []plugin.Info{{ID: "a.b.surge", Name: "Surge XT"}, {ID: "a.b.fx", Name: "Surge XT Effects"}, {ID: "x.dexed", Name: "Dexed"}}
	for name, want := range map[string]string{"Surge XT": "a.b.surge", "surge xt": "a.b.surge", "x.dexed": "x.dexed", "dex": "x.dexed", "effects": "a.b.fx"} {
		if got, err := Resolve(found, name); err != nil || got.ID != want {
			t.Errorf("%q: %v %v, want %s", name, got.ID, err, want)
		}
	}
	if _, err := Resolve(found, "surge"); err == nil || !strings.Contains(err.Error(), "Surge XT, Surge XT Effects") {
		t.Errorf("an unclear name should list what it fits: %v", err)
	}
	if _, err := Resolve(found, "moog"); err == nil {
		t.Error("a name that fits nothing should fail")
	}
}

// One block there and back, with memory shared and without.
func BenchmarkTick(b *testing.B) {
	for _, mode := range []struct {
		name  string
		noShm bool
	}{{"shm", false}, {"lines", true}} {
		b.Run(mode.name, func(b *testing.B) {
			synth := buildTestSynth(b)
			exe, _ := os.Executable()
			s := NewSession(SessionConfig{Path: exe, Env: []string{"PLUGHOST_TEST=1", "CLAP_PATH=" + filepath.Dir(synth)}, Rate: 48000, MaxFrames: 480, Wait: true, NoShm: mode.noShm})
			defer s.Close()
			s.Want("test synth")
			if s.Status("test synth") != plugin.Ready {
				b.Fatal(s.Err("test synth"))
			}
			s.Note("test synth", true, 60, 1, 0)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.Tick(480)
			}
		})
	}
}
