package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tools that look at a set look at it as its JavaScript writes it: the
// chains and the sections that come of it are there, and what is said of one of
// its lines names the line of the file.
func TestTheToolsSeeWhatJavaScriptWrites(t *testing.T) {
	const code = "// bpm 240\n##\nvar t = \"\";\nfor (var i = 0; i < 3; i++) t += \"// section s\" + i + \" 1 bars: bass keys kick\\n\";\nreturn t\n#\n" +
		"##return [\"bass\", \"keys\"].map((n, i) => n + \": seq \" + (\"_\" + (36 + 24 * i)).repeat(4).replaceAll(\"_\", \" \") + \" >> trisynth 0.01 0.2 >> mul 0.2\").join(\"\\n\")#\n" +
		"kick: seq 60 60 >> bd 0.1 >> mul 0.4\n// kick pan 0.5\n"
	in := filepath.Join(t.TempDir(), "s.glicol")
	if err := os.WriteFile(in, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(cmd func([]string) int, args ...string) string {
		t.Helper()
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		out, errs := os.Stdout, os.Stderr
		os.Stdout, os.Stderr = w, w
		code := cmd(append(args, in))
		os.Stdout, os.Stderr = out, errs
		w.Close()
		b, _ := io.ReadAll(r)
		if code != 0 {
			t.Errorf("it ended with %d", code)
		}
		return string(b)
	}
	has := func(said string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(said, want) {
				t.Errorf("it does not say %q:\n%s", want, said)
			}
		}
	}
	has(run(check), "ok: 3 chain(s) heard", "s.glicol:9: warning: // kick pan 0.5 is not read")
	// what nothing reads is said once, at its line in the file, the first
	// time it is heard and the next, when the sections are remembered
	const unread = "s.glicol:9: // kick pan 0.5 is not read"
	for range 2 {
		if said := run(hearCmd); strings.Count(said, "kick pan 0.5 is not read") != 1 || !strings.Contains(said, unread) {
			t.Errorf("hear says of a line that nothing reads:\n%s", said)
		}
	}
	has(run(hearCmd), "\ns0 ", "\ns1 ", "\ns2 ", "bass keys kick")
	has(run(hearCmd, "-section", "s1"), "\ns1 ")
	has(run(balance), "bass ", "keys ", "kick ")
	has(run(balance, "-w"), "wrote 3 level lines")
	b, _ := os.ReadFile(in)
	// the same of a song that its author wrote out
	plain := "// bpm 240\n// section a 1 bars: kick\n// section b 1 bars: kick\nkick: seq 60 60 >> bd 0.1\n// kick pan 0.5\n"
	if err := os.WriteFile(in, []byte(plain), 0o644); err != nil {
		t.Fatal(err)
	}
	if said := run(hearCmd); strings.Count(said, "s.glicol:5: // kick pan 0.5 is not read") != 1 {
		t.Errorf("hear says of a song written out:\n%s", said)
	}
	has(string(b), "return t\n#\n", "// bass level ", "return [\"bass\", \"keys\"].map")
}
