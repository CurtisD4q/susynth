package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/live"
)

func TestPlainText(t *testing.T) {
	for in, want := range map[string]string{
		"~bass: saw\t60 é 音 \\kick\r\n\n": "~bass: saw\t60 é 音 \\kick\r\n\n",
		"a\x1b]0;title\x07b\x1b[31mc":     "abc",
		"a\x1b]52;c;aGk=\x1b\\b":          "ab",
		"a\x1b":                           "a",
		"a\x9b31m\u009b31mb\x7f\x08c":     "a31m31mbc",
		"over\rwritten":                   "overwritten",
		"a\u202eb":                        "a<U+202E>b",
		"a\ufffdb":                        "a\ufffdb",
	} {
		if got := string(plainText([]byte(in))); got != want {
			t.Errorf("%q is said as %q, want %q", in, got, want)
		}
	}
}

// What a set says, in a note's words or a file's name, reaches the
// terminal as plain text.
func TestNotesAreSaidPlainly(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stderr
	os.Stderr = w
	printNotes("a\x1b[2J.glicol", []live.Note{{Kind: "err", Line: 1, Text: "found \x1b]0;hello\x07 x"}, {Kind: "log", Warn: true, Text: "\u009b2Jy"}})
	os.Stderr = was
	w.Close()
	b, _ := io.ReadAll(r)
	if got := string(b); got != "a.glicol:1: found  x\nwarning: 2Jy\n" {
		t.Errorf("%q", got)
	}
}

// Every command says things through stdout and stderr (plain.go). What goes
// to os.Stdout or os.Stderr itself is listed here, with why it may.
func TestCommandsSayThingsPlainly(t *testing.T) {
	may := map[string]string{
		"string(b)":     "JSON, for a program",
		`"\r`:           "a number that counts up in its place",
		"NewEncoder(":   "JSON, for a program",
		"Stdout.Write(": "a file, as it was asked for",
		"Serve(":        "the program that asked",
		"selfinstall":   "it says nothing of a set",
		"installStems(": "it says nothing of a set",
		"cmd.Stdout":    "another program's own words",
		"Stdout.Stat":   "nothing is said",
	}
	direct := regexp.MustCompile(`os\.Std(out|err)|fmt\.Print`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "plain.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
	lines:
		for i, l := range strings.Split(string(b), "\n") {
			if !direct.MatchString(l) {
				continue
			}
			for ok := range may {
				if strings.Contains(l, ok) {
					continue lines
				}
			}
			t.Errorf("%s:%d says it past plain.go: use stdout or stderr\n%s", f, i+1, l)
		}
	}
}

// JSON has the same in it for a program, and nothing that steers a terminal.
func TestJSONIsPlain(t *testing.T) {
	was := map[string]string{"name": "a\u009b31m \u202eb\x7f é 😀 \n"}
	b, err := json.Marshal(was)
	if err != nil {
		t.Fatal(err)
	}
	out := escapeJSON(b)
	if bytes.ContainsFunc(out, steers) {
		t.Errorf("%q", out)
	}
	if !bytes.Contains(out, []byte("é 😀")) {
		t.Errorf("what is plain is changed: %q", out)
	}
	var is map[string]string
	if err := json.Unmarshal(out, &is); err != nil || is["name"] != was["name"] {
		t.Errorf("%q is read back as %q, %v", out, is["name"], err)
	}
}
