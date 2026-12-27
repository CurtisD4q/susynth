package modhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/tetratelabs/wazero"
)

// summed gives a module's reader its sha256 in the manifest, as every
// module that is made with its build has it.
func summed(t *testing.T, m modules.Module) modules.Module {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(m.Dir, m.Files["reader"].Name))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	man := m.Manifest
	man.Files = map[string]modules.File{"reader": {Name: m.Files["reader"].Name, SHA256: hex.EncodeToString(sum[:])}}
	out, _ := json.Marshal(man)
	if err := os.WriteFile(filepath.Join(m.Dir, modules.ManifestFile), out, 0o644); err != nil {
		t.Fatal(err)
	}
	if m, err = modules.Read(m.Dir); err != nil {
		t.Fatal(err)
	}
	return m
}

func openedFrom(t *testing.T, m modules.Module, s *Coming) (r *Reader, early wazero.Runtime) {
	t.Helper()
	<-s.done
	if s.c != nil {
		early = s.c.rt
	}
	r = open(t, m, Options{Checked: true, Coming: s})
	if r.Describe().Name != m.Name || r.Read("").Mistakes != nil {
		t.Errorf("the reader is not as it is: %+v", r.Describe().Name)
	}
	return r, early
}

// A reader got ready while its module is checked is the one that runs,
// where the module names that file; and it is started again as any other.
func TestAReaderGotReadySoonIsTheOneThatRuns(t *testing.T) {
	m := summed(t, module(t, "taps", ".taps"))
	r, early := openedFrom(t, m, Soon(m.Dir, Options{CacheDir: t.TempDir()}))
	if early == nil || r.guest.(sandboxed).rt != early {
		t.Error("the reader was not got ready before it was asked for")
	}
	if g, err := r.boot(); err != nil {
		t.Errorf("it is not started again: %v", err)
	} else {
		g.shut()
	}
}

// What was got ready is not run where it is not the file the checked
// module names, nor where the module does not say what its file is.
func TestAReaderGotReadyIsHeldToItsModule(t *testing.T) {
	m := summed(t, module(t, "taps", ".taps"))
	s := Soon(m.Dir, Options{})
	<-s.done
	// the module is another now, and is checked again: a section more
	// at the end of the file, with a name that means nothing, does nothing
	name := filepath.Join(m.Dir, "reader.wasm")
	b, _ := os.ReadFile(name)
	os.WriteFile(name, append(b[:len(b):len(b)], 0, 3, 1, 'x', 0), 0o644)
	m = summed(t, m)
	if r, early := openedFrom(t, m, s); early == nil || r.guest.(sandboxed).rt == early {
		t.Error("a file that is no longer the module's was run")
	}
	for i := 0; s.c.in.Err() == nil; i++ { // and it is ended
		if i == 100 {
			t.Fatal("what was got ready and not run was left as it was")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// changed after it was checked: neither road runs it
	os.WriteFile(name, b, 0o644)
	for _, coming := range []*Coming{nil, Soon(m.Dir, Options{})} {
		if r, err := Open(context.Background(), m, Options{Checked: true, Coming: coming}); err == nil {
			r.Close()
			t.Error("a file changed since the module was checked was run")
		} else if !strings.Contains(err.Error(), "sha256 differs") {
			t.Errorf("a file changed since the module was checked: %v", err)
		}
	}

	unsaid := module(t, "taps", ".taps") // it gives no sha256
	if _, early := openedFrom(t, unsaid, Soon(unsaid.Dir, Options{})); early != nil {
		t.Error("a file its module does not vouch for was got ready before the module was checked")
	}
}

// A folder with no module, or with one that names a file outside it or a
// file that is not plain, gives nothing to run, and is no error yet.
func TestSoonOfWhatIsNoModule(t *testing.T) {
	good := summed(t, module(t, "taps", ".taps"))
	sum := good.Files["reader"].SHA256
	for what, manifest := range map[string]string{
		"no manifest":      "",
		"not JSON":         "{",
		"no reader":        `{"files":{}}`,
		"no such file":     `{"files":{"reader":{"name":"none.wasm","sha256":"` + sum + `"}}}`,
		"a file elsewhere": `{"files":{"reader":{"name":"../taps/reader.wasm","sha256":"` + sum + `"}}}`,
		"a link":           `{"files":{"reader":{"name":"link.wasm","sha256":"` + sum + `"}}}`,
		"another file":     `{"files":{"reader":{"name":"other.wasm","sha256":"` + sum + `"}}}`,
	} {
		dir := filepath.Join(filepath.Dir(good.Dir), "bad")
		os.RemoveAll(dir)
		os.Mkdir(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "other.wasm"), []byte("\x00asm"), 0o644)
		if err := os.Symlink(filepath.Join(good.Dir, "reader.wasm"), filepath.Join(dir, "link.wasm")); err != nil && what == "a link" {
			continue // this system makes none
		}
		if manifest != "" {
			os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(manifest), 0o644)
		}
		s := Soon(dir, Options{})
		if <-s.done; s.c != nil {
			t.Errorf("%s: something was got ready", what)
		}
		s.Drop()
	}
}

// The time a reader has to start is one time, whichever way it is loaded:
// it runs from when the reader began to be got ready.
func TestAReaderGotReadyKeepsItsTime(t *testing.T) {
	m := summed(t, module(t, "taps", ".taps"))
	r, err := Open(context.Background(), m, Options{Checked: true, Coming: Soon(m.Dir, Options{Start: time.Nanosecond})})
	if err == nil {
		r.Close()
		t.Error("a reader ran past the time it had to start")
	} else if !strings.Contains(err.Error(), "did not start in 1ns") {
		t.Errorf("a reader that was too long about it: %v", err)
	}
}
