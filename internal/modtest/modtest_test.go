package modtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A module beside the repository is used only where it is the pinned commit as it is. Any other is
// refused, for both modules, and what is said names the two commits and the variable that has it used.
func TestAModuleBesideHasToBeThePinnedOne(t *testing.T) {
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	for _, m := range []Module{SonicPi, Glicol} {
		dir := filepath.Join(t.TempDir(), m.Folder)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		git(dir, "init", "-q")
		git(dir, "commit", "-q", "--allow-empty", "-m", "one")
		head := git(dir, "rev-parse", "HEAD")
		refused := func(what string, ci bool, wants ...string) {
			t.Helper()
			err := m.beside(dir, ci)
			if err == nil {
				t.Errorf("%s: it is used", what)
				return
			}
			for _, want := range append(wants, dir) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%s: %q is not in %q", what, want, err)
				}
			}
		}
		how := m.Env + "=" + dir + " go test"
		refused("another commit", false, head[:12], m.Commit[:12], how)
		m.Commit = head
		if err := m.beside(dir, false); err != nil {
			t.Errorf("the pinned commit: %v", err)
		}
		refused("in CI", true, "CI")
		if err := os.WriteFile(filepath.Join(dir, "new"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		refused("changed", false, "changes of its own", how)
	}
}
