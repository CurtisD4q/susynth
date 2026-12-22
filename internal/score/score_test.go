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
	return Score{Read(Comments(set, mark))}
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
