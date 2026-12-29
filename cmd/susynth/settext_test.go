package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A set with a web page's or another system's line ends, byte order mark and no-break spaces is the same set to every
// command, its mistakes are where they are in the file, and the file stays as it is.
func TestASetFromAnotherSystemIsTheSameSet(t *testing.T) {
	const plain = "// bpm 120\nk: seq 60 _60 >> bd 0.1\no: sin 440 >> mul 0.1\n"
	run := func(cmd func([]string) int, args ...string) (string, int) {
		t.Helper()
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		said := make(chan string)
		go func() { b, _ := io.ReadAll(r); said <- string(b) }()
		out, errs := os.Stdout, os.Stderr
		os.Stdout, os.Stderr = w, w
		code := cmd(args)
		os.Stdout, os.Stderr = out, errs
		w.Close()
		return <-said, code
	}
	var want [4]string
	for i, set := range []string{
		plain,
		strings.ReplaceAll(plain, "\n", "\r\n"),
		strings.ReplaceAll(plain, "\n", "\r"),
		"\ufeff" + plain,
		strings.ReplaceAll(plain, " ", "\u00a0"),
	} {
		dir := t.TempDir()
		in, wav, mid := filepath.Join(dir, "a.glicol"), filepath.Join(dir, "a.wav"), filepath.Join(dir, "a.mid")
		if err := os.WriteFile(in, []byte(set), 0o644); err != nil {
			t.Fatal(err)
		}
		read := func(p string) string {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Errorf("%q: %v", set, err)
			}
			return string(b)
		}
		var got [4]string
		var ended [4]int
		got[0], ended[0] = run(check, in)
		got[0] = strings.ReplaceAll(got[0], dir, "")
		_, ended[1] = run(render, "-seconds", "1", "-o", wav, in)
		got[1] = read(wav)
		_, ended[2] = run(exportMIDI, "-seconds", "1", "-o", mid, in)
		got[2] = read(mid)
		got[3], ended[3] = run(events, "-seconds", "1", in)
		if i == 0 {
			want = got
		}
		for j, what := range []string{"check", "render", "midi", "events"} {
			if ended[j] != 0 || !bytes.Equal([]byte(got[j]), []byte(want[j])) {
				t.Errorf("%s of %q ends with %d, and gives another thing than of the plain one", what, set, ended[j])
			}
		}
		if read(in) != set {
			t.Errorf("the file of %q is changed", set)
		}
	}
	in := filepath.Join(t.TempDir(), "b.glicol")
	if err := os.WriteFile(in, []byte("\ufeff// bpm 120\r\no: sin 440\u00a0>> mull 0.1\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if said, code := run(check, in); code != 1 || !strings.Contains(said, "b.glicol:2: ") || !strings.Contains(said, "mull") {
		t.Errorf("of a mistake it says %q, and ends with %d", said, code)
	}
}
