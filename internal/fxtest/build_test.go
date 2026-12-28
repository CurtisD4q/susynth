package fxtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modtest"
)

// The helper is built on a computer that has none of what it is made of: that is fetched first. (The
// cache of the computer the test runs on stands in for the internet.)
func TestTheHelperIsBuiltWhereNothingIsCached(t *testing.T) {
	src, repo := sources(t)
	b, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOMODCACHE", empty(t))
	t.Setenv("GOPROXY", "file://"+filepath.ToSlash(filepath.Join(strings.TrimSpace(string(b)), "cache", "download"))+",https://proxy.golang.org")
	dir := t.TempDir()
	if err := build(src, repo, dir, filepath.Join(dir, "helper")); err != nil {
		t.Error(err)
	}
}

// What the helper is made of is held to the module's go.sum, and what that does not name is refused.
func TestTheHelperIsMadeOfWhatIsNamed(t *testing.T) {
	src, _ := sources(t)
	for _, c := range []struct{ name, line, said string }{
		{"another sum", "github.com/tetratelabs/wazero v1.12.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n", "checksum mismatch"},
		{"no sum", "", "missing go.sum entry"},
	} {
		t.Run(c.name, func(t *testing.T) {
			// susynth names the same part: here it is this module's go.sum in the place of both
			repo, own := t.TempDir(), t.TempDir()
			if err := os.CopyFS(own, os.DirFS(src)); err != nil {
				t.Fatal(err)
			}
			root, err := modtest.Root()
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{"go.mod", "kit"} {
				if err := os.Symlink(filepath.Join(root, f), filepath.Join(repo, f)); err != nil {
					t.Skip(err)
				}
			}
			b, err := os.ReadFile(filepath.Join(src, "go.sum"))
			if err != nil {
				t.Fatal(err)
			}
			var sums string
			for line := range strings.Lines(string(b)) {
				if strings.HasPrefix(line, "github.com/tetratelabs/wazero ") && !strings.Contains(line, "/go.mod") {
					line = c.line
				}
				sums += line
			}
			for _, d := range []string{own, repo} {
				if err := os.WriteFile(filepath.Join(d, "go.sum"), []byte(sums), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			dir := t.TempDir()
			if err := build(own, repo, dir, filepath.Join(dir, "helper")); err == nil || !strings.Contains(err.Error(), c.said) {
				t.Errorf("it is built, or not for that: %v", err)
			}
		})
	}
}

func sources(t *testing.T) (src, repo string) {
	t.Helper()
	src, err := modtest.SonicPi.Source()
	if err != nil {
		t.Fatal(err)
	}
	if repo, err = modtest.Root(); err != nil {
		t.Fatal(err)
	}
	return src, repo
}

// empty is a folder for Go's cache, which writes in it what cannot be deleted without more ado.
func empty(t *testing.T) string {
	dir := t.TempDir()
	t.Cleanup(func() {
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				os.Chmod(p, 0o755)
			}
			return nil
		})
	})
	return dir
}
