package modhost

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// A language written in a repository of its own, which can reach only
// susynth's kit, is built there into a module's reader, and susynth runs
// it. The example language of the kit is copied into a Go module outside
// this one, and built with no network.
func TestALanguageFromAnotherRepositoryIsBuiltAndRun(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(root, "kit/example/knock/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	theirs := filepath.Join(t.TempDir(), "knock-language")
	dir := filepath.Join(t.TempDir(), "knock")
	os.Mkdir(theirs, 0o755)
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(theirs, "main.go"), src, 0o644)
	gomod := fmt.Sprintf("module example.org/knock\n\ngo 1.26\n\nrequire github.com/CurtisD4q/susynth v0.0.0\n\nreplace github.com/CurtisD4q/susynth => %s\n", root)
	os.WriteFile(filepath.Join(theirs, "go.mod"), []byte(gomod), 0o644)
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-o", filepath.Join(dir, "reader.wasm"), ".")
	cmd.Dir = theirs
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0", "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building a language outside susynth: %v\n%s", err, out)
	}
	os.WriteFile(filepath.Join(dir, modules.ManifestFile), []byte(`{"susynth":1,"name":"knock","kind":"language","version":"1","extensions":[".knock"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	r := open(t, modules.Module{Dir: dir}, Options{})
	set := "# two doors\nfront: x . x .\nback:  . x . x\n"
	langtest.Check(t, r.Lang(), set)
	got := r.Read(set + "nonsense here\nside: x y\n")
	if len(got.Parts) != 3 || got.Parts[1].Name != "back" || got.Parts[1].First != 3 || len(got.Comments) != 1 || got.Comments[0].Text != "two doors" {
		t.Errorf("read: %+v", got)
	}
	if len(got.Mistakes) != 2 || got.Mistakes[0].Line != 4 || !strings.Contains(got.Mistakes[1].Text, "y is not a step") {
		t.Errorf("mistakes: %+v", got.Mistakes)
	}
	if d := r.Describe(); d.PartWord != "door" || d.CommentMark != "#" {
		t.Errorf("described: %+v", d)
	}
}
