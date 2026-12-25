package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// commandLines are the lines the commands say through inWords, as they
// are written: every text in quotes given to it in this package, and the
// suggestions' lines, which are given to it as they are printed.
func commandLines(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != "inWords" {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("%s: %v", fset.Position(lit.Pos()), err)
				}
				out = append(out, s)
			}
			return true
		})
	}
	for _, sg := range suggestions {
		out = append(out, sg.About)
	}
	if len(out) < 10 {
		t.Fatalf("only %d lines found: has inWords another name now?", len(out))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// glicolsWords are the words that are Glicol's, and that a set in another
// language must not be told.
var glicolsWords = regexp.MustCompile(`(?i)\bchains?\b|\bseqs?\b|glicol|//`)

// inTaps has the commands read their sets in the test language until the
// test ends.
func inTaps(t *testing.T) {
	was := language
	language = langtest.Taps.Reader
	t.Cleanup(func() { language = was })
}

// What the commands say to Glicol is, to the character, what they said
// before their lines took a language's words: testdata/words_glicol.txt
// holds every line as Glicol is told it. UPDATE_WORDS=1 writes the file;
// a line there changes only when what the program says is meant to.
func TestCommandsSayToGlicolWhatTheySaid(t *testing.T) {
	var got []string
	for _, l := range commandLines(t) {
		said := inWords(l)
		if strings.ContainsAny(said, "{}") || strings.Contains(said, "[[") || strings.Contains(said, "||") {
			t.Errorf("a placeholder is left in what Glicol is told: %q", said)
		}
		got = append(got, strconv.Quote(said))
	}
	slices.Sort(got)
	text := strings.Join(got, "\n") + "\n"
	const golden = "testdata/words_glicol.txt"
	if os.Getenv("UPDATE_WORDS") != "" {
		if err := os.WriteFile(golden, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != text {
		t.Errorf("what the commands say to Glicol has changed. It is now:\n%s\nand %s has:\n%s", text, golden, want)
	}
}

// A set in another language is told none of Glicol's words: every line
// the commands say through inWords, said for the test language, has no
// chain, seq, Glicol or // in it.
func TestCommandsSayNoneOfGlicolsWordsToAnotherLanguage(t *testing.T) {
	inTaps(t)
	for _, l := range commandLines(t) {
		said := inWords(l)
		if w := glicolsWords.FindString(said); w != "" {
			t.Errorf("%q is said to a set in taps: %q", w, said)
		}
		if strings.ContainsAny(said, "{}") || strings.Contains(said, "[[") {
			t.Errorf("a placeholder is left in what taps is told: %q", said)
		}
	}
	// and as two commands print them: a plug-in's lines, and the sounds
	// susynth find knows
	short := shortPlugin(plugin.Info{Name: "Kars", Kind: plugin.Instrument}, nil, nil, "")
	if !strings.Contains(short, "# NAME plays Kars") || glicolsWords.MatchString(short) {
		t.Errorf("a plug-in's lines for taps:\n%s", short)
	}
	sounds := everySound()
	if len(sounds) == 0 {
		t.Fatal("susynth find knows no sounds")
	}
	said := 0
	for _, s := range sounds {
		if strings.HasPrefix(s.Set, "# NAME plays") {
			said++
		}
		if strings.Contains(s.Set, "//") {
			t.Errorf("%s is written for taps as %q", s.Name, s.Set)
		}
	}
	if said == 0 {
		t.Error("no sound is written for taps as a comment of its own")
	}
}
