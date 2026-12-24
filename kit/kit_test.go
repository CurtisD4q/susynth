package kit_test

import (
	"os/exec"
	"strings"
	"testing"
)

// The kit is what a language in another repository builds on, and that
// repository cannot reach susynth's internal packages: nothing in the kit
// may need one.
func TestTheKitNeedsNothingInternal(t *testing.T) {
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
	if n < 5 {
		t.Fatalf("%d packages of the kit were listed:\n%s", n, out)
	}
}
