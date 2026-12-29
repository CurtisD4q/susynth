package plan

import (
	"slices"
	"testing"
)

// A drum word is found on every line that sounds a part by it, a section's own
// line too, and is made a sample there without a change to anything else.
func TestTheDrumWordsOfAPlan(t *testing.T) {
	const text = `tempo: 120
key: A minor
section a 1 bar
  parts: kick hat
section b 1 bar like a
  kick sound: 808 kick, dirty   (guess: "loud, and dirty")
part kick
  sound: dry, Kick ,decay 100 ms
  rhythm: x _ x _
part hat
  sound: noise, short
  rhythm: x x x x
`
	p, problems := Read(text)
	if Failed(problems) {
		t.Fatal(problems)
	}
	uses := p.DrumsUsed()
	if want := []DrumUse{{"808 kick", "kick", 6}, {"kick", "kick", 8}}; !slices.Equal(uses, want) {
		t.Fatalf("%+v", uses)
	}
	got := WithSample(WithSample(text, uses[0], "deep_one"), uses[1], "kick")
	want := `tempo: 120
key: A minor
section a 1 bar
  parts: kick hat
section b 1 bar like a
  kick sound: sample deep_one, dirty   (guess: "loud, and dirty")
part kick
  sound: dry, sample kick ,decay 100 ms
  rhythm: x _ x _
part hat
  sound: noise, short
  rhythm: x x x x
`
	if got != want {
		t.Errorf("made\n%s", got)
	}
	if q, _ := Read(got); q.Parts[0].Sound.Source != "sample" || q.Parts[0].Sound.Name != "kick" || q.Parts[0].Sound.Set["decay"] != 100 || len(q.DrumsUsed()) != 0 {
		t.Errorf("reads as %+v", q.Parts[0].Sound)
	}
	for word, want := range map[string][]string{"kick": {"kick"}, "808 kick": {"808_kick", "808kick"}} {
		if got := SampleNames(word); !slices.Equal(got, want) {
			t.Errorf("%s: %q", word, got)
		}
	}
}
