package fxtest

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/fxhost"
	"github.com/CurtisD4q/susynth/internal/modsamples"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/fpu"
)

func helper(t *testing.T) *fxhost.Host {
	t.Helper()
	if !fxhost.Supported() {
		t.Skip("this system cannot run an effects helper")
	}
	path, dir, err := Helper()
	if dir != "" {
		t.Cleanup(func() { os.RemoveAll(dir) })
	}
	if err != nil {
		t.Fatal(err)
	}
	h, err := fxhost.Open(fxhost.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h
}

// The Sonic Pi module's helper is built from its own repository against
// the kit in this tree, and brings the effects susynth says it brings:
// what a set is told to add for an effect that is not here is right.
func TestTheSonicPiModuleBringsWhatSusynthSaysItDoes(t *testing.T) {
	h := helper(t)
	k, _ := modules.BringsEffect("reverb")
	if got := h.Names(); !slices.Equal(got, k.Effects) {
		t.Errorf("the module has\n%v\nand susynth says\n%v", got, k.Effects)
	}
	if h.DefaultMix("reverb") != 0.4 || h.DefaultMix("echo") != 1 {
		t.Errorf("mixes: reverb %v, echo %v", h.DefaultMix("reverb"), h.DefaultMix("echo"))
	}
}

// A reverb's tail in silence costs no more than the reverb with sound in
// it: the helper runs each effect with numbers too small to matter as
// zero, as susynth's own render threads run. (Left as they are, gverb's
// tail took twenty times as long.)
func TestASilentTailInTheHelperCostsNoMoreThanSound(t *testing.T) {
	if !fpu.Supported {
		t.Skip("this processor cannot be told to flush denormals")
	}
	h := helper(t)
	cost := func(noisy bool) time.Duration {
		f := h.New("gverb", 48000, nil)
		if f == nil {
			t.Fatal("no gverb")
		}
		defer fxhost.Free(f)
		in, out := make([]float32, 960), make([]float32, 960)
		in[0] = 1
		var took []time.Duration
		for i := 0; i < 2600; i++ {
			if noisy {
				for j := range in {
					in[j] = float32((i*31+j*17)%200-100) / 1000
				}
			}
			began := time.Now()
			f.Process(out, in)
			if i >= 2400 { // the last two seconds of 26
				took = append(took, time.Since(began))
			}
			in[0] = 0
		}
		// a quarter of the blocks took no longer than this: on a busy
		// machine a few that waited their turn are most of the sum
		slices.Sort(took)
		return took[len(took)/4]
	}
	if loud, quiet := cost(true), cost(false); quiet > 3*loud {
		t.Errorf("a silent tail took %v a block, the same with sound %v", quiet, loud)
	}
}

// The Glicol module brings no samples, and susynth knows of no module that
// does: nobody is told to add one for a sample.
func TestTheGlicolModuleBringsNoSamples(t *testing.T) {
	src, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	m, err := modules.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := m.Files[modsamples.Role]; ok {
		t.Errorf("it brings %+v", f)
	}
}
