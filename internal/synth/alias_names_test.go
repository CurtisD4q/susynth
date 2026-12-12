package synth

import "testing"

// Every alias plays a sample that is really carried, has a length, and is
// not a name Glicol's own set already has.
func TestAliasesPlay(t *testing.T) {
	for _, p := range SampleAliases() {
		if _, own := builtinInfo()[p[0]]; own {
			t.Errorf("\\%s is one of Glicol's own samples: it needs no alias", p[0])
		}
		sm, err := GlicolSample(p[0])
		if err != nil || sm == nil || len(sm.Data) == 0 {
			t.Errorf("\\%s -> %s: %v, %v", p[0], p[1], sm, err)
		}
		if _, ok := SampleSeconds(p[0]); !ok {
			t.Errorf("\\%s has no length", p[0])
		}
	}
}

func TestUnknownNamesStayUnknown(t *testing.T) {
	for _, n := range []string{"casio", "bd", "bass1", "nosuch"} {
		if sm, err := GlicolSample(n); sm != nil || err != nil {
			t.Errorf("%s: %v, %v", n, sm, err)
		}
	}
}

func TestAliasIsCaseBlind(t *testing.T) {
	if to, ok := SampleAlias("808HH"); !ok || to != "808ch" {
		t.Errorf("808HH -> %q, %v", to, ok)
	}
}
