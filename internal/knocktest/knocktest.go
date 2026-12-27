// Package knocktest gives the tests a second language: one of the kit's
// examples, kit/example/knock or kit/example/rounds, built as a module the way
// someone else would build it, in a Go module outside this one and with no
// network.
package knocktest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

func build(t *testing.T, name string, main ...string) string {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	root := filepath.Dir(filepath.Dir(filepath.Dir(here)))
	src, err := os.ReadFile(filepath.Join(append([]string{root, "kit", "example", name}, main...)...))
	if err != nil {
		t.Fatal(err)
	}
	theirs := filepath.Join(t.TempDir(), name+"-language")
	dir := filepath.Join(t.TempDir(), name)
	gomod := fmt.Sprintf("module example.org/%s\n\ngo 1.26\n\nrequire github.com/CurtisD4q/susynth v0.0.0\n\nreplace github.com/CurtisD4q/susynth => %s\n", name, root)
	manifest := fmt.Sprintf(`{"susynth":1,"name":"%s","kind":"language","version":"1","extensions":[".%s"],"files":{"reader":{"name":"reader.wasm"}}}`, name, name)
	for file, b := range map[string][]byte{
		filepath.Join(theirs, "main.go"):         src,
		filepath.Join(theirs, "go.mod"):          []byte(gomod),
		filepath.Join(dir, modules.ManifestFile): []byte(manifest),
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-o", filepath.Join(dir, "reader.wasm"), ".")
	cmd.Dir = theirs
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0", "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building a language outside susynth: %v\n%s", err, out)
	}
	return dir
}
