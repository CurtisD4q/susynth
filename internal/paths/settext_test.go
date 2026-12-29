package paths_test

import (
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"

	"github.com/CurtisD4q/susynth/internal/paths"
)

func TestSetText(t *testing.T) {
	for in, want := range map[string]string{
		"":                                       "",
		"a: sin 440\n\n b\t\n":                   "a: sin 440\n\n b\t\n",
		"a\r\nb\r\n":                             "a\nb\n",
		"a\rb\r":                                 "a\nb\n",
		"a\r\n\rb\n\r\nc":                        "a\n\nb\n\nc",
		"\ufeffa\r\n\ufeffb":                     "a\n\ufeffb", // only at the start
		"\ufeff":                                 "",
		"a:\u00a0sin\u202f440":                   "a: sin 440",
		"\u00a0\u00a0play 60":                    "  play 60",
		"puts \"a\u00a0b\"\u00a0":                "puts \"a\u00a0b\" ",
		"puts 'a\u00a0b',\u00a0`c\u00a0d`":       "puts 'a\u00a0b', `c\u00a0d`",
		"puts \"a\\\"\u00a0b\"":                  "puts \"a\\\"\u00a0b\"",
		"# don't\u00a0stop, it's\u00a0fine":      "# don't stop, it's fine",
		"# an open \"quote\u00a0here\nb:\u00a0c": "# an open \"quote here\nb: c",
		"\xff\u00a0\xfe é\u00a0音 \\kick\u00a0\n": "\xff \xfe é 音 \\kick \n",
	} {
		got := paths.SetText(in)
		if got != want {
			t.Errorf("%q is %q, and not %q", in, got, want)
		}
	}
}

// Text that has only \n in it is the same bytes; any other has its characters in the columns they were in.
func FuzzSetText(f *testing.F) {
	for _, s := range []string{"a\nb\n", "\ufeffa\r\nb\rc", "x\u00a0\"\u00a0'\"\u202f'", "\\\"\u00a0\"", "\r\r\n\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := paths.SetText(s)
		plain := true
		for i, r := range s {
			plain = plain && r != '\r' && r != '\u00a0' && r != '\u202f' && (i > 0 || r != '\ufeff')
		}
		if plain && got != s {
			t.Errorf("%q is %q", s, got)
		}
		returns, bom := 0, 0
		for i, r := range s {
			if r == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				returns++
			}
			if i == 0 && r == '\ufeff' {
				bom = 1
			}
		}
		if n := utf8.RuneCountInString(s) - returns - bom; utf8.RuneCountInString(got) != n {
			t.Errorf("%q is %q: %d characters, and not %d", s, got, utf8.RuneCountInString(got), n)
		}
	})
}

func TestReadSetLeavesTheFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.set")
	const raw = "\ufeffone\r\ntwo\r"
	if err := os.WriteFile(file, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := paths.ReadSet(file); err != nil || string(b) != "one\ntwo\n" {
		t.Errorf("%q, %v", b, err)
	}
	if b, _ := os.ReadFile(file); string(b) != raw {
		t.Errorf("the file is %q now", b)
	}
}
