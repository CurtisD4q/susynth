package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// The panes that explain themselves with a line of code show the
// language's own: Glicol's in a Glicol set, another language's in its
// set, and none in a language that gives none.
func TestAPanesExampleIsTheLanguages(t *testing.T) {
	shown := func(a *App, open rune) string {
		a.ed = newEditor("")
		a.lineSnap = a.ed.Lines()
		a.handleKey(key{kind: kRune, r: open, alt: true})
		return strings.Join(a.drawText(120, 32), "\n")
	}
	for _, c := range []struct {
		name          string
		a             *App
		chain, sample string // what each pane shows of the language's
	}{
		{"glicol", testApp(), "bass: seq 36 _ 39 43 >> sawsynth 0.01 0.3", "loop: seq 60 >> sp \\test_bell"},
		{"taps with examples", func() *App { a := testApp(); a.lang = langtest.TapsShown; return a }(), "lead: 60 _ 64 67", "test_bell!: x _ x _"},
		{"taps", func() *App { a := testApp(); a.lang = langtest.Taps.Reader; return a }(), "", ""},
	} {
		chain, sample := shown(c.a, 'C'), shown(c.a, 'E')
		if c.chain == "" {
			if strings.Contains(chain, "a line like") || strings.Contains(sample, "A line like") || strings.Contains(chain+sample, "seq ") {
				t.Errorf("%s gives no example, and the panes show one:\n%s\n%s", c.name, chain, sample)
			}
			if !strings.Contains(chain, "is heard yet") || !strings.Contains(sample, "plays no samples yet") {
				t.Errorf("%s: the panes do not say they are empty:\n%s\n%s", c.name, chain, sample)
			}
			continue
		}
		if !strings.Contains(chain, c.chain) || !strings.Contains(sample, c.sample) {
			t.Errorf("%s: no %q or no %q in\n%s\n%s", c.name, c.chain, c.sample, chain, sample)
		}
		if c.name != "glicol" && strings.Contains(chain+sample, "sawsynth") {
			t.Errorf("%s: a pane shows Glicol's code", c.name)
		}
	}
}

// The chain panel and the sample panel hold no line of Glicol's code.
func TestThePanesHoldNoCodeOfALanguage(t *testing.T) {
	for _, file := range []string{"chainpanel.go", "samplepanel.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, own := range []string{" >> ", "seq 6", "seq 3", "sawsynth", `sp \\`} {
			if strings.Contains(string(src), own) {
				t.Errorf("%s has %q in it: a line of a language's code is the language's to give (App.example)", file, own)
			}
		}
	}
}
