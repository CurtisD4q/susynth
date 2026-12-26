package modhost

import (
	"testing"

	"github.com/CurtisD4q/susynth/kit/modwire"
)

func TestTheNameOfASampleToFetch(t *testing.T) {
	for s, want := range map[string]bool{"kick": true, "808hh": true, "a_1": true, "": false, "_a": false, "../x": false, "a/b": false, "a.b": false, "Kick": false, "a\n": false, "é": false,
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": true, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": false} {
		if sampleName(s) != want {
			t.Errorf("%q: %v", s, !want)
		}
	}
}

// A question crosses as it is, and not as a web page would need it: a set is
// full of >>.
func TestAQuestionIsWrittenPlainly(t *testing.T) {
	q := modwire.Question{Ask: modwire.AskRead, Code: "a: sin 440 >> mul 0.1 // <&>\n"}
	b, err := written(q)
	if err != nil || string(b) != `{"ask":"read","code":"a: sin 440 >> mul 0.1 // <&>\n"}` {
		t.Errorf("%s (%v)", b, err)
	}
}
