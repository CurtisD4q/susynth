package glicol

import (
	"strings"
	"testing"
)

func TestAChainPlayedByHandIsGivenVoices(t *testing.T) {
	code := "// bpm 120\n// midi notes play lead\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2 // the lead\n  >> lpf 1500.0 1.0\n  >> mul 0.3\n\n// keys plays sfz piano\n// midi notes play keys\nkeys: seq 60 >> sawsynth 0.01 0.2\ntone: sin 440 >> mul 0.1\nhit: bd 0.2\n"
	if got := PlayedByGlicol(code); len(got) != 1 || got[0] != "lead" {
		t.Fatalf("played by Glicol: %v", got)
	}
	got, skipped := Voiced(code, []string{"lead"}, 2)
	want := "// bpm 120\n// midi notes play lead\nlead: mix ~lead__v0 ~lead__v1 ~lead__v2 >> lpf 1500.0 1.0 >> mul 0.3\n\n\n\n// keys plays sfz piano\n// midi notes play keys\nkeys: seq 60 >> sawsynth 0.01 0.2\ntone: sin 440 >> mul 0.1\nhit: bd 0.2\n" +
		"~lead__v0: seq 60 _ 62 _ >> sawsynth 0.01 0.2\n~lead__v1: ~midi_note1 >> sawsynth 0.01 0.2 >> mul ~midi_level1\n~lead__v2: ~midi_note2 >> sawsynth 0.01 0.2 >> mul ~midi_level2"
	if strings.TrimRight(got, "\n") != want || len(skipped) != 0 {
		t.Errorf("voiced (%v):\n%s\nwant:\n%s", skipped, got, want)
	}
	// a chain that ends at its synth; and what cannot be given voices
	got, skipped = Voiced(code, []string{"keys", "tone", "hit", "nothing"}, 1)
	if !strings.Contains(got, "\nkeys: mix ~keys__v0 ~keys__v1\n") || !strings.Contains(got, "~keys__v1: ~midi_note1 >> sawsynth 0.01 0.2 >> mul ~midi_level1") {
		t.Errorf("keys:\n%s", got)
	}
	for name, why := range map[string]string{"tone": "no synth", "hit": "nothing before it", "nothing": "not a chain"} {
		if !strings.Contains(skipped[name], why) {
			t.Errorf("%s: %q", name, skipped[name])
		}
	}
	if got, _ := Voiced(code, nil, 4); got != code {
		t.Error("code with no chain to voice was changed")
	}
	if got, _ := Voiced(code, []string{"lead"}, 0); got != code {
		t.Error("an engine with no buses was given voices")
	}
	if _, skipped := Voiced(code+"~lead__v0: sin 1\n", []string{"lead"}, 4); !strings.Contains(skipped["lead"], "already") {
		t.Errorf("names taken: %v", skipped)
	}
}
