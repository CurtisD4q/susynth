package soundfile

import (
	"strings"
	"testing"
)

// The sound file belongs to no language: Merge is given the language's
// comment mark and nothing else of it. These tests run a made-up set, in
// no language this program has, through Merge with other marks.

// marks are comment marks of live-coding languages: Glicol's, and three
// it is not (Ruby and Python's, Haskell and Lua's, Lisp's).
var marks = []string{"//", "#", "--", ";;"}

const seamSound = `lead plays Kars
set "Surge XT" "Cutoff" 0.4
set "Surge XT" "Resonance" 0.2
drums through Reverb
bass plays Surge XT
keys plays sfz piano
bass level 0.5
preset "Surge XT" lib:presets/Deep Sub.fxp
preset "Dexed" Bell
mix lead level 0.7
`

// seamSet is a set in a made-up language whose comments start with mark.
func seamSet(mark string) []string {
	return []string{
		mark + ` set "surge xt" "cutoff" 0.9`,
		mark + ` drums through Chorus`,
		mark + ` lead plays Surge XT`,
		`d1 $ sound "bd*4" |> gain 0.8`,
		"\t" + mark + ` pad plays Dexed preset Mine`,
		``,
		`loop { play 60; sleep 1 }`,
	}
}

func TestMergeWithAnyCommentMark(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_DATA", t.TempDir())
	sf, err := Parse(strings.NewReader(seamSound))
	if err != nil || len(sf.Problems) > 0 {
		t.Fatal(err, sf.Problems)
	}
	lib := libPath("presets/Deep Sub.fxp")
	for _, mark := range marks {
		set := seamSet(mark)
		got := strings.Split(strings.TrimRight(sf.Merge(strings.Join(set, "\n")+"\n", mark), "\n"), "\n")
		// the set's lines keep their numbers: each is where it was, and
		// only the plays line a preset landed on has grown
		if len(got) < len(set) {
			t.Fatalf("%s: the merged set lost lines: %q", mark, got)
		}
		for i, l := range set {
			want := l
			if i == 2 {
				want += " preset " + lib // the file's preset, on the set's own plays line
			}
			if got[i] != want {
				t.Errorf("%s: line %d is %q, want %q", mark, i+1, got[i], want)
			}
		}
		// the sound file's lines follow as that language's comments, in
		// the file's order, less those the set has a line for: lead
		// plays, the cutoff, drums through
		want := []string{
			mark + ` set "Surge XT" "Resonance" 0.2`,
			mark + ` bass plays Surge XT preset ` + lib,
			mark + ` keys plays sfz piano`,
			mark + ` bass level 0.5`,
		}
		if added := got[len(set):]; strings.Join(added, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: added\n%s\nwant\n%s", mark, strings.Join(added, "\n"), strings.Join(want, "\n"))
		}
	}
}

// A comment in another language's mark is not the set's own word: only
// lines under the mark Merge was given win over the sound file's.
func TestOnlyTheGivenMarkWins(t *testing.T) {
	sf, _ := Parse(strings.NewReader("drums through Reverb\n"))
	for _, mark := range marks {
		for _, other := range marks {
			got := sf.Merge(other+" drums through Chorus\ncode\n", mark)
			kept := strings.HasSuffix(got, mark+" drums through Reverb\n")
			if kept == (other == mark) {
				t.Errorf("set comments in %q, merged with %q: the file's line kept is %v\n%s", other, mark, kept, got)
			}
		}
	}
}
