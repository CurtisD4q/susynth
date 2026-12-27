package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A song is rendered whole where its sections, or its tempo, are what its
// JavaScript writes.
func TestASongThatJavaScriptWritesIsRenderedWhole(t *testing.T) {
	const chain = "a: seq 60 60 >> trisynth 0.01 0.1 >> mul 0.2\n"
	for name, code := range map[string]string{
		"sections": "// bpm 240\n##\nvar t = \"\";\nfor (var i = 0; i < 3; i++) t += \"// section s\" + i + \" 1 bars: a\\n\";\nreturn t\n#\n" + chain,
		"tempo":    "// section s 3 bars: a\n##setBPM(240)#\n" + chain,
	} {
		in := filepath.Join(t.TempDir(), "s.glicol")
		out := in + ".wav"
		if err := os.WriteFile(in, []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		if render([]string{"-o", out, in}) != 0 {
			t.Fatalf("%s: not rendered", name)
		}
		// three bars of a second, and four for what rings on, in 16 bits and two channels
		st, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if secs := st.Size() / (48000 * 4); secs < 7 || secs > 11 {
			t.Errorf("%s: %d bytes, which is not 7 seconds", name, st.Size())
		}
	}
}
