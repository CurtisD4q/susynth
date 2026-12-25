// Package knocktest gives the tests a second language: the kit's example,
// kit/example/knock, built as a module the way someone else would build it,
// in a Go module outside this one and with no network.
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
func Module(t *testing.T) string {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	root := filepath.Dir(filepath.Dir(filepath.Dir(here)))
	src, err := os.ReadFile(filepath.Join(root, "kit", "example", "knock", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	theirs := filepath.Join(t.TempDir(), "knock-language")
	dir := filepath.Join(t.TempDir(), "knock")
	gomod := fmt.Sprintf("module example.org/knock\n\ngo 1.26\n\nrequire github.com/CurtisD4q/susynth v0.0.0\n\nreplace github.com/CurtisD4q/susynth => %s\n", root)
	manifest := `{"susynth":1,"name":"knock","kind":"language","version":"1","extensions":[".knock"],"files":{"reader":{"name":"reader.wasm"}}}`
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
