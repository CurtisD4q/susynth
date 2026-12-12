package synth

import "testing"

// Every glicol.org name plays a sample that is really carried.
func TestGlicolOrgNamesPlay(t *testing.T) {
	for _, p := range GlicolOrgNames() {
		sm, err := GlicolSample(p[0])
		if err != nil || sm == nil || len(sm.Data) == 0 {
			t.Errorf("\\%s -> %s: %v, %v", p[0], p[1], sm, err)
		}
		if _, ok := SampleSeconds(p[0]); !ok {
			t.Errorf("\\%s has no length", p[0])
		}
	}
}

func TestGlicolOrgUnknownStaysUnknown(t *testing.T) {
	if sm, err := GlicolSample("casio"); sm != nil || err != nil {
		t.Errorf("casio: %v, %v", sm, err)
	}
}

func TestGlicolOrgIsCaseBlind(t *testing.T) {
	if to, ok := GlicolOrgAlias("808BD"); !ok || to != "bd_808" {
		t.Errorf("808BD -> %q, %v", to, ok)
	}
}
