package glicol

import (
	"strings"
	"testing"
)

const threeLines = "// bpm 120\nkick: seq 60 60 >> bd 0.3\n\n// the bass\nbass: seq 36 _ 39 _ >> sawsynth 0.01 0.2\n  >> mul 0.3\n"

func TestARewriteCountsLinesAsTheSetHasThem(t *testing.T) {
	s := Parse(threeLines)
	r := s.Rewrite()
	if r.Changed() || r.Text() != threeLines {
		t.Fatalf("nothing asked, and the text is %q", r.Text())
	}
	r.Above(2, "// kick through reverb")
	r.SetLine(1, "// bpm 140")
	r.Delete(4)
	r.Above(5, "// bass plays Surge XT")
	r.Above(5, "// bass through distortion")
	if !r.SetSpan(5, 10, 12, "38") || !r.SetSpan(5, 15, 17, "41") || !r.SetSpan(6, 9, 12, "0.25") {
		t.Fatal("a part of a line could not be put anew")
	}
	want := "// bpm 140\n// kick through reverb\nkick: seq 60 60 >> bd 0.3\n\n// bass plays Surge XT\n// bass through distortion\nbass: seq 38 _ 41 _ >> sawsynth 0.01 0.2\n  >> mul 0.25\n"
	if got := r.Text(); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	for n, w := range map[int]int{1: 1, 2: 3, 3: 4, 4: 0, 5: 7, 6: 8, 7: 9, 8: 0, 0: 0} {
		if got := r.Where(n); got != w {
			t.Errorf("line %d is now on %d, want %d", n, got, w)
		}
	}
	if !r.Changed() || s.Code != threeLines {
		t.Error("the Set was changed, or the Rewrite says it changes nothing")
	}
}

func TestPartsOfALineThatOverlapAreRefused(t *testing.T) {
	r := Parse("a: seq 60 62 64").Rewrite()
	if !r.SetSpan(1, 7, 9, "61") {
		t.Fatal("the first part")
	}
	for _, p := range [][2]int{{8, 10}, {7, 9}, {6, 8}, {0, 99}, {-1, 2}, {5, 4}} {
		if r.SetSpan(1, p[0], p[1], "x") {
			t.Errorf("%v was taken", p)
		}
	}
	if r.SetSpan(2, 0, 1, "x") {
		t.Error("a line the set has not")
	}
	if !r.SetSpan(1, 9, 9, " 61") || !r.SetSpan(1, 13, 15, "é5") {
		t.Fatal("parts that only touch")
	}
	if got := r.Text(); got != "a: seq 61 61 62 é5" {
		t.Errorf("%q", got)
	}
}

func TestWhatIsAddedGoesAfterTheLastLineThatIsNotBlank(t *testing.T) {
	for code, want := range map[string]string{
		"a: sin 440\n\n\n": "a: sin 440\n\nb: sin 220\nc: sin 110\n// move 1 level a 0.5",
		"a: sin 440":       "a: sin 440\n\nb: sin 220\nc: sin 110\n// move 1 level a 0.5",
		"":                 "b: sin 220\nc: sin 110\n// move 1 level a 0.5",
		"\n  \n":           "b: sin 220\nc: sin 110\n// move 1 level a 0.5",
	} {
		r := Parse(code).Rewrite()
		r.Append(true, "b: sin 220\r\nc: sin 110\n\n")
		r.Append(false, "// move 1 level a 0.5\n")
		r.Append(true, "\n")
		if got := r.Text(); got != want || !r.Added() {
			t.Errorf("%q: got %q, want %q", code, got, want)
		}
	}
}

func TestACommentAboutAChainGoesUnderItsOthers(t *testing.T) {
	s := Parse(threeLines)
	if got := s.ChainComments("bass"); len(got) != 1 || got[0] != 4 {
		t.Errorf("the bass's comments: %v", got)
	}
	if got := s.ChainComments("kick"); len(got) != 1 || got[0] != 1 {
		t.Errorf("the kick's comments: %v", got)
	}
	r := s.Rewrite()
	if !r.AboveChain("bass", "// bass through reverb") || r.AboveChain("lead", "// lead through reverb") {
		t.Fatal("which chains the set has")
	}
	if !strings.Contains(r.Text(), "// the bass\n// bass through reverb\nbass: seq") {
		t.Errorf("%s", r.Text())
	}
}

func TestSayPutsACommentWhereItsKindGoes(t *testing.T) {
	for code, want := range map[string]string{
		threeLines:                          strings.Replace(threeLines, "bpm 120", "bpm 90", 1),
		"// bpm 100\n// bpm 120\na: sin 1":  "// bpm 100\n// bpm 90\na: sin 1",
		"// A song.\n// By me.\n\na: sin 1": "// A song.\n// By me.\n// bpm 90\n\na: sin 1",
		"a: sin 1":                          "// bpm 90\na: sin 1",
		"// only words":                     "// only words\n// bpm 90",
		"":                                  "// bpm 90",
	} {
		r := Parse(code).Rewrite()
		r.Say(KindBPM, "bpm 90")
		if got := r.Text(); got != want {
			t.Errorf("%q: got %q, want %q", code, got, want)
		}
		if bpm, _ := BPM(r.Text()); bpm != 90 {
			t.Errorf("%q: the tempo is then %v", code, bpm)
		}
	}
}
