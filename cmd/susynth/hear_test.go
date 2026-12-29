package main

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/internal/hear"
)

// A set is heard with its clash, on the line that has the notes, in the
// section it is in, and a section alone is the same lines.
func TestHearing(t *testing.T) {
	code := strings.Join([]string{
		"// bpm 120", "// glicol: fixed",
		"// section a 2 bars: lead bass", "// section b 2 bars: lead keys bass", "// a level -12 dB",
		"// pattern rise: 76 _ 77 _", "// lead in b: rise",
		"lead: seq 72 _ 74 _ >> trisynth 0.01 0.6 >> mul 0.3",
		"keys: seq 64 64 >> trisynth 0.01 0.9 >> mul 0.3",
		"bass: seq 36 >> trisynth 0.01 0.9 >> mul 0.5", ""}, "\n")
	played, err := listen("x.glicol", code, false, false, nil)
	h, parts := hearSaid(code, played)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Sections) != 2 || strings.Join(h.Sections[1].Parts, " ") != "lead keys bass" || h.Sections[0].Notes != 3 || h.Sections[1].Notes != 5 {
		t.Fatalf("%+v", h.Sections)
	}
	if d := h.Sections[1].DB - h.Sections[0].DB; d < 11 || d > 16 {
		t.Errorf("b is %.1f dB over a", d)
	}
	var clash string
	for _, f := range h.Findings {
		if f.Kind == "clash" {
			clash += f.What
			if f.Section != "b" || f.Line != 6 {
				t.Errorf("%+v", f)
			}
		}
	}
	if !strings.Contains(clash, "lead F5 and keys E4") {
		t.Errorf("clash: %q in %+v", clash, h.Findings)
	}
	if !strings.Contains(parts["lead"], "pattern rise") || strings.Contains(parts["bass"], "pattern") {
		t.Errorf("about: %q", parts)
	}
	alone, err := oneSection(code, "b")
	if err != nil {
		t.Fatal(err)
	}
	played, err = listen("x.glicol", alone, false, false, nil)
	h, _ = hearSaid(alone, played)
	if err != nil || len(h.Sections) != 1 || h.Sections[0].Notes != 5 || strings.Count(alone, "\n") != strings.Count(code, "\n") {
		t.Errorf("%v %+v", err, h.Sections)
	}
	if text := hearText(heardSet{Report: h}, false); !strings.Contains(text, "[line 6]") || !strings.Contains(text, "lead keys bass") {
		t.Error(text)
	}
	if _, err := oneSection(code, "c"); err == nil || !strings.Contains(err.Error(), "a, b") {
		t.Error(err)
	}
}

// hearSaid is what is said of a hearing, and what is written of each part.
func hearSaid(code string, h heard) (hear.Report, map[string]string) {
	set := glicoltest.Set(code)
	parts := map[string]string{}
	for _, n := range set.HeardParts() {
		parts[n] = aboutChain(set, n)
	}
	return hear.Listen(h.Song), parts
}
