package wasmcache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
)

// aModule is a WebAssembly file with nothing in it but a custom section
// that holds what: two are not the same file.
func aModule(what string) (wasm []byte, sum string) {
	wasm = append([]byte("\x00asm\x01\x00\x00\x00\x00"), byte(len(what)+2), 1, 'x')
	wasm = append(wasm, what...)
	// and one function, so that there is something to compile
	wasm = append(wasm, 1, 4, 1, 0x60, 0, 0, 3, 2, 1, 0, 10, 4, 1, 2, 0, 0x0b)
	h := sha256.Sum256(wasm)
	return wasm, hex.EncodeToString(h[:])
}

// keep compiles wasm with the cache in dir.
func keep(t *testing.T, dir string, wasm []byte) error {
	t.Helper()
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, With(wazero.NewRuntimeConfig(), dir))
	defer rt.Close(ctx)
	_, err := rt.CompileModule(ctx, wasm)
	return err
}

// files are the files under dir, by their path in it.
func files(dir string) (out []string) {
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, rel)
		}
		return nil
	})
	return out
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// A lock ends with its process, which a test cannot: what is held is held
// by a process of its own (TestHolding).
const holdEnv = "SUSYNTH_TEST_HOLD"

// TestHolding is another susynth, which uses the folder it is given until
// what it reads from ends.
func TestHolding(t *testing.T) {
	arg := os.Getenv(holdEnv)
	if arg == "" {
		t.Skip("run by the others")
	}
	f := strings.Split(arg, "|")
	wasm, sum := aModule(f[2])
	if err := keep(t, For(f[0], f[1], sum), wasm); err != nil {
		t.Fatal(err)
	}
	runtime.GC() // a lock that nothing refers to is closed by it
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	os.Stdout.WriteString("held\n")
	os.Stdin.Read(make([]byte, 1))
}

// another starts one, and gives what ends it.
func another(t *testing.T, cache, module, what string) (end func()) {
	t.Helper()
	c := exec.Command(os.Args[0], "-test.run=^TestHolding$")
	c.Env = append(os.Environ(), holdEnv+"="+cache+"|"+module+"|"+what)
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 5)
	if _, err := out.Read(b); err != nil || string(b) != "held\n" {
		t.Fatalf("the other one: %q %v", b, err)
	}
	return func() { in.Close(); c.Wait() }
}

// What was compiled for a module's file goes when no module has the file
// and nobody uses it, and not before.
func TestWhatNoModuleNeedsGoes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not tried there")
	}
	cache, mod, elsewhere := t.TempDir(), "/modules/glicol", "/checkout/glicol"
	folder := func(what string) string {
		_, sum := aModule(what)
		return filepath.Join(cache, compiled, sum)
	}
	needed := map[string]string{} // what a module has: its folder, by the file
	needs := func(module, sum string) bool {
		for what, m := range needed {
			if _, s := aModule(what); s == sum && m == module {
				return true
			}
		}
		return false
	}
	end := another(t, cache, mod, "old")
	another(t, cache, mod, "ended")()
	another(t, cache, elsewhere, "a checkout's")()
	another(t, cache, mod, "new")()
	needed["new"], needed["a checkout's"] = mod, elsewhere

	// and what is not susynth's, or is not told apart
	mine := []string{"hear/x.json", "sounds.json", "compiled/mine/notes.txt", "wazero-v0/mine.txt"}
	for _, f := range mine {
		os.MkdirAll(filepath.Dir(filepath.Join(cache, f)), 0o755)
		os.WriteFile(filepath.Join(cache, f), []byte("x"), 0o600)
	}
	// and what susynth kept before, in one folder
	_, sum := aModule("any")
	before := []string{"wazero-v0/" + sum, "wazero-v1/" + sum, "wazero-v1/" + sum + ".12.tmp", "modules/wazero-v1/" + sum}
	for _, f := range before {
		os.MkdirAll(filepath.Dir(filepath.Join(cache, f)), 0o755)
		os.WriteFile(filepath.Join(cache, f), []byte("x"), 0o600)
	}

	Tidy(cache, needs)
	for what, stays := range map[string]bool{"old": true, "ended": false, "a checkout's": true, "new": true} {
		if got := exists(folder(what)); got != stays {
			t.Errorf("%q: there is %v, want %v", what, got, stays)
		}
	}
	for _, f := range mine {
		if !exists(filepath.Join(cache, f)) {
			t.Errorf("%s was deleted, and susynth did not compile it", f)
		}
	}
	for _, f := range append(before, "wazero-v1", "modules") {
		if exists(filepath.Join(cache, f)) {
			t.Errorf("%s is still there", f)
		}
	}
	if len(files(folder("old"))) < 2 {
		t.Errorf("what another susynth uses: %v", files(folder("old")))
	}
	end()
	Tidy(cache, needs)
	if exists(folder("old")) {
		t.Error("it is not deleted once the other susynth has ended")
	}
	if !exists(folder("new")) {
		t.Error("what a module needs was deleted")
	}
}

