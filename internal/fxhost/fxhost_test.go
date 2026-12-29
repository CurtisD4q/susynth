package fxhost

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
)

var helperPath, badPath string

func TestMain(m *testing.M) {
	if !Supported() {
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "fxhost")
	if err != nil {
		panic(err)
	}
	helperPath = filepath.Join(dir, "testhelper")
	if b, err := exec.Command("go", "build", "-o", helperPath, "./testdata/testhelper").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building the test helper: %v\n%s", err, b)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	badPath = filepath.Join(dir, "badhelper")
	if b, err := exec.Command("go", "build", "-o", badPath, "./testdata/badhelper").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building the bad helper: %v\n%s", err, b)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type logs struct {
	sync.Mutex
	lines []string
}

func (l *logs) log(_ bool, text string) {
	l.Lock()
	l.lines = append(l.lines, text)
	l.Unlock()
}

func (l *logs) has(part string) bool {
	l.Lock()
	defer l.Unlock()
	return strings.Contains(strings.Join(l.lines, "\n"), part)
}

func open(t *testing.T, wait time.Duration) (*Host, *logs) {
	t.Helper()
	l := &logs{}
	h, err := Open(Config{Path: helperPath, Name: "the test effects", Wait: wait, Log: l.log})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h, l
}

// A helper's effect is the helper's: asked for by name, given its options
// as the set has them, and its sound is waited for and comes back whole.
func TestAnEffectOfAHelper(t *testing.T) {
	h, _ := open(t, 0)
	names := h.Names()
	if len(names) != 7 || names[0] != "test_crash" || names[4] != "test_key" || h.DefaultMix("test_half") != 0.25 || h.DefaultMix("nothing") != 1 {
		t.Fatalf("names: %v", names)
	}
	if half, key := fx.TimesOf(h, "test_half"), fx.TimesOf(h, "test_key"); !slices.Equal(half, []string{"hold"}) || !slices.Equal(key, fx.BeatTimes) {
		t.Errorf("the times of test_half are %q, and of test_key %q", half, key)
	}
	if h.New("nothing", 48000, nil) != nil {
		t.Fatal("an effect the helper has not was made")
	}
	u := h.New("test_half", 48000, map[string]float64{"hz": 250}) // the helper's own rule makes this gain 0.25
	if u == nil {
		t.Fatal("not made")
	}
	defer Free(u)
	if u.KillDelay() != 2.5 {
		t.Errorf("it lives on %v s", u.KillDelay())
	}
	in := []float32{0.8, -0.4, 0.2, 0}
	out := make([]float32, 4)
	u.Process(out, in)
	if out[0] != 0.2 || out[1] != -0.1 || out[2] != 0.05 || out[3] != 0 {
		t.Errorf("at a quarter: %v", out)
	}
	u.Set(map[string]float64{"gain": 2})
	u.Process(out, in)
	if out[0] != 1.6 || u.KillDelay() != 20 {
		t.Errorf("after set: %v, lives on %v", out, u.KillDelay())
	}
	// more sound than one block holds is handed over in pieces
	long := make([]float32, 2*(2*fxhelp.MaxFrames+100))
	for i := range long {
		long[i] = float32(i%100) / 100
	}
	got := make([]float32, len(long))
	u.Process(got, long)
	for i := range long {
		if got[i] != 2*long[i] {
			t.Fatalf("sample %d of a long stretch: %v, want %v", i, got[i], 2*long[i])
		}
	}
	// a sidechain is for the next block only
	k := h.New("test_key", 48000, nil)
	defer Free(k)
	key := []float32{0.1, 0.2, 0.3, 0.4}
	k.(fx.Keyed).SetKey(key)
	k.Process(out, in)
	if out[0] != 0.1 || out[3] != 0.4 {
		t.Errorf("with a sidechain: %v", out)
	}
	k.Process(out, in)
	if out[0] != 0 || out[3] != 0 {
		t.Errorf("the sidechain was kept for a second block: %v", out)
	}
}

