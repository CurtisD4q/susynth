package glicol

import (
	"strings"
	"testing"
)

const song = `// a song
// bpm 120
// section intro 4 bars: drums pad
// section verse 8 bars: drums pad bass
// verse key -2
// section chorus 8 bars: all
// chorus tempo 132
// chorus key +3
// song repeat

drums: seq 60 60 60 60 >> bd 0.2
pad: seq 60 _ 64 _ >> sawsynth 0.3 0.5 >> mul 0.1
bass: seq 36 _ 36 ~b >> sawsynth 0.01 0.2
~b: choose 36 48
hat: seq 60 60 >> sp \808ch
`

func TestASectionHasItsOwnTempoAndKey(t *testing.T) {
	s := Parse(song)
	if ms := Mistakes(song); len(ms) != 0 {
		t.Fatalf("mistakes: %+v", ms)
	}
	sec := s.Song.Sections
	if len(sec) != 3 || sec[0].Tempo != 0 || sec[0].Key != 0 || sec[1].Key != -2 || sec[1].KeyLine != 5 || sec[2].Tempo != 132 || sec[2].TempoLine != 7 || sec[2].Key != 3 {
		t.Fatalf("read: %+v", sec)
	}
	if s.Song.Bars() != 20 || s.Song.Seconds(120) != 12*2+8*240/132.0 {
		t.Errorf("length: %d bars, %v s", s.Song.Bars(), s.Song.Seconds(120))
	}
	// every pitched note moves; drums and samples stay; the lines are the same lines
	got, why := Keyed(song, 3)
	want := strings.NewReplacer("pad: seq 60 _ 64 _", "pad: seq 63 _ 67 _", "bass: seq 36 _ 36 ~b", "bass: seq 39 _ 39 ~b", "~b: choose 36 48", "~b: choose 39 51").Replace(song)
	if why != "" || got != want {
		t.Errorf("keyed: %s\n%s", why, got)
	}
	if back, _ := Keyed(got, -3); back != song {
		t.Error("up three and down three is not the set again")
	}
	if got, why := Keyed(song, 100); got != song || !strings.Contains(why, "cannot go to") {
		t.Errorf("out of range: %q", why)
	}
	for text, why := range map[string]string{
		"// bridge tempo 100":  "no section called bridge",
		"// intro tempo 5":     "from 20 to 400 bpm",
		"// chorus tempo 140":  "has its tempo already, on line 7",
		"// intro key +30":     "from -24 to +24",
		"// verse key 1":       "has its key already, on line 5",
		"// outro key 2":       "no section called outro",
		"// intro key -40\n":   "from -24 to +24",
		"// intro key 24\n//x": "",
	} {
		ms := Mistakes(song + text + "\n")
		if why == "" {
			if len(ms) != 0 {
				t.Errorf("%s: %+v", text, ms)
			}
			continue
		}
		if len(ms) != 1 || !strings.Contains(ms[0].Text, why) {
			t.Errorf("%s: %+v", text, ms)
		}
	}
	// a section in a key a note cannot reach is told so
	if ms := Mistakes(strings.Replace(song, "bass: seq 36", "bass: seq 1", 1)); len(ms) != 1 || ms[0].Line != 5 || !strings.Contains(ms[0].Text, "1 cannot go to -1") {
		t.Errorf("a key out of reach: %+v", ms)
	}
	// in a set that is no song, such words are someone's own
	if ms := Mistakes("// the tempo 120\n// my key 3\na: sin 440\n"); len(ms) != 0 {
		t.Errorf("no song: %+v", ms)
	}
}

func apply(t *testing.T, r *Rewrite, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return r.Text()
}