// A folder nobody uses is swept as it is taken: what a killed process was
// writing goes, and what another version of wazero kept.
func TestAKilledStartLeavesNothing(t *testing.T) {
	cache := t.TempDir()
	wasm, sum := aModule("x")
	dir := filepath.Join(cache, compiled, sum)
	another(t, cache, "/m", "x")()
	in := wazeros(dir)
	if len(in) != 1 {
		t.Fatal(files(cache))
	}
	good := files(in[0])
	half := filepath.Join(in[0], sum+".99.tmp")
	os.WriteFile(half, []byte("x"), 0o600)
	older := filepath.Join(dir, "wazero-v0.1.0-"+runtime.GOARCH+"-"+runtime.GOOS)
	os.Mkdir(older, 0o700)
	os.WriteFile(filepath.Join(older, sum), []byte("x"), 0o600)
	if err := keep(t, For(cache, "/m", sum), wasm); err != nil {
		t.Fatal(err)
	}
	if exists(half) || exists(older) {
		t.Errorf("still there: %v", files(dir))
	}
	if got := files(in[0]); strings.Join(got, " ") != strings.Join(good, " ") {
		t.Errorf("what is kept: %v, and was %v", got, good)
	}
}

// A cache that cannot be used stops nothing.
func TestNoCacheStopsNothing(t *testing.T) {
	wasm, sum := aModule("x")
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	first = nil
	if err := keep(t, For(filepath.Join(file, "in"), "/m", sum), wasm); err != nil {
		t.Error(err)
	}
	if Lost() == nil {
		t.Error("nothing is said to be lost")
	}
	first = nil
	Tidy(filepath.Join(file, "in"), func(string, string) bool { return false })
	Tidy("", nil)
	if got := For("", "/m", sum); got != "" {
		t.Errorf("no cache gives %q", got)
	}
}

// A damaged file is deleted, and only for damage.
func TestADamagedFileIsMended(t *testing.T) {
	cache := t.TempDir()
	wasm, sum := aModule("x")
	dir := For(cache, "/m", sum)
	if err := keep(t, dir, wasm); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(wazeros(dir)[0], files(wazeros(dir)[0])[0])
	os.Truncate(kept, 20)
	err := keep(t, dir, wasm)
	if err == nil {
		t.Fatal("a file cut short is read as if it were whole")
	}
	for _, other := range []error{nil, errors.New("invalid magic number"), errors.New("compilationcache: error mmapping executable (len=1): no memory")} {
		if Mended(other, dir) || !exists(kept) {
			t.Fatalf("%v: the file is deleted", other)
		}
	}
	if !Mended(err, dir) || exists(kept) {
		t.Fatalf("%v: the file is not deleted", err)
	}
	if err := keep(t, dir, wasm); err != nil || !exists(kept) {
		t.Errorf("compiled again: %v, %v", err, files(cache))
	}
	if Mended(err, filepath.Join(cache, "none")) {
		t.Error("nothing to delete, and it is said to be mended")
	}
}
