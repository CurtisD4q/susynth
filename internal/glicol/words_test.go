package glicol

import (
	"strings"
	"testing"
)

func TestExplain(t *testing.T) {
	for _, c := range []struct {
		msg, line string
		col       int
		want      string
	}{
		{"expected [EOI, reference]", "b: sin 220 >> wat 3", 15,
			"Glicol expected a chain's name (such as ~lfo) or the end of the line, and found “wat”. There is no node called wat"},
		{"expected [node]", "o: sin 440 >> lfp 300.0 1.0", 15,
			"Glicol expected a node (such as sin, seq or mul), and found “lfp”. There is no node called lfp; did you mean lpf?"},
		{"expected [node]", "o: sin 440 >> plat 0.2", 15,
			"Glicol expected a node (such as sin, seq or mul), and found “plat”. There is no node called plat; did you mean plate?"},
		{"expected [line]", "# drums", 1,
			"Glicol expected a chain's name and a colon (such as o:), and found “#”. Comments in Glicol start with //"},
		{"expected [line]", "live_loop :drums do", 1,
			"Glicol expected a chain's name and a colon (such as o:), and found “live_loop”. That is Sonic Pi; a Glicol chain is a name, a colon and nodes joined by >>"},
		{"expected [EOI]", "o: sin 440 ", 12, "Glicol expected the end of the line"},
		{"expected [EOI, reference]", "o: sin 440 >> lfp 300.0 1.0", 19,
			"Glicol expected a chain's name (such as ~lfo) or the end of the line, and found “300.0”. There is no node called lfp; did you mean lpf?"},
		{"expected [EOI, reference]", "o: sin 440 >> mul ~lfo 2", 24,
			"Glicol expected a chain's name (such as ~lfo) or the end of the line, and found “2”"},
		{"expected [block]", "# drums", 1,
			"Glicol expected a chain's name and a colon (such as o:), and found “#”. Comments in Glicol start with //"},
		{"there is no chain called ~lfo", "", 0, "there is no chain called ~lfo"},
	} {
		if got := Explain(c.msg, c.line, c.col); got != c.want {
			t.Errorf("Explain(%q, %q, %d)\n got %s\nwant %s", c.msg, c.line, c.col, got, c.want)
		}
	}
}

func TestAdvise(t *testing.T) {
	if got := Advise("sendpass: no release of Glicol has made it"); !strings.HasSuffix(got, "Instead: use the ~chain itself where it is wanted, or mix ~a ~b") {
		t.Error(got)
	}
	if got := Advise("expr: \"q\" cannot be worked out"); got != "expr: \"q\" cannot be worked out" {
		t.Error(got)
	}
}

func TestVersion(t *testing.T) {
	for code, want := range map[string]string{
		"o: sin 440":                             "0.13.4",
		"// glicol: 0.13.5\no: sin 440":          "0.13.5",
		"//glicol: v0.13.5":                      "0.13.5",
		"// glicol: 0.13.4 fixed":                "0.13.4",
		"// glicol: fixed\n// glicol: 0.13.5":    "0.13.5",
		"// glicol: 0.14.0":                      "0.13.4",
		"o: sin 440 // glicol: 0.13.5":           "0.13.4",
		"// glicol: 0.13.5\n// glicol: 0.13.4\n": "0.13.4",
	} {
		if got := Version(code); got != want {
			t.Errorf("%q: %s, want %s", code, got, want)
		}
	}
	if !FixedFilters("// glicol: 0.13.4, fixed") {
		t.Error("fixed beside a version is not read")
	}
	for code, why := range map[string]string{
		"// glicol: 0.14.0\no: sin 440":       "carries Glicol 0.13.4 and 0.13.5",
		"// glicol: next\no: sin 440":         "carries Glicol",
		"// glicol: loud\no: sin 440":         "is not known",
		"// glicol: 0.13.5 fixed\no: sin 440": "fixed is for Glicol 0.13.4",
		"// glicol: 0.13.5\no: sin 440":       "",
		"// glicol: 0.13.4 fixed\no: sin 440": "",
	} {
		ms := Parse(code).engineMistakes()
		if why == "" && len(ms) != 0 || why != "" && (len(ms) != 1 || ms[0].Line != 1 || !strings.Contains(ms[0].Text, why)) {
			t.Errorf("%q: %+v, want %q", code, ms, why)
		}
	}
}

func TestFixedFilters(t *testing.T) {
	if !FixedFilters("// bpm 120\n  // glicol: fixed\no: sin 440") || !FixedFilters("//glicol:Fixed") {
		t.Error("// glicol: fixed is not read")
	}
	if FixedFilters("o: sin 440 // glicol: fixed") || FixedFilters("// glicol fixed") || FixedFilters("o: sin 440") {
		t.Error("fixed filters with no // glicol: fixed line")
	}
	m := Mistakes("// glicol: 0.14\no: sin 440")
	if len(m) != 1 || m[0].Line != 1 || !strings.Contains(m[0].Text, "0.14: this program carries Glicol 0.13.4 and 0.13.5") {
		t.Errorf("%v", m)
	}
}
