package corpus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicolmodule"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/modules"
)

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
	m, err := glicolmodule.Write(filepath.Join(modules.Dir(), glicolmodule.Name), "0.0.1", []byte("a reader, not run"))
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
