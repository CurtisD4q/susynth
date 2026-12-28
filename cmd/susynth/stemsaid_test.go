package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What a set lacks is said once of a render with its stems, not of each stem.
func TestStemsSayWhatIsMissingOnce(t *testing.T) {
	set := filepath.Join(t.TempDir(), "s.glicol")
	if err := os.WriteFile(set, []byte("a: sin 440 >> mul 0.1\nb: seq 60 >> sp \\no_such_thing\nc: saw 110 >> mul 0.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stderr
	os.Stderr = w
	code := render([]string{"-stems", "-seconds", "1", set})
	os.Stderr = was
	w.Close()
	b, _ := io.ReadAll(r)
	said := string(b)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, said)
	}
	if n := strings.Count(said, "there is no sample called"); n != 1 {
		t.Errorf("said %d times:\n%s", n, said)
	}
	for _, chain := range []string{"a", "b", "c"} {
		if _, err := os.Stat(strings.TrimSuffix(set, ".glicol") + "." + chain + ".wav"); err != nil {
			t.Error(err)
		}
	}
}
