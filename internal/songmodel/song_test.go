package songmodel

import (
	"reflect"
	"strings"
	"testing"
)

func TestSongLines(t *testing.T) {
	for _, mark := range marks {
		lines := under(mark,
			`section intro 4 bars: lead hat`, `section verse 1 bar: all`, `song repeat`,
			`intro tempo 90`, `verse key -3`, `intro level -6 dB`,
			`bridge tempo 100`, `verse key 30`, `verse key +2`, `section outro 2 bars:`)
		song := ReadSong(lines)
		if !song.Repeat || len(song.Sections) != 3 {
			t.Fatalf("%s: song %+v", mark, song)
		}
		intro, verse := song.Sections[0], song.Sections[1]
		want := Section{Name: "intro", Bars: 4, Parts: []string{"lead", "hat"}, Line: 1, Tempo: 90, TempoLine: 4, Level: -6, LevelLine: 6}
		if !reflect.DeepEqual(intro, want) {
			t.Errorf("%s: intro %+v", mark, intro)
		}
		if !verse.All || verse.Bars != 1 || verse.KeyLine == 0 {
			t.Errorf("%s: verse %+v", mark, verse)
		}
		if intro.Says() != "section intro 4 bars: lead hat" || verse.Says() != "section verse 1 bar: all" {
			t.Errorf("%s: says %q, %q", mark, intro.Says(), verse.Says())
		}
		if !intro.Plays("hat") || intro.Plays("pad") || !verse.Plays("pad") {
			t.Errorf("%s: who plays is wrong", mark)
		}
		if song.Bars() != 7 || song.Index("verse") != 1 || song.Index("bridge") != -1 {
			t.Errorf("%s: bars %d, verse at %d", mark, song.Bars(), song.Index("verse"))
		}
		if g := song.Gain(0); g < 0.5 || g > 0.51 {
			t.Errorf("%s: intro's gain %v", mark, g)
		}
		if got := song.Silenced(0, []string{"lead", "hat", "pad"}); !reflect.DeepEqual(got, map[string]bool{"pad": true}) {
			t.Errorf("%s: silenced %v", mark, got)
		}
		missing := func(p string) string {
			if p == "hat" {
				return "no loop called hat"
			}
			return ""
		}
		var texts []string
		for _, m := range SongMistakes(song, lines, Words{Mark: mark, Part: "loop"}, missing, func(Section) string { return "" }) {
			texts = append(texts, m.Text)
		}
		all := strings.Join(texts, "\n")
		for _, say := range []string{"no loop called hat", "section outro names no loops", mark + " bridge tempo 100: the song has no section called bridge"} {
			if !strings.Contains(all, say) {
				t.Errorf("%s: no mistake says %q in:\n%s", mark, say, all)
			}
		}
		if strings.Contains(all, "chain") || (mark != "//" && strings.Contains(all, "//")) {
			t.Errorf("%s: a mistake speaks Glicol:\n%s", mark, all)
		}
	}
}
