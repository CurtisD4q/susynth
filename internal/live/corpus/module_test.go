package corpus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicolmodule"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// glicolAsAModule is Glicol written as a module, as it would be given
// out: its reader built for WebAssembly from this tree, and the engine
// file of each Glicol with its sha256. It gives the folder the module is
// added to (a modules folder with it in).
func glicolAsAModule(t *testing.T) (dir string, m modules.Module) {
	t.Helper()
	tmp := t.TempDir()
	reader := filepath.Join(tmp, "reader.wasm")
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-trimpath", "-ldflags=-s -w", "-o", reader, "github.com/CurtisD4q/susynth/internal/glicol/glicolmod")
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building Glicol's reader as a module's: %v\n%s", err, out)
	}
	b, err := os.ReadFile(reader)
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(tmp, "modules")
	m, err = glicolmodule.Write(filepath.Join(dir, glicolmodule.Name), "0.0.1", b)
	if err != nil {
		t.Fatal(err)
	}
	return dir, m
}

// soundFrom is what soundOf gives, of code played by another engine than
// the one compiled in: the same samples hashed the same way, the same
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

// Glicol plays every set from its module's engine file as it does
// compiled in: each of the sounds written down in ../testdata/sound.txt
// is the same, to the sample, when the engine is the file of the Glicol
// module, loaded from its folder and held to its sha256. Nothing is
// written down again here: a set that differs is named, with how far its
// levels are from the ones written down.
func TestTheSoundOfEverySetIsTheSameFromTheModule(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each set, twice")
	}
	dir, m := glicolAsAModule(t)
	if len(m.Files) != 3 || m.Files["engine"].SHA256 == "" || m.Files["engine-0-13-5"].SHA256 == "" {
		t.Fatalf("the module's files: %+v", m.Files)
	}
	plays, err := live.ModuleEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	theSoundIsTheSameFrom(t, plays)
}

// The Glicol module as it is given out, at the commit the tests are
// pinned to (internal/modtest): its engine files are built there, from
// the source beside them, and are not the files this program carries.
// Every set sounds from them, to the sample, as it is written down.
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
	chosen.Start = 10 * time.Minute // its reader is compiled first: slow under the race detector
	defer func() { chosen.Start = 0 }()
	run, err := chosen.FromFolder(src, testCache)
	if err != nil {
		t.Fatal(err)
	}
	theSoundIsTheSameFrom(t, run.Engine())
}

// theSoundIsTheSameFrom holds the sound of every set from an engine to
// the sound from the one compiled in, and to what is written down.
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
			t.Errorf("%s: from the module its samples are %s and its notes %s; compiled in they are %s and %s (written down: %s and %s). Its levels are at most %.5f from the ones written down, and its peak %v against %v",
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
			t.Errorf("%s: from the module it said %d things, and compiled in %d", n, len(got.said), len(in.said))
		}
	}
	t.Logf("%d of %d sets sound the same from the module's engine file as compiled in and as written down (the samples themselves are held on %s; this is %s); %d differ", same, len(names), exactArch, runtime.GOARCH, other)
}

// samplesOf is the start of a SHA-256 of every sample code gives in a
// second, as the program plays it now, or why it does not.
func samplesOf(t *testing.T, code string) (string, error) {
	t.Helper()
	all := sha256.New()
	var buf [4]byte
	loud := false
	said, err := live.RenderNotes(engine.New(), testCache, code, 1, func(b []float32) error {
		for _, x := range b {
			loud = loud || x > 0.01
			binary.LittleEndian.PutUint32(buf[:], math.Float32bits(x))
			all.Write(buf[:])
		}
		return nil
	}, nil)
	if err == nil && !loud {
		t.Errorf("no sound; it said %+v", said)
	}
	return hex.EncodeToString(all.Sum(nil))[:16], err
}

// With SUSYNTH_ENGINE=module the program plays with the engine file of
// the Glicol module that was added, and the sound is the one the engine
// compiled in gives. A module whose engine file was changed since, or
// that is not there, plays nothing, and says why.
func TestTheEngineOfAnAddedModulePlays(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	t.Setenv("SUSYNTH_DATA", t.TempDir()) // a modules folder of the test's own
	code := "// bpm 110\nlead: seq 60 62 _ 67 >> sawsynth 0.01 0.1 >> mul 0.2\nkick: seq 60 _ 60 _ >> bd 0.1\n"
	want, err := samplesOf(t, code)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv(live.EngineEnv, "module")
	if _, err := samplesOf(t, code); err == nil || !strings.Contains(err.Error(), "no glicol module has been added") {
		t.Errorf("with no module added: %v", err)
	}
	m, err := glicolmodule.Write(filepath.Join(modules.Dir(), glicolmodule.Name), "0.0.1", []byte("\x00asm: a reader, not run"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := samplesOf(t, code)
	if err != nil || got != want {
		t.Errorf("from the module: %s (%v), and compiled in %s", got, err, want)
	}

	engineFile := filepath.Join(m.Dir, m.Files["engine"].Name)
	b, _ := os.ReadFile(engineFile)
	b[len(b)-1] ^= 1
	os.WriteFile(engineFile, b, 0o644)
	if _, err := samplesOf(t, code); err == nil || !strings.Contains(err.Error(), "sha256 differs") {
		t.Errorf("an engine file changed since the module was added: %v", err)
	}

	t.Setenv(live.EngineEnv, "elsewhere")
	if _, err := samplesOf(t, code); err == nil || !strings.Contains(err.Error(), "built-in or module") {
		t.Errorf("an engine from nowhere known: %v", err)
	}
	t.Setenv(live.EngineEnv, "built-in")
	if got, err := samplesOf(t, code); err != nil || got != want {
		t.Errorf("built in, by name: %s (%v), want %s", got, err, want)
	}
}
