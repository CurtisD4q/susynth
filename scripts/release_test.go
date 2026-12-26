// Package scripts holds the scripts a release is made with, and tests of
// them.
package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// notes runs release-notes.sh for tag ("" for none) on file.
func notes(t *testing.T, file, tag string) (string, bool) {
	t.Helper()
	args := []string{"release-notes.sh"}
	if tag != "" {
		args = append(args, tag)
	}
	cmd := exec.Command("sh", args...)
	if file != "" {
		cmd.Env = append(os.Environ(), "NOTES="+file)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// The notes kept here can be a release's text as they are.
func TestTheNotesCanBeAReleasesText(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	b, err := os.ReadFile("../docs/release-notes-next.md")
	if err != nil {
		t.Fatal(err)
	}
	title, _, _ := strings.Cut(string(b), "\n")
	out, ok := notes(t, "", "v"+strings.TrimPrefix(title, "# susynth "))
	if !ok {
		t.Fatal(out)
	}
	if strings.Contains(out, title) || len(out) < len(b)/2 {
		t.Errorf("the text of the release is %d bytes of %d, and begins %.60q", len(out), len(b), out)
	}
}

// Notes that are not this release's are refused, with the reason.
func TestNotesThatAreNotThisReleases(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	for name, c := range map[string]struct{ text, tag, says string }{
		"right":             {"# susynth 2.0.0\n\nNew things.\n", "v2.0.0", "New things."},
		"any version":       {"# susynth 2.0.0\n\nNew things.\n", "", "New things."},
		"another version":   {"# susynth 2.0.0\n\nNew things.\n", "v2.1.0", "is for 2.0.0, not 2.1.0"},
		"no version":        {"# Release notes\n\nNew things.\n", "v2.0.0", "its first line has to be"},
		"a draft":           {"# susynth 2.0.0\n\nA draft. New things.\n", "v2.0.0", "still speaks of a draft"},
		"not published":     {"# susynth 2.0.0\n\nNothing here is published.\n", "v2.0.0", "still speaks of a draft"},
		"no text":           {"# susynth 2.0.0\n\n", "v2.0.0", "no text"},
		"empty":             {"", "v2.0.0", "missing or empty"},
		"another download":  {"# susynth 2.0.0\n\nGet susynth-1.9.0.tar.gz.\n", "v2.0.0", "another version"},
		"a module's":        {"# susynth 2.0.0\n\nGet glicol-0.4.2.tar.gz.\n", "v2.0.0", "Get glicol"},
		"a link in the dir": {"# susynth 2.0.0\n\nSee [it](design/x.md).\n", "v2.0.0", "lead nowhere"},
		"a whole link":      {"# susynth 2.0.0\n\nSee [it](https://example.com/x).\n", "v2.0.0", "See [it]"},
	} {
		file := filepath.Join(t.TempDir(), "notes.md")
		if err := os.WriteFile(file, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		out, ok := notes(t, file, c.tag)
		if want := name == "right" || name == "any version" || name == "a module's" || name == "a whole link"; ok != want || !strings.Contains(out, c.says) {
			t.Errorf("%s: taken %v: %s", name, ok, out)
		}
	}
	if out, ok := notes(t, filepath.Join(t.TempDir(), "none.md"), "v2.0.0"); ok || !strings.Contains(out, "missing or empty") {
		t.Errorf("no file: taken %v: %s", ok, out)
	}
}

// The release is published only when an archive for every target is in it,
// so the two lists of targets in release.yml have to be the same.
func TestEveryArchiveIsLookedFor(t *testing.T) {
	b, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	built := regexp.MustCompile(`targets: "([^"]+)"`).FindSubmatch(b)
	looked := regexp.MustCompile(`for t in ([^;]+); do`).FindSubmatch(b)
	if built == nil || looked == nil {
		t.Fatal("release.yml has not both lists")
	}
	if want := strings.ReplaceAll(string(built[1]), "/", "-"); want != string(looked[1]) {
		t.Errorf("it builds %q and looks for %q", want, looked[1])
	}
}
