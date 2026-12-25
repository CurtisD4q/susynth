package score

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
)

// notesOf are a song's notes by part, as text to compare.
func notesOf(s Song) string {
	var out []string
	for _, p := range s.Parts {
		var n []string
		for _, x := range p.Notes {
			n = append(n, fmt.Sprintf("%07.3f:%d:%.2f:%.2f", x.At, x.Pitch, x.Len, x.Level))
		}
		sort.Strings(n)
		out = append(out, p.Name+" "+strings.Join(n, " "))
	}
	return strings.Join(out, "\n")
}

// A song written tidily, as a file, and read back is the song.
func TestTidyKeepsTheNotes(t *testing.T) {
	s := Song{BPM: 90, Num: 4, Den: 4, Tempos: []Tempo{{0, 90}, {32, 120}}}
	keys := SongPart{Name: "keys", Program: 0}
	bass := SongPart{Name: "bass", Program: 33}
	hat := SongPart{Name: "hat", Program: -1, Drum: "hat"}
	for b := range 14 {
		at := float64(b * 4)
		for i, p := range [][]int{{57, 60, 64}, {53, 57, 60}}[b%2] {
			keys.Notes = append(keys.Notes, Note{At: at, Pitch: p, Len: 4, Level: 80.0 / 127})
			if b == 9 { // a melody over the chord held
				keys.Notes = append(keys.Notes, Note{At: at + 1 + float64(i)/3, Pitch: p + 12, Len: 0.25, Level: 1})
			}
		}
		if b >= 4 {
			bass.Notes = append(bass.Notes, Note{At: at + 0.5, Pitch: 33 + b%3, Len: 0.5, Level: 1})
			for i := range 8 {
				hat.Notes = append(hat.Notes, Note{At: at + float64(i)/2, Pitch: 42, Level: []float64{1, 64.0 / 127}[i%2]})
			}
		}
	}
	s.Parts = []SongPart{keys, bass, hat}
	d, said, err := s.Tidy()
	if err != nil || len(said) > 0 {
		t.Fatal(said, err)
	}
	text := d.Text()
	for _, want := range []string{"section a 4 bars: keys\n", " tempo 120\n", "pattern hat_1: 42 42 42 42 42 42 42 42\npattern hat_1 vel 127 64\nhat in all: hat_1\n", "a chords Am F\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	again, err := ReadDoc(text)
	if err != nil {
		t.Fatal(err)
	}
	back, err := again.Song()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := notesOf(back), notesOf(s); got != want {
		t.Errorf("read back\n%s\nwant\n%s", got, want)
	}
	if again.Text() != text {
		t.Error("written again it is another file")
	}
	// a note that starts while others sound has a voice of its own
	for _, n := range back.Parts[0].Notes {
		if n.Pitch > 64 && n.Voice < 3 {
			t.Errorf("%+v cuts the chord", n)
		}
	}
}

func TestGridTakesAHand(t *testing.T) {
	s := Song{BPM: 120, Num: 4, Den: 4, Parts: []SongPart{{Name: "a", Program: -1}}}
	for i := range 32 {
		s.Parts[0].Notes = append(s.Parts[0].Notes, Note{At: math.Abs(float64(i)/4 + 0.012*float64(i%3-1)), Pitch: 60 + i%5, Len: 0.2})
	}
	d, said, err := s.Tidy()
	if err != nil || len(said) != 1 || !strings.Contains(said[0], "grid of 4 steps") {
		t.Fatal(said, err)
	}
	if song, _ := d.Song(); len(song.Parts[0].Notes) != 32 {
		t.Error(d.Text())
	}
}

func TestReadDocRefuses(t *testing.T) {
	for _, bad := range []string{"", "bpm 120", "score 2", "score 1\nbpm nan", "score 1\ntime 4/3", "score 1\npart a\npart a", "score 1\nhello", "score 1\npart a: drum 300", "score 1\npattern a: 60 x"} {
		if _, err := ReadDoc(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
	d, err := ReadDoc("score 1\npart a\nsection x 999999 bars: all\n")
	if err == nil {
		_, err = d.Song()
	}
	if err == nil {
		t.Error("a song without end was played")
	}
}

func FuzzReadDoc(f *testing.F) {
	f.Add("score 1\nbpm 90\ntime 3/4\npart a: drum 36\nsection x 2 bars: all\npattern p 2 bars: 60+64 _ 60_62\npattern p len 0.5\na in x: p, up 3, speed 1.5\na strum 20ms\nchords Am [F G]\na arp up 16ths")
	f.Fuzz(func(t *testing.T, s string) {
		if d, err := ReadDoc(s); err == nil {
			d.Song()
		}
	})
}

// A score's notes are held to so many, however few lines ask for them.
func TestAScoresNotesAreHeld(t *testing.T) {
	doc := func(steps, bars, parts int) Doc {
		text := "score 1\n"
		for i := range parts {
			text += fmt.Sprintf("part p%d\n", i)
		}
		text += "pattern big: " + strings.TrimSpace(strings.Repeat("60 ", steps)) + "\n"
		for i := range parts {
			text += fmt.Sprintf("p%d in a: big\n", i)
		}
		d, err := ReadDoc(text + fmt.Sprintf("section a %d bars: all\n", bars))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	song, err := doc(100, 5000/2, 2).Song()
	if err != nil || len(song.Parts[1].Notes) != MostNotes/2 {
		t.Fatalf("as many as may be: %d in the second part, %v", len(song.Parts[1].Notes), err)
	}
	for _, d := range []Doc{doc(100, 2501, 2), doc(200, 4096, 1), doc(2000, 4096, 128)} {
		if _, err := d.Song(); err == nil || !strings.Contains(err.Error(), "notes") {
			t.Errorf("more than that: %v", err)
		}
	}
}
