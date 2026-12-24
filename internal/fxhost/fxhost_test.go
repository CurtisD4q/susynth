package fxhost

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/fpu"
	"github.com/CurtisD4q/susynth/kit/fx"
	"github.com/CurtisD4q/susynth/kit/fxhelp"
)

var helperPath string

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

// signal is a block of sound that is not the same twice: a tone, noise,
// and silence in its second half so that what rings on is heard.
type signal struct {
	seed  uint32
	phase float64
}

func (s *signal) block(buf []float32, loud bool) {
	for i := 0; i+1 < len(buf); i += 2 {
		s.seed = s.seed*1664525 + 1013904223
		noise := float32(int32(s.seed>>8)&0xffff-0x8000) / 65536
		s.phase += 2 * math.Pi * 220 / 48000
		var x float32
		if loud {
			x = 0.5*float32(math.Sin(s.phase)) + 0.2*noise
		}
		buf[i], buf[i+1] = x, x*0.7
	}
}

// A helper's effect is the helper's: asked for by name, given its options
// as the set has them, and its sound is waited for and comes back whole.
func TestAnEffectOfAHelper(t *testing.T) {
	h, _ := open(t, 0)
	names := h.Names()
	if len(names) < 40 || names[0] > names[1] || h.DefaultMix("test_half") != 0.25 || h.DefaultMix("reverb") != 0.4 || h.DefaultMix("nothing") != 1 {
		t.Fatalf("names: %v", names)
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

// Every effect compiled into susynth, run in a helper, gives the sound it
// gives compiled in, bit for bit: the same blocks, the same options set
// on the way, and what rings on after the sound has stopped.
func TestEveryEffectThroughAHelperIsBitForBit(t *testing.T) {
	// as the engine's render threads run, and as the helper does
	defer fpu.NoDenormals()()
	h, _ := open(t, 0)
	// SUSYNTH_TEST_FX_HELPER names another helper to hold to the same: the
	// one a module was built into, before the effects leave susynth for it
	if other := os.Getenv("SUSYNTH_TEST_FX_HELPER"); other != "" {
		var err error
		if h, err = Open(Config{Path: other}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(h.Close)
		t.Logf("holding %s to the effects compiled in", other)
	}
	const blocks, frames = 120, 256
	for _, name := range (synth.Effects{}).Names() {
		opts := map[string]float64{"cutoff": 1800, "mix": 0.7, "phase": 0.2, "room": 0.6}
		here := map[string]float64{}
		for k, v := range opts {
			here[k] = v
		}
		synth.FXFromHz(here)
		direct := synth.NewFX(name, 48000, here)
		far := h.New(name, 48000, opts)
		if direct == nil || far == nil {
			t.Errorf("%s: made here %v, in the helper %v", name, direct != nil, far != nil)
			continue
		}
		var sa, sb signal
		in, a, b, key := make([]float32, 2*frames), make([]float32, 2*frames), make([]float32, 2*frames), make([]float32, 2*frames)
		for n := range blocks {
			sa.block(in, n < blocks/2)
			if n == blocks/4 { // an option changed while it plays
				change := map[string]float64{"cutoff": 600, "decay": 1.5}
				far.Set(change)
				hc := map[string]float64{"cutoff": 600, "decay": 1.5}
				synth.FXFromHz(hc)
				direct.Set(hc)
			}
			if n%3 == 0 {
				sb.block(key, true)
				if d, ok := direct.(fx.Keyed); ok {
					d.SetKey(key)
				}
				far.(fx.Keyed).SetKey(key)
			} else if d, ok := direct.(fx.Keyed); ok {
				d.SetKey(nil)
			}
			direct.Process(a, in)
			far.Process(b, in)
			for i := range a {
				if math.Float32bits(a[i]) != math.Float32bits(b[i]) {
					t.Errorf("%s: block %d, sample %d: here %v, through the helper %v", name, n, i, a[i], b[i])
					break
				}
			}
			if t.Failed() {
				break
			}
		}
		if direct.KillDelay() != far.KillDelay() {
			t.Errorf("%s lives on %v s here and %v s in the helper", name, direct.KillDelay(), far.KillDelay())
		}
		Free(far)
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
