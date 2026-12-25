package corpus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// soundFrom is what soundOf gives, of code played by another engine than
// the one the tests are run with: the same samples hashed the same way, the same
// notes, the same windows.
func soundFrom(t *testing.T, plays lang.Engine, code string) sound {
	t.Helper()
	var s sound
	all, played := sha256.New(), sha256.New()
	var buf [4]byte
	var sumL, sumR float64
	n := 0
	notes, err := live.RenderNotesWith(plays, engine.New(), testCache, code, soundSeconds, func(b []float32) error {
		for i := 0; i+1 < len(b); i += 2 {
			for _, x := range b[i : i+2] {
				if x != x {
					return fmt.Errorf("not a number in the sound")
				}
				s.peak = max(s.peak, x, -x)
				binary.LittleEndian.PutUint32(buf[:], math.Float32bits(x))
				all.Write(buf[:])
			}
			sumL += float64(b[i]) * float64(b[i])
			sumR += float64(b[i+1]) * float64(b[i+1])
			if n++; n == soundWindow {
				s.shape = append(s.shape, math.Sqrt(sumL/soundWindow), math.Sqrt(sumR/soundWindow))
				sumL, sumR, n = 0, 0, 0
			}
		}
		return nil
	}, func(at int64, ns []engine.ChainNote) {
		for _, c := range ns {
			fmt.Fprintf(played, "%d %s %g %s %g", at+int64(c.Frame), c.Chain, c.Note, c.Voice, c.Length)
			if c.Level > 0 {
				fmt.Fprintf(played, " %g", c.Level)
			}
			fmt.Fprintln(played)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	s.said = notes
	s.exact = hex.EncodeToString(all.Sum(nil))[:16]
	s.notes = hex.EncodeToString(played.Sum(nil))[:16]
	return s
}

// The Glicol module as it is given out, at the commit the tests are
// pinned to (internal/modtest): its engine files are built there, from
// the source beside them, and are not the files this program carries.
// Every set sounds from them, to the sample, as it is written down, and as
// it does from the Glicol the tests are run with. That is the same module,
// but for SUSYNTH_GLICOL: with it, this is two Glicols side by side.
func TestTheSoundOfEverySetIsTheSameFromTheModuleGivenOut(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each set, twice")
	}
	src, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	m, err := modules.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"reader", "expander", "engine", "engine-0-13-5", "samples"} {
		if m.Files[role].SHA256 == "" {
			t.Fatalf("the module at %s gives no sha256 for its %s", modtest.Glicol.Commit[:12], role)
		}
	}
	theSoundIsTheSameFrom(t, engineIn(t, src))
}

// engineIn is the engine of the Glicol module in a folder, as susynth
// has it when that module is its language.
func engineIn(t *testing.T, folder string) lang.Engine {
	t.Helper()
	chosen.Start = 10 * time.Minute // its reader is compiled first: slow under the race detector
	defer func() { chosen.Start = 0 }()
	run, err := chosen.FromFolder(folder, testCache)
	if err != nil {
		t.Fatal(err)
	}
	return run.Engine()
}

// theSoundIsTheSameFrom holds the sound of every set from an engine to
// the sound of the Glicol the tests are run with, and to what is written
// down.
func theSoundIsTheSameFrom(t *testing.T, plays lang.Engine) {
	t.Helper()
	names, code := soundSets(t)
	want := readSounds(t)
	if len(names) != len(want) || len(names) < 76 {
		t.Fatalf("%d sets, and %d written down", len(names), len(want))
	}
	same, other := 0, 0
	for _, n := range names {
		w, in, got := want[n], soundOf(t, code[n]), soundFrom(t, plays, code[n])
		// how far it is from what is written down, at the most
		far := 0.0
		for i, v := range got.shape {
			if i < len(w.shape) {
				far = max(far, math.Abs(v-w.shape[i]))
			}
		}
		switch {
		case got.exact != in.exact || got.notes != in.notes || len(got.shape) != len(in.shape) || got.peak != in.peak:
			other++
			t.Errorf("%s: from the module its samples are %s and its notes %s; from the Glicol these tests are run with they are %s and %s (written down: %s and %s). Its levels are at most %.5f from the ones written down, and its peak %v against %v",
				n, got.exact, got.notes, in.exact, in.notes, w.exact, w.notes, far, got.peak, in.peak)
		case got.notes != w.notes || len(got.shape) != len(w.shape) || far > shapeSlack:
			other++
			t.Errorf("%s: from the module it is not as written down: notes %s against %s, levels at most %.5f away", n, got.notes, w.notes, far)
		case runtime.GOARCH == exactArch && got.exact != w.exact:
			other++
			t.Errorf("%s: from the module its samples are %s, and %s is written down (its levels are at most %.5f away)", n, got.exact, w.exact, far)
		default:
			same++
		}
		if len(got.said) != len(in.said) {
			t.Errorf("%s: from the module it said %d things, and from the Glicol these tests are run with %d", n, len(got.said), len(in.said))
		}
	}
	t.Logf("%d of %d sets sound the same from the module's engine file as from the Glicol these tests are run with and as written down (the samples themselves are held on %s; this is %s); %d differ", same, len(names), exactArch, runtime.GOARCH, other)
}
