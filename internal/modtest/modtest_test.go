package modtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A module beside the repository, taken in place of the pinned commit, is told of with
// its own commit, once; and in CI it is an error. So for both modules.
func TestAModuleBesideIsSaid(t *testing.T) {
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

		var out strings.Builder
		for range 2 {
			if got, err := m.beside(dir, false, &out); got != dir || err != nil {
				t.Fatalf("%q, %v", got, err)
			}
		}
		for _, want := range []string{dir, "at " + head[:12], "not at the pinned " + m.Commit[:12], m.Env} {
			if strings.Count(out.String(), want) != 1 {
				t.Errorf("%q is not in it once: %q", want, out.String())
			}
		}
		if strings.Contains(out.String(), "changes") {
			t.Errorf("it has none: %q", out.String())
		}
		if got, err := m.beside(dir, true, &out); got != "" || err == nil || !strings.Contains(err.Error(), head[:12]) {
			t.Errorf("in CI: %q, %v", got, err)
		}

		if err := os.WriteFile(filepath.Join(dir, "new"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		m.Commit = head
		said.Delete(dir)
		out.Reset()
		m.beside(dir, false, &out)
		if !strings.Contains(out.String(), "the pinned commit, with changes of its own") {
			t.Errorf("at the pinned commit, and changed: %q", out.String())
		}
	}
}
