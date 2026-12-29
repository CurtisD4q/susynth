package songmodel

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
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

// What a set says of its whole song is gathered, and written, in any
// language's comments.
func TestSongLookOfAnotherLanguage(t *testing.T) {
	code := "# bpm 100\n# time 3/4\n# section verse 8 bars: all\n# chords C Am\n# verse drummer rock\ntempo 100\ntune: 60 _ 62\n"
	set := SetOf(code, langtest.Taps.Read(code), langtest.Taps.Describe(), nil)
	l := set.SongLook()
	if l.Tempo != 100 || l.TempoLine != 1 || l.Num != 3 || l.TimeLine != 2 || len(l.Sections) != 1 {
		t.Errorf("look %+v", l)
	}
	if ChordsOf(l.Chords[""]) != "C Am" || l.Drummer["verse"] == nil || l.Drummer[""] != nil {
		t.Errorf("chords %+v, drummer %+v", l.Chords, l.Drummer)
	}
	r := set.Rewrite()
	r.PutTop(l.TempoLine, "bpm 120")
	if !strings.HasPrefix(r.Text(), "# bpm 120\n# time 3/4\n") {
		t.Errorf("a new tempo gives:\n%s", r.Text())
	}
	r = set.Rewrite()
	r.PutTop(0, ChordsText("verse", "Dm G"))
	if !strings.Contains(r.Text(), "# verse drummer rock\n# verse chords Dm G\ntempo 100\n") {
		t.Errorf("a new chords line gives:\n%s", r.Text())
	}
}

// A part's look and the MIDI edits are the song model's, in any language.
func TestLookAndMidiOfAnotherLanguage(t *testing.T) {
	code := "# bus hall reverb\n# tune sends 0.3 to hall\n# tune through Comp\n# tune gain -3 dB\n# section verse 4 bars: all\ntempo 100\ntune: 60 _ 62\nkick!: x _ x _\n"
	set := SetOf(code, langtest.Taps.Read(code), langtest.Taps.Describe(), func(name string) bool { return name == "reverb" })
	l := set.Look("tune")
	if l.Own != "" || l.Gain == nil || l.Gain.DB != -3 || len(l.FX) != 1 || l.Sends["hall"].Level != 0.3 || len(l.Buses) != 1 {
		t.Errorf("look %+v", l)
	}
	r := set.Rewrite()
	r.PutLine(0, "kick", "kick gain -6 dB")
	r.BypassFX(l.FX[0])
	if got := r.Text(); !strings.Contains(got, "# tune through Comp off\n") || !strings.Contains(got, "# kick gain -6 dB\nkick!: x _ x _") {
		t.Errorf("the look's edits give:\n%s", got)
	}
	rw, err := set.SetMidi(true, 20, "level tune")
	if err != nil || !strings.HasSuffix(strings.TrimRight(rw.Text(), "\n"), "\n\n# midi cc 20 level tune") {
		t.Errorf("a fader for tune: %v\n%s", err, rw.Text())
	}
	for what, say := range map[string]string{"level bass": "no line called bass", "section bridge": "no section called bridge", "sets bass 0 1": "no line called bass to set", "dances": "toggles LINE"} {
		if _, err := set.SetMidi(true, 21, what); err == nil || !strings.Contains(err.Error(), say) || strings.Contains(err.Error(), "chain") {
			t.Errorf("midi cc 21 %s: %v", what, err)
		}
	}
	rw, err = set.SetMidiPlay("tune", true)
	if err != nil || !strings.Contains(rw.Text(), "# midi notes play tune\ntune: 60 _ 62\n") {
		t.Errorf("the keys play tune: %v", err)
	}
	if got := set.PartComments("tune"); len(got) != 0 {
		t.Errorf("tune has %v comments above it", got)
	}
}

// The tempo of a set in a language that gives its notes: its code's own, a bpm line's, what such a set starts
// at, and the program's (0), in that order. A section has none of its own, and its line is there yet.
func TestTheTempoOfALanguageOfNotes(t *testing.T) {
	const lines = "# bpm 90\n# section a 4 bars: lead\n# a tempo 140\nlead"
	comments := []lang.Comment{{Line: 1, Text: "bpm 90"}, {Line: 2, Text: "section a 4 bars: lead"}, {Line: 3, Text: "a tempo 140"}}
	for _, c := range []struct {
		what        string
		kind        lang.Kind
		code, start float64
		comments    []lang.Comment
		want, sec   float64
	}{
		{"the code's", lang.Notes, 60, 120, comments, 60, 0},
		{"the line's", lang.Notes, 0, 120, comments, 90, 0},
		{"what it starts at", lang.Notes, 0, 120, comments[1:], 120, 0},
		{"the program's", lang.Notes, 0, 0, comments[1:], 0, 0},
		{"a language of sound", lang.Sound, 60, 120, comments, 90, 140},
	} {
		s := SetOf(lines, lang.Reading{Parts: []lang.Part{{Name: "lead", First: 4, Last: 4, Heard: true}}, Comments: c.comments, Tempo: c.code},
			lang.Description{Kind: c.kind, CommentMark: "#", PartWord: "part", StartTempo: c.start}, nil)
		if s.Tempo != c.want || len(s.Song.Sections) != 1 || s.Song.Sections[0].Tempo != c.sec || s.Song.Sections[0].TempoLine != 3 {
			t.Errorf("%s: %v, and %+v", c.what, s.Tempo, s.Song.Sections)
		}
	}
}
