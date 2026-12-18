package glicol

import (
	"strings"
	"testing"
)

// A chain is lifted out with the chains it uses and the comments about it,
// and nothing else of the set.
func TestAChainIsLiftedWithWhatItUses(t *testing.T) {
	set := "// bpm 120\n// swing 60\n\nkick: seq 60 60 >> bd 0.3\n\n// a line about nothing\n// lead vel 100 - 60\n// lead plays sfz piano\nlead: seq 60 _ 62 64 >> sawsynth 0.01 0.1\n  >> lpf ~cut 2.0 >> mul ~amp\n\n~cut: sin 0.2 >> mul 300 >> add ~base\n~base: sin 0.1 >> mul 50 >> add 600\n~amp: sin 1 >> mul 0.1 >> add 0.2\n~other: sin 3\n"
	got, ok := Lift(set, "lead")
	want := "// lead vel 100 - 60\n// lead plays sfz piano\nlead: seq 60 _ 62 64 >> sawsynth 0.01 0.1\n  >> lpf ~cut 2.0 >> mul ~amp\n~cut: sin 0.2 >> mul 300 >> add ~base\n~base: sin 0.1 >> mul 50 >> add 600\n~amp: sin 1 >> mul 0.1 >> add 0.2"
	if !ok || got != want {
		t.Errorf("lifted:\n%s\nwant:\n%s", got, want)
	}
	if _, ok := Lift(set, "nothing"); ok {
		t.Error("a chain the set has not was lifted")
	}
	if got, _ := Lift(set, "kick"); got != "kick: seq 60 60 >> bd 0.3" {
		t.Errorf("kick: %q", got)
	}
}

// A preset put into a set that has its names already is given names of
// its own, everywhere it says them; into a set without them it is as it is.
func TestAPresetIsFittedIntoASet(t *testing.T) {
	preset := "// lead vel 100 -\n// lead sends 0.3 to hall\nlead: seq 60 ~a >> sawsynth 0.01 0.1 >> lpf ~cut 2.0 // the lead\n~cut: sin 0.2 >> mul 300 >> add 600\n~a: choose 60 62"
	if got := FitIn(preset, "kick: seq 60 >> bd 0.3\n"); got != preset {
		t.Errorf("changed with nothing in its way:\n%s", got)
	}
	got := FitIn(preset, "lead: sin 440 >> mul 0.1\nlead_2: sin 220 >> mul 0.1\n~cut: sin 1\n~a: choose 50\n~b: choose 51\n")
	want := "// lead_3 vel 100 -\n// lead_3 sends 0.3 to hall\nlead_3: seq 60 ~c >> sawsynth 0.01 0.1 >> lpf ~cut_2 2.0 // the lead\n~cut_2: sin 0.2 >> mul 300 >> add 600\n~c: choose 60 62"
	if got != want {
		t.Errorf("fitted:\n%s\nwant:\n%s", got, want)
	}
	// both together are a set with no chain written twice
	both := Parse("lead: sin 440 >> mul 0.1\n" + FitIn(preset, "lead: sin 440 >> mul 0.1\n"))
	seen := map[string]bool{}
	for _, c := range both.Chains {
		if seen[c.Name] {
			t.Errorf("%s is there twice", c.Name)
		}
		seen[c.Name] = true
	}
	if got := FitIn("aa: sin 1 >> mul ~aa_2\n~aa_2: sin 2", "aa: sin 3"); !strings.Contains(got, "aa_3: sin 1 >> mul ~aa_2") {
		t.Errorf("a name the preset has itself was given: %q", got)
	}
}
