package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// The guide shows the language's own lines where it shows code, and the
// file that holds the guide has none of its own: they leave with the
// language.
func TestTheGuidesCodeIsTheLanguages(t *testing.T) {
	set, traps := exampleOf(lang.ExampleGuideSet, ""), exampleOf(lang.ExampleGuideTraps, "")
	if !strings.Contains(set, "kick:") || !strings.Contains(traps, "  - ") {
		t.Fatalf("the language gives the guide %q and %q", set, traps)
	}
	if !strings.Contains(guideText(), set) || !strings.Contains(guideText(), traps) || !strings.Contains(guideText(), "A SET\n") {
		t.Error("the guide does not show what the language gives it")
	}
	src, err := os.ReadFile("guide.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, own := range []string{" >> ", "seq ", "sawsynth", `sp \`} {
		if strings.Contains(string(src), own) {
			t.Errorf("guide.go has %q in it: a line of a language's code is the language's to give", own)
		}
	}
}

// A set that a plan makes is Glicol's, with the Sonic Pi module's effects: the guide and the man page name both.
func TestWhatComposeNeedsNamesBothModules(t *testing.T) {
	for where, text := range map[string]string{"the guide": guideText(), "the man page": manPage} {
		text = strings.Join(strings.Fields(strings.ReplaceAll(text, "\n.B part\n", "\npart\n")), " ")
		if !regexp.MustCompile(`part need two modules, (the )?Glicol (module )?and (the )?Sonic Pi`).MatchString(text) {
			t.Errorf("%s does not say that compose and part need the Glicol module and the Sonic Pi module", where)
		}
	}
}
