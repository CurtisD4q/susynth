package fxhelp

import (
	"io"
	"maps"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/fx"
)

// A line that is none of the protocol's ends the talk, as it does with a language
// and with voices; what is not known inside a line does not.
func TestWhatIsNotKnown(t *testing.T) {
	for in, want := range map[string]string{
		"names\n":                           "",
		"free\t7\n":                         "", // it is gone already
		"set\t7\techo\t{\"vowel\":\"a\"}\n": "",
		"tick\t7\t64\t2\t0\n":               "",
		"later\t7\nnames\n":                 "none of susynth-fx's",
		"free\t7\tnow\n":                    "none of susynth-fx's",
		"names\n\n":                         "none of susynth-fx's",
		"new\t7\techo\tfast\tnowhere\t{}\n": "makes nothing",
		"set\t7\techo\t[1]\n":               "sets nothing",
		"tick\t7\tmany\t2\t0\n":             "no block",
	} {
		err := Serve(fx.None{}, strings.NewReader(in), io.Discard)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %v, want %q", in, err, want)
		}
	}
	for _, in := range []string{`[{"name":"echo","mix":0.5}]`, `{"effects":[{"name":"echo","mix":0.5,"later":1}],"takes":["later"]}`} {
		if n, err := ReadNames([]byte(in)); err != nil || len(n.Effects) != 1 || !n.Effects[0].Is(Named{Name: "echo", Mix: 0.5}) {
			t.Errorf("%s: %+v, %v", in, n, err)
		}
	}
	got, ok := options(`{"mix":0.5,"vowel":"a","curve":[1,2],"on":null}`)
	if !ok || !maps.Equal(got, map[string]float64{"mix": 0.5}) {
		t.Errorf("options: %v, %v", got, ok)
	}
}
