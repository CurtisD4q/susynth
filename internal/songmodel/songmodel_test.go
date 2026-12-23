package songmodel

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/lang/langtest"
	"github.com/susynth/susynth-glicol/internal/score"
)

// The marks of four languages: what is read is the same under each.
var marks = []string{"//", "#", "--", ";;"}

// under is the comments of a set written with mark, as a language gives them.
func under(mark string, comments ...string) []score.Line {
	var lines []string
	for _, c := range comments {
		lines = append(lines, mark+" "+c)
	}
	return score.Comments(lines, mark)
}

func TestHowLoudASongIsExported(t *testing.T) {
	for _, mark := range marks {
		for text, want := range map[string]Mastering{
			"master -14 lufs":         {LUFS: -14, Peak: -1, Line: 1},
			"master -9.5":             {LUFS: -9.5, Peak: -1, Line: 1},
			"master -16 lufs peak -2": {LUFS: -16, Peak: -2, Line: 1},
			"master -23lufs peak 0":   {LUFS: -23, Peak: 0, Line: 1},
		} {
			m, wrong := Master(under(mark, text), mark)
			if m == nil || *m != want || len(wrong) != 0 {
				t.Errorf("%s %s: %+v, %+v", mark, text, m, wrong)
			}
		}
		// the last that can be done is the one
		if m, wrong := Master(under(mark, "master -30", "a word", "master -12", "master 3"), mark); m == nil || m.LUFS != -12 || m.Line != 3 || len(wrong) != 1 || wrong[0].Line != 4 {
			t.Errorf("%s: %+v, %+v", mark, m, wrong)
		}
		for text, why := range map[string]string{
			"master 14 lufs":         mark + " master 14 lufs: a loudness is from -40 to -5 LUFS",
			"master -3":              mark + " master -3: a loudness is from -40 to -5 LUFS",
			"master -14 lufs peak 3": mark + " master -14 lufs peak 3: a peak is from -9 to 0",
		} {
			m, wrong := Master(under(mark, text), mark)
			if m != nil || len(wrong) != 1 || !strings.HasPrefix(wrong[0].Text, why) {
				t.Errorf("%s %s: %+v, %+v", mark, text, m, wrong)
			}
		}
		for _, text := range []string{"master of puppets", "master", "the master is loud", "masters of the art", "master -14 db", "Master -14"} {
			if m, wrong := Master(under(mark, text), mark); m != nil || len(wrong) != 0 || IsMaster(text) {
				t.Errorf("%s %s is read as a loudness: %+v, %+v", mark, text, m, wrong)
			}
		}
	}
}

func TestWhatASongIsCalled(t *testing.T) {
	for _, mark := range marks {
		title, artist, album := Tags(under(mark, "title Night Drive", "artist: Curtis D", "title Another", "album Demos  ", "the title", "artists"))
		if title != "Night Drive" || artist != "Curtis D" || album != "Demos" {
			t.Errorf("%s: %q %q %q", mark, title, artist, album)
		}
	}
	if IsTag("the title") || IsTag("title") || !IsTag("album: Demos") {
		t.Errorf("IsTag")
	}
}

// A set in the toy language says its song as a Glicol set does: the
// language gives its comments, and nothing here asks which language it is.
func TestASetInAnotherLanguage(t *testing.T) {
	code := "# title Tap Dance\n# master -16 lufs peak -2\nlead: 60 _ 64 67\n# artist Nobody\n"
	var lines []score.Line
	for _, c := range langtest.Taps.Read(code).Comments {
		lines = append(lines, score.Line{No: c.Line, Text: c.Text})
	}
	m, wrong := Master(lines, langtest.Taps.Describe().CommentMark)
	title, artist, _ := Tags(lines)
	if m == nil || m.LUFS != -16 || m.Peak != -2 || m.Line != 2 || len(wrong) != 0 || title != "Tap Dance" || artist != "Nobody" {
		t.Errorf("%+v %v %q %q", m, wrong, title, artist)
	}
	var _ []lang.Mistake = wrong
}
