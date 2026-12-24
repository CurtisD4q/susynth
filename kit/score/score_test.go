package score

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// rulesOf reads a set in no language this program has, whose comments
// start with mark: package score is given nothing else of a language.
func rulesOf(mark string, lines ...string) Score {
	var set []string
	for _, l := range lines {
		set = append(set, "  "+mark+" "+l, `d1 $ sound "bd*4"`)
	}
	return Score{Rules: Read(Comments(set, mark))}
}

func said(p Part) string {
	var out []string
	for v := range max(1, p.Voices()) {
		for _, n := range p.Voice(v).Notes {
			out = append(out, fmt.Sprintf("%g:%d", math.Round(n.At*1000)/1000, n.Pitch))
		}
	}
	return strings.Join(out, " ")
}

func TestPlay(t *testing.T) {
	bass, _ := Steps(strings.Fields("36 _ 48 _"), 4)
	for _, c := range []struct{ lines, section, want string }{
		{"bass follows roots|chords Gm Eb", "", "0:31 2:43 4:39 6:51"},
		{"bass follows roots|chords C/E", "", "0:40 2:52"},
		{"bass follows chords|chords C", "", "0:31 2:43 0:36 2:48 0:40 2:52"},
		{"bass follows tones|chords Dm", "", "0:38 2:50"},
		{"bass follows roots|chords [C F] G*2", "", "0:36 2:53 4:31 6:43 8:31 10:43"},
		{"bass follows roots|chords C|hook chords F", "hook", "0:41 2:53"},
		{"bass arp up 4ths|chords C", "", "0:31 1:36 2:40 3:31"},
		{"bass arp updown|chords C F", "", "0:31 2:36 4:33 6:36"},
		{"bass strum 100ms|chords C", "", "0:31 2:43 0.2:36 2.2:48 0.4:40 2.4:52"},
		{"bass strum 100ms down|chords C", "", "0.4:31 2.4:43 0.2:36 2.2:48 0:40 2:52"},
		{"pattern r 2 bars: 60 62|bass in all: r, up 12, double speed", "", "0:72 2:74"},
		{"bass in a b: 40 _, half speed", "b", "0:40"},
		{"bass in a b: 40 _, half speed", "c", "0:36 2:48"},
	} {
		for _, mark := range []string{"//", "#", "--", ";;"} {
			p, err := rulesOf(mark, strings.Split(c.lines, "|")...).Play("bass", bass, c.section, 120)
			if got := said(p); err != nil || got != c.want {
				t.Errorf("%s %s in %q: %s (%v), want %s", mark, c.lines, c.section, got, err, c.want)
			}
		}
	}
	p, err := rulesOf("#", "bass sings ah - oo").Play("bass", bass, "", 120)
	if err != nil || p.Notes[0].Word != "ah" || p.Notes[1].Word != "ah" {
		t.Errorf("a word a note, - holding the one before: %+v %v", p, err)
	}
}

// A line that reads as its kind and goes wrong says why; one that is
// someone's own words is no rule.
func TestReadLine(t *testing.T) {
	for _, l := range []string{"chords Gm Hx", "chords [Gm F", "a follows rootz", "a arp up 17ths", "a strum 900ms", "pattern r: 60 x", "a in b: up", "a in b: speed 99"} {
		if r, ok := ReadLine(Line{1, l}); !ok || r.Err == "" {
			t.Errorf("%q should be said to be wrong: %+v %v", l, r, ok)
		}
	}
	for _, l := range []string{"chords are in Am", "bass follows the kick", "keys arp over two bars", "lead plays Kars", "section a 4 bars: all", "bpm 120", "", "a strum of guitar"} {
		if r, ok := ReadLine(Line{1, l}); ok {
			t.Errorf("%q is no line of the score: %+v", l, r)
		}
	}
}

func TestTurned(t *testing.T) {
	p, _ := Steps(strings.Fields("60 61 62 63"), 16)
	if got := said(p.Turned(4)); got != "0:63 4:60 8:61 12:62" {
		t.Error(got)
	}
	if got := said(p.Turned(-4)); got != "0:61 4:62 8:63 12:60" {
		t.Error(got)
	}
}

