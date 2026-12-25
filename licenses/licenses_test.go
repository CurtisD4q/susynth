// Package licenses holds the licence files a release archive carries for
// what is compiled in and is not in vendor/ (LICENSE-TEXTS.txt).
package licenses

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A release takes its extra files from release.yml and make dist takes them
// from the Makefile, so the two have to name the same ones; and dist.sh
// puts them side by side at the archive's top, so no two may share a name.
func TestAReleaseCarriesTheLicences(t *testing.T) {
	list := func(file, line string) string {
		b, err := os.ReadFile(filepath.Join("..", file))
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(line).FindSubmatch(b)
		if m == nil {
			t.Fatalf("%s names no files", file)
		}
		return strings.TrimSpace(string(m[1]))
	}
	files := list("Makefile", `(?m)^FILES := *(.*)$`)
	if in := list(".github/workflows/release.yml", `(?m)^ *files: "(.*)"$`); in != files {
		t.Errorf("the Makefile ships %q and release.yml %q", files, in)
	}
	have := map[string]bool{"README.md": true, "LICENSE": true, "THIRD_PARTY": true}
	for _, f := range strings.Fields(files) {
		if st, err := os.Stat(filepath.Join("..", f)); err != nil || !st.Mode().IsRegular() {
			t.Errorf("%s is not a file here", f)
		}
		if have[filepath.Base(f)] {
			t.Errorf("two files called %s would go into the archive", filepath.Base(f))
		}
		have[filepath.Base(f)] = true
	}
	for _, f := range []string{"NOTICE", "LICENSES.md", "LICENSE-TEXTS.txt"} {
		if !have[f] {
			t.Errorf("%s does not go into the archive", f)
		}
	}
}