func TestTheArrangementIsWrittenIntoTheSectionLines(t *testing.T) {
	s := Parse(song)
	r, err := s.ToggleInSection(0, "bass")
	if got := apply(t, r, err); !strings.Contains(got, "// section intro 4 bars: drums pad bass\n") {
		t.Errorf("bass into the intro:\n%s", got)
	}
	r, err = s.ToggleInSection(1, "hat") // then it has every chain
	if got := apply(t, r, err); !strings.Contains(got, "// section verse 8 bars: all\n") {
		t.Errorf("the verse with every chain:\n%s", got)
	}
	r, err = s.ToggleInSection(2, "pad") // out of all
	if got := apply(t, r, err); !strings.Contains(got, "// section chorus 8 bars: drums bass hat\n") {
		t.Errorf("the chorus without the pad:\n%s", got)
	}
	one := Parse("// section a 1 bar: x\nx: sin 440\ny: sin 220\n")
	if _, err := one.ToggleInSection(0, "x"); err == nil || !strings.Contains(err.Error(), "last chain") {
		t.Errorf("the last chain was taken out: %v", err)
	}
	if _, err := s.ToggleInSection(0, "~b"); err == nil {
		t.Error("a chain that is not heard was put in a section")
	}
	r, err = one.SetSectionBars(0, 2)
	if got := apply(t, r, err); !strings.HasPrefix(got, "// section a 2 bars: x\n") {
		t.Errorf("bars: %q", got)
	}
	if _, err := s.SetSectionBars(0, 0); err == nil {
		t.Error("a section of no bars")
	}

	r, err = s.SetSectionTempo(0, 96.5)
	if got := apply(t, r, err); !strings.Contains(got, "// section intro 4 bars: drums pad\n// intro tempo 96.5\n// section verse") {
		t.Errorf("a tempo:\n%s", got)
	}
	r, err = s.SetSectionTempo(2, 140)
	if got := apply(t, r, err); !strings.Contains(got, "// chorus tempo 140\n// chorus key +3\n") || strings.Contains(got, "132") {
		t.Errorf("a tempo changed:\n%s", got)
	}
	r, err = s.SetSectionTempo(2, 0)
	if got := apply(t, r, err); strings.Contains(got, "tempo") || strings.Count(got, "\n") != strings.Count(song, "\n")-1 {
		t.Errorf("a tempo taken out:\n%s", got)
	}
	r, err = s.SetSectionKey(0, -5)
	if got := apply(t, r, err); !strings.Contains(got, "drums pad\n// intro key -5\n") {
		t.Errorf("a key:\n%s", got)
	}
	r, err = s.SetSectionKey(1, 0)
	if got := apply(t, r, err); strings.Contains(got, "verse key") {
		t.Errorf("a key taken out:\n%s", got)
	}
	if _, err := s.SetSectionKey(0, 25); err == nil {
		t.Error("a key of 25")
	}

	r, name, err := s.AddSection(1)
	if got := apply(t, r, err); name != "verse2" || !strings.Contains(got, "// verse key -2\n// section verse2 8 bars: drums pad bass\n// section chorus") {
		t.Errorf("added %s:\n%s", name, got)
	}
	r, name, err = Parse("// my set\n// bpm 100\n\na: sin 440\n").AddSection(0)
	if got := apply(t, r, err); name != "intro" || got != "// my set\n// bpm 100\n// section intro 8 bars: all\n\na: sin 440\n" {
		t.Errorf("the first section: %q", got)
	}
	r, _, err = Parse("a: sin 440\n").AddSection(0)
	if got := apply(t, r, err); got != "// section intro 8 bars: all\n\na: sin 440\n" {
		t.Errorf("the first section of a set with no comments: %q", got)
	}
	if _, _, err := Parse("// nothing\n").AddSection(0); err == nil {
		t.Error("a section in a set with no chain")
	}

	r, err = s.DeleteSection(2)
	if got := apply(t, r, err); strings.Contains(got, "chorus") || !strings.Contains(got, "// verse key -2\n// song repeat\n") {
		t.Errorf("deleted:\n%s", got)
	}
	r, err = s.MoveSection(2, -1)
	got := apply(t, r, err)
	if names := sectionNames(got); names != "intro chorus verse" || len(Mistakes(got)) != 0 || Parse(got).Song.Sections[1].Tempo != 132 || Parse(got).Song.Sections[2].Key != -2 {
		t.Errorf("moved: %s\n%s", names, got)
	}
	if _, err := s.MoveSection(0, -1); err == nil {
		t.Error("the first section moved earlier")
	}
	r, err = s.RenameSection(2, "hook")
	got = apply(t, r, err)
	if sec := Parse(got).Song.Sections[2]; sec.Name != "hook" || sec.Tempo != 132 || sec.Key != 3 || strings.Contains(got, "chorus") {
		t.Errorf("renamed:\n%s", got)
	}
	for _, bad := range []string{"verse", "Hook", "all", "2nd", ""} {
		if _, err := s.RenameSection(2, bad); err == nil {
			t.Errorf("renamed to %q", bad)
		}
	}
	r, err = s.SetSongRepeat(false)
	if got := apply(t, r, err); strings.Contains(got, "song repeat") {
		t.Error("still repeats")
	}
	r, err = Parse(strings.Replace(song, "// song repeat\n", "", 1)).SetSongRepeat(true)
	if got := apply(t, r, err); !strings.Contains(got, "// chorus key +3\n// song repeat\n") {
		t.Errorf("repeat:\n%s", got)
	}
}

