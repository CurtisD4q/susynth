package main

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// The man page says what the usage text says: every command and every flag
// in usage is in it, so the two do not drift apart.
func TestManPageHasEveryCommandAndFlag(t *testing.T) {
	// roff writes a hyphen as \-
	man := strings.ReplaceAll(manPage, `\-`, "-")
	for _, m := range regexp.MustCompile(`(?m)^  susynth-sonicpi ([a-z]+)`).FindAllStringSubmatch(usage, -1) {
		if !regexp.MustCompile(`(?m)^\.(B|BI|BR) "?` + m[1] + `\b`).MatchString(man) {
			t.Errorf("the man page has no command %q", m[1])
		}
	}
	for _, m := range regexp.MustCompile(`(?m)^  (-[a-z-]+)`).FindAllStringSubmatch(usage, -1) {
		if !strings.Contains(man, m[1]) {
			t.Errorf("the man page has no flag %s", m[1])
		}
	}
	for _, f := range []string{"--system", "--prefix", "SUSYNTH_SONICPI_SNAPSHOT", "SUSYNTH_SONICPI_CACHE"} {
		if !strings.Contains(man, f) {
			t.Errorf("the man page does not mention %s", f)
		}
	}
}

// It is roff that groff takes without a warning, where groff is installed.
func TestManPageRenders(t *testing.T) {
	groff, err := exec.LookPath("groff")
	if err != nil {
		t.Skip("no groff")
	}
	cmd := exec.Command(groff, "-man", "-Tutf8", "-ww", "-z")
	cmd.Stdin = strings.NewReader(manPage)
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Fatalf("groff: %v\n%s", err, out)
	}
}