// Every beat is written in whole bars, and a drummer's part is the same
// each time it is asked for, busier when he is.
func TestDrummer(t *testing.T) {
	for name, st := range styles {
		for _, rows := range []map[string]string{st.beat, st.more} {
			for role, row := range rows {
				for _, bar := range strings.Fields(row) {
					if len(bar) != 16 || strings.Trim(bar, "Xxor.123456789") != "" {
						t.Errorf("%s %s: %q", name, role, bar)
					}
				}
			}
		}
		if _, ok := st.beat["kick"]; !ok {
			t.Errorf("%s has no kick", name)
		}
	}
	own, _ := Steps([]string{"62"}, 4)
	play := func(line, name string) Part {
		p, err := rulesOf("--", line).Play(name, own, "", 120)
		if err != nil {
			t.Fatal(line, err)
		}
		return p
	}
	if got := said(play("drummer house, busy 0", "kick")); !strings.HasPrefix(got, "0:62 1:62 2:62 3:62 4:62") {
		t.Error(got)
	}
	few, many := play("drummer trap, busy 0.2", "hat"), play("drummer trap, busy 1", "hat")
	if len(few.Notes) >= len(many.Notes) || said(many) != said(play("drummer trap, busy 1", "hat")) {
		t.Errorf("%d and %d hats", len(few.Notes), len(many.Notes))
	}
	// a fill: the snare in the second half of every 4th bar
	n := 0
	for _, x := range play("drummer rock, busy 0, fill every 4", "snare").Notes {
		if x.At >= 14 && x.At < 16 {
			n++
		}
	}
	if n < 5 {
		t.Errorf("a fill of %d", n)
	}
	if p := play("drummer rock", "drums"); p.Voices() < 2 || p.Notes[0].Pitch != 36 {
		t.Errorf("a kit: %+v", p.Notes[:3])
	}
	r, _ := ReadLine(Line{1, "drummer rock, kick ~kt"})
	for name, want := range map[string]string{"~kt": "kick", "kick": "", "snare2": "snare", "open_hat": "open", "bass": "", "~snare": "", "beat": "", "HH": "hat"} {
		if got, _ := r.Drum(name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	for _, l := range []string{"drummer polka", "drummer rock, louder", "drummer rock, busy 2"} {
		if r, ok := ReadLine(Line{1, l}); !ok || r.Err == "" {
			t.Errorf("%q: %+v", l, r)
		}
	}
	if _, ok := ReadLine(Line{1, "the drummer is on the left"}); ok {
		t.Error("someone's own words")
	}
}

func TestSlide(t *testing.T) {
	own, _ := Steps(strings.Fields("36 36 48 43"), 4)
	slid := func(line, section string) string {
		sc := rulesOf("#", strings.Split(line, "|")...)
		sc.Bars = map[string]int{"a": 4}
		p, err := sc.Play("bass", own, section, 120)
		if err != nil {
			t.Fatal(line, err)
		}
		var out []string
		for _, n := range p.Notes {
			if n.From > 0 {
				out = append(out, fmt.Sprintf("%g:%d>%d in %g", n.At, n.From, n.Pitch, n.Glide))
			}
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct{ line, section, want string }{
		{"bass slide", "", "0:43>36 in 0.1 2:36>48 in 0.1 3:48>43 in 0.1"}, // the same note again does not
		{"bass slide 0.5 notes 3", "", "2:36>48 in 0.5"},
		{"bass slide 0.2 bars 2 to 3 in a", "a", "4:43>36 in 0.2 6:36>48 in 0.2 7:48>43 in 0.2 8:43>36 in 0.2 10:36>48 in 0.2 11:48>43 in 0.2"},
		{"bass slide 0.2 bars 2 to 3 in a", "b", ""},
		{"bass slide notes 4|bass in all: up 2, double speed", "", "1.5:50>45 in 0.1"},
	} {
		if got := slid(c.line, c.section); got != c.want {
			t.Errorf("%s in %q: %s, want %s", c.line, c.section, got, c.want)
		}
	}
	for _, l := range []string{"a slide 9", "a slide 0.1 bars 4 to 2", "a slide 0.1 loudly"} {
		if r, ok := ReadLine(Line{1, l}); !ok || r.Err == "" {
			t.Errorf("%q: %+v %v", l, r, ok)
		}
	}
	if _, ok := ReadLine(Line{1, "guitars slide into the verse"}); ok {
		t.Error("someone's own words")
	}
}

func TestReadFitAndSlices(t *testing.T) {
	for words, want := range map[string]Fit{
		`fit \a 4 beats`:               {Name: "a", Beats: 4, Pull: 1},
		`fit \a 8 beats tones to 8ths`: {Name: "a", Beats: 8, Tones: true, Grid: 0.5, Pull: 1},
		`fit \a to 16ths at 60%`:       {Name: "a", Grid: 0.25, Pull: 0.6},
		`fit \a 1.5 beats to triplets`: {Name: "a", Beats: 1.5, Grid: 1.0 / 3, Pull: 1},
	} {
		if got, ok := ReadFit(words); !ok || got != want {
			t.Errorf("%s: %+v %v", words, got, ok)
		}
	}
	for _, words := range []string{`fit \a`, `fit \a 4 beats to nowhere`, `fit in well`} {
		if got, ok := ReadFit(words); ok {
			t.Errorf("%s: %+v", words, got)
		}
	}
	if s, ok := ReadSlices(`8 slices of \break`); !ok || s != (Slices{"break", 8}) {
		t.Error(s, ok)
	}
}

// Lines still being typed are read, or not, and never a crash.
func TestHalfTypedLines(t *testing.T) {
	whole := []string{
		"chords [Gm F] Cm*2 D", "chorus chords [Gm F]", "bass follows roots", "pad arp up 16ths 2 octaves", "pad strum 20ms down",
		"pattern p 2 bars: 60+64 _ 60_62", "pattern p vel 100 64", "bass in verse chorus: p, up 3, double speed", "bass slide 0.1 notes 2 5 bars 3 to 4 in verse",
		"lead sings ah oh", "verse drummer trap, busy 0.7, fill every 4, kick ~kt",
	}
	for _, l := range whole {
		for i := range len(l) + 1 {
			for _, tail := range []string{"", " ", "[", "[ ", "]", ",", ":", "*", "+", "_"} {
				_, _ = ReadLine(Line{1, l[:i] + tail})
			}
		}
	}
	if r, ok := ReadLine(Line{1, "chords ["}); !ok || r.Err == "" {
		t.Errorf("%+v %v", r, ok)
	}
}

// A part can come in partway through a section, and stop before its end;
// what would ring past the stop ends there. A drummer's part can as well.
func TestComingInAndStopping(t *testing.T) {
	own := Part{Beats: 4, Notes: []Note{{At: 0, Pitch: 60}, {At: 2, Pitch: 62, Len: 1, Hit: 1}}}
	play := func(lines string) []Note {
		t.Helper()
		sc := Score{Rules: Read(Comments(strings.Split(lines, "\n"), "//")), Bars: map[string]int{"a": 4}}
		for _, r := range sc.Rules {
			if r.Err != "" {
				t.Fatal(r.Err)
			}
		}
		p, err := sc.Play("kick", own, "a", 120)
		if err != nil {
			t.Fatal(err)
		}
		return p.Notes
	}
	n := play("// kick in a: from bar 3, stop 1.5 beats early")
	if len(n) != 4 || n[0].At != 8 || n[3].At != 14 || n[3].Len != 0.5 || n[2].Len != 2.5 {
		t.Errorf("%+v", n)
	}
	for _, x := range play("// drummer rock\n// kick in a: from bar 4") {
		if x.At < 12 {
			t.Errorf("the drummer's kick is in at %v", x.At)
		}
	}
	for _, bad := range []string{"// kick in a: from bar 0", "// kick in a: from bar x", "// kick in a: stop now early", "// kick in a: stop 0 beats early", "// kick in a: stop 900 beats early"} {
		if r, ok := ReadLine(Line{Text: strings.TrimPrefix(bad, "// ")}); !ok || r.Err == "" {
			t.Errorf("%s is read: %+v", bad, r)
		}
	}
}