// A helper that stops is started again, and its effects are made again
// with the options they had; while it is gone the sound goes by unchanged.
func TestAHelperThatStopsIsStartedAgain(t *testing.T) {
	h, l := open(t, 0)
	half := h.New("test_half", 48000, map[string]float64{"gain": 0.5})
	half.Set(map[string]float64{"gain": 3})
	crash := h.New("test_crash", 48000, nil)
	in, out := []float32{0.5, 0.25}, make([]float32, 2)
	start := time.Now()
	crash.Process(out, in) // ends the helper
	if out[0] != 0.5 || time.Since(start) > time.Second {
		t.Errorf("as the helper stopped: %v after %v", out, time.Since(start))
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		half.Process(out, in)
		if out[0] == 1.5 {
			break // made again, with the gain it was set to
		}
		if out[0] != 0.5 {
			t.Fatalf("while the helper was gone: %v", out)
		}
		if time.Now().After(deadline) {
			t.Fatal("the effect was not made again")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !l.has("stopped and was started again") {
		t.Errorf("nothing was said: %v", l.lines)
	}
}

// A helper that writes a line that is none of the protocol's is ended and started
// again, as one of a language or of voices is, and the person is told why.
func TestAHelperThatWritesAnotherLineIsStartedAgain(t *testing.T) {
	h, l := open(t, 0)
	half := h.New("test_half", 48000, map[string]float64{"gain": 3})
	in, out := []float32{0.5, 0.25}, make([]float32, 2)
	h.New("test_line", 48000, nil).Process(out, in)
	for until := time.Now().Add(20 * time.Second); !l.has("the test effects wrote a line that is none of susynth-fx's: the program was ended and started again"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatalf("said %q", l.lines)
		}
	}
	for until := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if half.Process(out, in); out[0] == 1.5 {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("the effect was not made again: %v", out)
		}
	}
}

// A helper that hangs is ended and started again, and its effects are made
// again with the options they had. It is waited for once, by one effect. One
// that hangs again and again is let be.
func TestAHelperThatHangsIsStartedAgain(t *testing.T) {
	h, l := open(t, time.Second)
	half := h.New("test_half", 48000, map[string]float64{"gain": 0.5})
	half.Set(map[string]float64{"gain": 3})
	in, out := []float32{0.5, 0.25}, make([]float32, 2)
	freeze := func() {
		t.Helper()
		var f fx.Unit
		for until := time.Now().Add(10 * time.Second); f == nil; time.Sleep(10 * time.Millisecond) {
			if f = h.New("test_freeze", 48000, nil); time.Now().After(until) {
				t.Fatal("no effect to freeze it with")
			}
		}
		defer Free(f)
		start := time.Now()
		f.Process(out, in)
		if took := time.Since(start); out[0] != 0.5 || took > 2*time.Second {
			t.Errorf("as it hung: %v after %v", out, took)
		}
		if gave := f.(*unit).Unanswered(); gave < 500*time.Millisecond || f.(*unit).Unanswered() != 0 {
			t.Errorf("it waited %v for no answer", gave)
		}
		start = time.Now()
		if half.Process(out, in); time.Since(start) > 500*time.Millisecond {
			t.Errorf("another effect waited too: %v", time.Since(start))
		}
	}
	for n := range mostHung {
		freeze()
		for until := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if half.Process(out, in); out[0] == 1.5 {
				break
			}
			if out[0] != 0.5 || time.Now().After(until) {
				t.Fatalf("the effect was not made again: %v, said %v", out, l.lines)
			}
		}
		l.Lock()
		said := strings.Count(strings.Join(l.lines, "\n"), "did not answer: the program was ended and started again")
		l.Unlock()
		if said != n+1 {
			t.Errorf("said %d times, want %d: %v", said, n+1, l.lines)
		}
	}
	freeze()
	for until := time.Now().Add(10 * time.Second); !l.has("again and again: the program is ended and not started again"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatalf("it is not said that it is let be: %v", l.lines)
		}
	}
	if half.Process(out, in); out[0] != 0.5 {
		t.Errorf("with no helper: %v", out)
	}
}

// An effect that answers after its time is heard again once it has, as it
// is set by then, and its helper is not ended for it.
func TestAnEffectThatIsLateComesBack(t *testing.T) {
	h, l := open(t, 300*time.Millisecond)
	late := h.New("test_late", 48000, map[string]float64{"gain": 2})
	in, out := []float32{0.5, 0.25}, make([]float32, 2)
	if late.Process(out, in); out[0] != 0.5 {
		t.Errorf("before it answered: %v", out)
	}
	late.Set(map[string]float64{"gain": 4})
	for until := time.Now().Add(10 * time.Second); out[0] != 2; time.Sleep(20 * time.Millisecond) {
		if late.Process(out, in); out[0] != 2 && out[0] != 0.5 || time.Now().After(until) {
			t.Fatalf("it is at %v", out)
		}
	}
	if l.has("started again") {
		t.Errorf("said: %v", l.lines)
	}
}

