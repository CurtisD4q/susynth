// Package knocktest gives the tests a second language: one of the kit's
// examples, kit/example/knock or kit/example/rounds, built as a module the way
// someone else would build it, in a Go module outside this one and with no
// network.
package knocktest

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modules"
)

// Set is a set in it, with two parts.
const Set = "# two doors\nfront: x . x .\nback:  . x . x\n"

// Module is the folder of the module, called knock, whose sets end in
// .knock.
func Module(t *testing.T) string { t.Helper(); return build(t, "knock", "main.go") }

// Rounds is that of the example that gives its notes ahead of time, called
// rounds, whose sets end in .rounds.
func Rounds(t *testing.T) string { t.Helper(); return build(t, "rounds", "module", "main.go") }

// Both is that of a module that is both a language and effects, called rounds
// as its language is: the same language in the module's helper, and an effect
// called test_half.
func Both(t *testing.T) string { t.Helper(); return both(t, "") }

// Voiced is Both with voices of its own for its language's notes, which its
// manifest says it has: kit/example/rounds/voices.
func Voiced(t *testing.T) string { t.Helper(); return both(t, `"voices":true,`) }

func both(t *testing.T, more string) string {
	t.Helper()
	dir := outside(t, "rounds", filepath.Join("internal", "knocktest", "testdata", "both", "main.go"), "helper", nil)
	b, err := os.ReadFile(filepath.Join(dir, "helper"))
	if err != nil {
		t.Fatal(err)
	}
	manifest(t, dir, fmt.Sprintf(`{"susynth":2,"name":"rounds","kind":"both","version":"1","extensions":[".rounds"],%s"files":{"%s":{"name":"helper","sha256":"%x"}}}`,
		more, modules.HelperRole(runtime.GOOS, runtime.GOARCH), sha256.Sum256(b)))
	return dir
}

func build(t *testing.T, name string, main ...string) string {
	t.Helper()
	dir := outside(t, name, filepath.Join(append([]string{"kit", "example", name}, main...)...), "reader.wasm", []string{"GOOS=wasip1", "GOARCH=wasm"}, "-buildmode=c-shared")
	manifest(t, dir, fmt.Sprintf(`{"susynth":1,"name":"%s","kind":"language","version":"1","extensions":[".%s"],"files":{"reader":{"name":"reader.wasm"}}}`, name, name))
	return dir
}

func manifest(t *testing.T, dir, says string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(says), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Built builds the program in a folder of susynth's (its .go files), in a Go module
// outside it, as the file out of a new folder called name.
func Built(t *testing.T, name, folder, out string, env []string, flags ...string) string {
	t.Helper()
	return outside(t, name, folder, out, env, flags...)
}

// Root is susynth's own folder.
func Root() string {
	_, here, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(filepath.Dir(here)))
}

// outside builds the program main, a file of susynth's or a folder of them, in a Go
// module outside it, as the file out of a new folder called name.
func outside(t *testing.T, name, main, out string, env []string, flags ...string) string {
	t.Helper()
	root := Root()
	from := []string{filepath.Join(root, main)}
	if !strings.HasSuffix(main, ".go") {
		from, _ = filepath.Glob(filepath.Join(root, main, "*.go"))
	}
	theirs := filepath.Join(t.TempDir(), name+"-language")
	dir := filepath.Join(t.TempDir(), name)
	gomod := fmt.Sprintf("module example.org/%s\n\ngo 1.26\n\nrequire github.com/CurtisD4q/susynth/kit v0.0.0\n\nreplace github.com/CurtisD4q/susynth/kit => %s\n", name, filepath.Join(root, "kit"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(theirs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(theirs, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, file := range from {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(theirs, filepath.Base(file)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", append(append([]string{"build"}, flags...), "-o", filepath.Join(dir, out), ".")...)
	cmd.Dir = theirs
	cmd.Env = append(append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off"), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building a language outside susynth: %v\n%s", err, out)
	}
	return dir
}