func sectionNames(code string) string {
	var names []string
	for _, sec := range Parse(code).Song.Sections {
		names = append(names, sec.Name)
	}
	return strings.Join(names, " ")
}

func TestAControlsMovesAreItsPoints(t *testing.T) {
	code := "a: sin 440\n// move 4 level a 0.5 over 2\n// move 0 level a 1\n// move 1 filter a 800\n// move 2 mute a on\n// move 3 set \"Surge XT\" \"Cutoff\" 0.4 over 1\n// move 8 level a 0\n"
	s := Parse(code)
	if got := strings.Join(s.Targets(), " | "); got != `level a | filter a | mute a | set "Surge XT" "Cutoff"` {
		t.Errorf("targets: %s", got)
	}
	on := s.MovesOn("level a")
	if len(on) != 3 || on[0].Beat != 0 || on[1].Beat != 4 || on[2].Beat != 8 {
		t.Fatalf("level a: %+v", on)
	}
	for _, m := range s.Moves { // each is written as it was read
		if moveText(m) != s.Lines[m.Line-1] {
			t.Errorf("%q is written %q", s.Lines[m.Line-1], moveText(m))
		}
	}
	for beat, want := range map[float64]float64{0: 1, 3.9: 1, 4: 1, 5: 0.75, 6: 0.5, 7.5: 0.5, 9: 0} {
		if v, ok := ValueAt(on, beat); !ok || v != want {
			t.Errorf("at beat %v: %v, want %v", beat, v, want)
		}
	}
	if _, ok := ValueAt(s.MovesOn("filter a"), 0.5); ok {
		t.Error("a value before the first move")
	}
	m := on[1]
	m.Value, m.Over = 0.25, 0
	r, err := s.SetMove(m)
	if got := apply(t, r, err); !strings.Contains(got, "a: sin 440\n// move 4 level a 0.25\n// move 0") {
		t.Errorf("set:\n%s", got)
	}
	r, err = s.AddMove(Move{Beat: 6, Kind: "level", Name: "a", Value: 0.8})
	if got := apply(t, r, err); !strings.HasSuffix(got, "// move 8 level a 0\n// move 6 level a 0.8\n") {
		t.Errorf("added under the control's last:\n%s", got)
	}
	r, err = s.AddMove(Move{Beat: 2, Kind: "mixer", Name: "volume", Value: 0.5, Over: 1})
	if got := apply(t, r, err); !strings.HasSuffix(got, "// move 8 level a 0\n// move 2 mixer volume 0.5 over 1\n") {
		t.Errorf("a new control:\n%s", got)
	}
	r, err = Parse("a: sin 440\n").AddMove(Move{Kind: "mute", Name: "a", Value: 1, Over: 3})
	if got := apply(t, r, err); strings.TrimRight(got, "\n") != "a: sin 440\n\n// move 0 mute a on" {
		t.Errorf("the first move: %q", got)
	}
	r, err = s.DeleteMove(4)
	if got := apply(t, r, err); strings.Contains(got, "filter") {
		t.Error("not deleted")
	}
	for _, bad := range []Move{{Line: 1, Kind: "level", Name: "a"}, {Line: 2, Kind: "level", Name: "a", Value: 1.6}, {Line: 2, Kind: "filter", Name: "a", Value: 5}, {Line: 2, Kind: "level", Name: "a", Beat: -1}} {
		if _, err := s.SetMove(bad); err == nil {
			t.Errorf("set %+v", bad)
		}
	}
	if _, err := s.DeleteMove(1); err == nil {
		t.Error("a chain's line deleted as a move")
	}
	for typed, want := range map[string]string{"level a": "level a", " filter  bass ": "filter bass", "mixer volume": "mixer volume", `set "Surge XT" "Cutoff"`: `set "Surge XT" "Cutoff"`} {
		if m, err := ReadTarget(typed); err != nil || m.Target() != want {
			t.Errorf("%q: %q %v", typed, m.Target(), err)
		}
	}
	for _, bad := range []string{"", "level", "volume a", "level a b", `set "x"`, `set "x" "y" 3`} {
		if _, err := ReadTarget(bad); err == nil {
			t.Errorf("read %q", bad)
		}
	}
}
