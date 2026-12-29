package kit_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The kit is what a language in another repository builds on, and that
// repository cannot reach susynth's internal packages: nothing in the kit
// may need one.
func TestTheKitNeedsOnlyItselfAndGo(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test", "./...").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	n := 0
	for _, p := range strings.Fields(string(out)) {
		if strings.HasPrefix(p, "github.com/CurtisD4q/susynth/") {
			n++
			if !strings.HasPrefix(p, "github.com/CurtisD4q/susynth/kit") {
				t.Errorf("the kit needs %s, which is not in it", p)
			}
		}
	}
	// nor anything but Go's own library: a language's repository gets the
	// kit with one go get, and a library only susynth can reach would
	// stop it there
	for _, p := range strings.Fields(string(out)) {
		first, _, _ := strings.Cut(strings.TrimLeft(p, "["), "/")
		if strings.Contains(first, ".") && !strings.Contains(p, "github.com/CurtisD4q/susynth/kit") {
			t.Errorf("the kit needs %s, which is not Go's own", p)
		}
	}
	if n < 5 {
		t.Fatalf("%d packages of the kit were listed:\n%s", n, out)
	}
}

// The kit is a Go module of its own, and what is fetched of it is this folder: its licence
// is to be there, and be susynth's.
func TestTheKitHasItsLicence(t *testing.T) {
	for _, name := range []string{"LICENSE", "NOTICE"} {
		own, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if all, err := os.ReadFile("../" + name); err == nil && string(all) != string(own) {
			t.Errorf("kit/%s is not as %s is", name, name)
		}
	}
}
