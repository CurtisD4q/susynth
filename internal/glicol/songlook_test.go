package glicol

import (
	"strings"
	"testing"
)

func TestSongLook(t *testing.T) {
	code := "// a song\n// bpm 96\n// time 3/4\n// section verse 4 bars: all\n// section chorus 4 bars: all\n// chords Gm Eb\n// chorus chords Cm D\n// drummer trap, busy 0.7, fill every 4, kick ~kt\n\n~kt: seq 60\nkick: sin 50 >> mul ~kt\nbass: seq 36 >> sawsynth 0.01 0.1"
	set := Parse(code)
	l := set.SongLook()
	if l.Tempo != 96 || l.TempoLine != 2 || l.Num != 3 || l.TimeLine != 3 || len(l.Sections) != 2 || ChordsOf(l.Chords[""]) != "Gm Eb" ||
		ChordsOf(l.Chords["chorus"]) != "Cm D" || l.Drummer[""] == nil || l.Drummer[""].How != "trap" || l.Drummer[""].Fill != 4 {
		t.Fatalf("%+v", l)
	}
	d := l.Drummer[""]
	if got := DrummerText("", "drill", 0.5, 8, d); got != "drummer drill, fill every 8, kick ~kt" {
		t.Error(got)
	}
	r := set.Rewrite()
	r.PutTop(l.TempoLine, "bpm 100")
	r.PutTop(l.TimeLine, "")
	r.PutTop(0, ChordsText("verse", "Am F"))
	got := r.Text()
	if !strings.HasPrefix(got, "// a song\n// bpm 100\n// section verse") || !strings.Contains(got, "// drummer trap, busy 0.7, fill every 4, kick ~kt\n// verse chords Am F\n\n~kt") {
		t.Errorf("%s", got)
	}
	if ms := Mistakes(got); len(ms) != 0 {
		t.Errorf("%+v", ms)
	}
}