// The memory an effect shares with its helper has no file once both have it
// open, in a helper started again too: nothing is left to take away when
// susynth ends.
func TestTheSharedMemoryHasNoFile(t *testing.T) {
	h, _ := open(t, 0)
	half := h.New("test_half", 48000, map[string]float64{"gain": 0.5}).(*unit)
	in, out := []float32{0.5, 0.25}, make([]float32, 2)
	check := func(when string) {
		t.Helper()
		if to, err := os.Readlink(half.reg.Path); err == nil && strings.Contains(to, "memfd:") {
			t.Errorf("%s: %s is there (%s)", when, half.reg.Path, to)
		} else if _, err := os.Stat(half.reg.Path); err == nil && !strings.HasPrefix(half.reg.Path, "/proc/") {
			t.Errorf("%s: %s is there", when, half.reg.Path)
		}
		if half.Process(out, in); out[0] != 0.25 {
			t.Errorf("%s: %v", when, out)
		}
	}
	check("a new effect")
	first := half.reg
	h.New("test_crash", 48000, nil).Process(out, in) // ends the helper
	for until := time.Now().Add(10 * time.Second); half.reg == first; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("the effect was not made again")
		}
		half.Process(out, in)
	}
	check("made again")
	half.Free()
	if half.KillDelay() != 0 {
		t.Error("an effect that was let go lives on")
	}
}

// Where there is no memory to share, that is said once, and the effect is
// there as soon as there is some.
func TestNoMemoryToShareIsSaidOnce(t *testing.T) {
	h, l := open(t, 0)
	defer func() { shareMem = beside.Share }()
	shareMem = func(string, int) (*beside.Region, error) { return nil, errors.New("none left") }
	for range 50 {
		if h.New("test_half", 48000, nil) != nil {
			t.Fatal("an effect with no memory")
		}
	}
	l.Lock()
	said := strings.Count(strings.Join(l.lines, "\n"), "none left")
	l.Unlock()
	if said != 1 {
		t.Errorf("said %d times", said)
	}
	shareMem = beside.Share
	if h.New("test_half", 48000, nil) == nil {
		t.Error("no effect though there is memory again")
	}
}

// An effect that does not answer in time is waited for once, and the
// sound goes by it from then on; the others are not held up after that.
func TestAnEffectThatDoesNotAnswer(t *testing.T) {
	h, l := open(t, 300*time.Millisecond)
	hang := h.New("test_hang", 48000, nil)
	in, out := []float32{0.5, 0.25}, make([]float32, 2)
	start := time.Now()
	hang.Process(out, in)
	if took := time.Since(start); out[0] != 0.5 || took < 250*time.Millisecond || took > 3*time.Second {
		t.Errorf("the first block: %v after %v", out, took)
	}
	start = time.Now()
	hang.Process(out, in)
	if took := time.Since(start); out[0] != 0.5 || took > 100*time.Millisecond {
		t.Errorf("it was waited for again: %v", took)
	}
	if !l.has("test_hang did not answer in time") {
		t.Errorf("nothing was said: %v", l.lines)
	}
	half := h.New("test_half", 48000, nil)
	half.Process(out, in)
	if out[0] != 0.25 {
		t.Errorf("another effect of the same helper: %v", out)
	}
}

// What is not an effects helper is not opened.
func TestWhatIsNoHelperIsNotOpened(t *testing.T) {
	if _, err := Open(Config{Path: filepath.Join(t.TempDir(), "nothing")}); err == nil {
		t.Error("opened nothing")
	}
	if echo, err := exec.LookPath("echo"); err == nil {
		if _, err := Open(Config{Path: echo}); err == nil {
			t.Error("a program that does not greet was opened")
		}
	}
}

// BenchmarkABlockThroughAHelper is what handing one block of 256 frames
// to a helper and back costs, beside the effect's own work.
func BenchmarkABlockThroughAHelper(b *testing.B) {
	h, err := Open(Config{Path: helperPath})
	if err != nil {
		b.Fatal(err)
	}
	defer h.Close()
	u := h.New("test_half", 48000, nil)
	defer Free(u)
	in, out := make([]float32, 512), make([]float32, 512)
	for b.Loop() {
		u.Process(out, in)
	}
}
