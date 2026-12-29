package main

import (
	"fmt"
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

// A script that writes nothing and says nothing may have forgotten its return: check hints at it, where
// it begins, and the set plays. One that means to write nothing, or tells of it, is let be.
func TestCheckHintsAtAScriptThatWroteNothing(t *testing.T) {
	const hint = "this script wrote nothing: is a `return` missing?"
	const plays = "\na: sin 440 >> mul 0.1\n"
	for what, c := range map[string]struct {
		js   string
		line int // of the hint; 0: there is none
	}{
		"it forgets its return":      {"b: seq 60 >> bd 0.1 // é\n##\nvar x = [1, 2].map(i => i * 2);\nx.join(\"\\n\");\n#", 3},
		"the second of two":          {"##return \"// one\"#\n##var x = 1; x + 1;#", 3},
		"it returns nothing":         {"##var x = 1; return \"\";#", 0},
		"it warns":                   {"##if (false) warn(\"no\"); 1;#", 0},
		"it logs":                    {"##log(\"here\");#", 0},
		"it sets the tempo":          {"##setBPM(90);#", 0},
		"it is empty":                {"## #", 0},
		"it writes":                  {"##\"// two\"#", 0},
		"there is none":              {"", 0},
		"it fails, and that is said": {"##nothing.like(1);#", 0},
	} {
		in := filepath.Join(t.TempDir(), "s.glicol")
		if err := os.WriteFile(in, []byte("// bpm 120\n"+c.js+plays), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, json := range []bool{true, false} {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			args, out, errs := []string{in}, os.Stdout, os.Stderr
			want := fmt.Sprintf("%s:%d: note: %s", in, c.line, hint)
			if json {
				args, want = []string{"-json", in}, fmt.Sprintf(`"line": %d,`, c.line)
			}
			os.Stdout, os.Stderr = w, w
			code := check(args)
			os.Stdout, os.Stderr = out, errs
			w.Close()
			b, _ := io.ReadAll(r)
			said := string(b)
			if n := strings.Count(said, hint); code != 0 || (c.line > 0) != (n == 1) || c.line > 0 && !strings.Contains(said, want) {
				t.Errorf("%s: it ended with %d, and says:\n%s", what, code, said)
			}
		}
	}
}
