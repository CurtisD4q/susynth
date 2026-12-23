package songmodel

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/lang/langtest"
)

// A set in the tests' toy language has a song, and its arrangement is
// changed in the language's own comments.
func TestSetOfAnotherLanguage(t *testing.T) {
	code := "# bpm 100\n# section intro 4 bars: tune\n# section verse 8 bars: all\n# verse tempo 120\ntempo 100\ntune: 60 _ 62\nkick!: x _ x _\n"
	set := SetOf(code, langtest.Taps.Read(code), langtest.Taps.Describe(), nil)
	if len(set.Parts) != 2 || !set.Hears("tune") || set.Hears("bass") || len(set.Song.Sections) != 2 || set.Tempo != 100 {
		t.Fatalf("parts %+v, song %+v, tempo %v", set.Parts, set.Song, set.Tempo)
	}
	text := func(r *Rewrite, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return r.Text()
	}
	if got := text(set.ToggleInSection(0, "kick")); !strings.Contains(got, "\n# section intro 4 bars: all\n") {
		t.Errorf("toggling kick into the intro gives:\n%s", got)
	}
	if got := text(set.SetSectionTempo(0, 90)); !strings.Contains(got, "# section intro 4 bars: tune\n# intro tempo 90\n") {
		t.Errorf("a tempo for the intro gives:\n%s", got)
	}
	if got := text(set.SetSectionKey(1, -2)); !strings.Contains(got, "# verse tempo 120\n# verse key -2\n") {
		t.Errorf("a key for the verse gives:\n%s", got)
	}
	if got := text(set.SetSongRepeat(true)); !strings.Contains(got, "# verse tempo 120\n# song repeat\n") {
		t.Errorf("song repeat gives:\n%s", got)
	}
	r, name, err := set.AddSection(1)
	if err != nil || name != "verse2" || !strings.Contains(r.Text(), "# section verse2 8 bars: all\n") {
		t.Errorf("a section added: %q, %v", name, err)
	}
	if _, err := set.ToggleInSection(0, "bass"); err == nil || strings.Contains(err.Error(), "chain") || strings.Contains(err.Error(), "//") {
		t.Errorf("a part that is not there: %v", err)
	}
	if _, err := set.ToggleInSection(0, "tune"); err == nil || strings.Contains(err.Error(), "chain") {
		t.Errorf("the last part of a section: %v", err)
	}
	rw := set.Rewrite()
	rw.Comment(KindSwing, "tune", "tune swing 60%")
	if got := rw.Text(); !strings.Contains(got, "# tune swing 60%\ntune: 60 _ 62\n") {
		t.Errorf("a swing comment gives:\n%s", got)
	}
}
