// Package palettetest keeps a program on the shared palette: every colour
// a program shows should come from Mint's named colours (the roles, the
// theme) and not be written into the program as an escape code, so a
// change of theme changes all of it.
package palettetest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// raw matches a colour written as an escape code in Go source: an escape
// (\x1b, \033, \u001b or \e) and "[" followed by codes that set a colour
// (30-37, 40-47, 90-97, 100-107, 38;… or 48;…), and the 256 and 24-bit
// forms on their own ("38;5;", "48;2;").
var raw = regexp.MustCompile(`(?i)(\\x1b|\\033|\\u001b|\\e)\[(?:[0-9]+;)*(3[0-7]|4[0-7]|9[0-7]|10[0-7]|38;[25]|48;[25])(?:[^0-9]|$)|[34]8;[25];`)

// Check fails t for each line of non-test Go source under root that writes
// a colour as an escape code. allow lists files (paths from root, with /)
// that may: the one place a program keeps colours of its own, if it has
// one. vendor and testdata are not read.
func Check(t *testing.T, root string, allow ...string) {
	t.Helper()
	ok := map[string]bool{}
	for _, a := range allow {
		ok[filepath.ToSlash(a)] = true
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if name == "vendor" || name == "testdata" || (strings.HasPrefix(name, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if ok[filepath.ToSlash(rel)] {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if code := strings.TrimSpace(line); strings.HasPrefix(code, "//") {
				continue
			}
			if raw.MatchString(line) {
				t.Errorf("%s:%s writes a colour as an escape code; use a role or the theme: %s",
					filepath.ToSlash(rel), strconv.Itoa(i+1), strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
