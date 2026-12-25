package midi

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/score"
)

func aSong() score.Song {
	return score.Song{BPM: 96, Num: 3, Den: 4, Tempos: []score.Tempo{{At: 0, BPM: 96}, {At: 6, BPM: 120}}, Parts: []score.SongPart{
		{Name: "keys", Program: 4, Notes: []score.Note{{At: 0, Pitch: 60, Len: 2, Level: 80.0 / 127}, {At: 0, Pitch: 64, Len: 2, Level: 1}, {At: 6.5, Pitch: 60, Len: 0.5, Level: 1}}},
		{Name: "kick", Program: -1, Drum: "kick", Notes: []score.Note{{At: 3, Pitch: 36, Level: 1}}},
	}}
}

func TestWriteAndReadASong(t *testing.T) {
	var b bytes.Buffer
	if err := WriteSong(&b, aSong()); err != nil {
		t.Fatal(err)
	}
	s, said, err := ReadSMF(b.Bytes())
	if err != nil || len(said) > 0 {
		t.Fatal(said, err)
	}
	if s.BPM != 96 || s.Num != 3 || s.Den != 4 || len(s.Tempos) != 2 || s.Tempos[1] != (score.Tempo{At: 6, BPM: 120}) {
		t.Errorf("%+v", s)
	}
	if len(s.Parts) != 2 || s.Parts[0].Program != 4 || s.Parts[0].Name != "keys" || s.Parts[1].Drum == "" {
		t.Fatalf("%+v", s.Parts)
	}
	for i, want := range aSong().Parts[0].Notes {
		if got := s.Parts[0].Notes[i]; got != want {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	split := s.SplitDrums()
	if split.Parts[1].Name != "kick" {
		t.Errorf("%+v", split.Parts[1])
	}
}

func TestReadRefuses(t *testing.T) {
	var b bytes.Buffer
	WriteSong(&b, aSong())
	good := b.Bytes()
	for name, bad := range map[string][]byte{"empty": nil, "text": []byte("hello, this is not music"), "film": append(append([]byte{}, good[:12]...), 0xE7, 0x28), "no notes": good[:14]} {
		if _, _, err := ReadSMF(bad); err == nil {
			t.Errorf("%s was read", name)
		}
	}
	// cut anywhere, it is refused or read in part, and never more than that
	for i := range good {
		if s, _, err := ReadSMF(good[:i]); err == nil && len(s.Parts) == 0 {
			t.Errorf("cut at %d: no parts and no error", i)
		}
	}
	if n := partName("All", &score.SongPart{Program: 33}, map[string]bool{}); n != "bass" {
		t.Error(n)
	}
	if n := partName("Ünïcode & Söhne!!", &score.SongPart{Program: -1}, map[string]bool{}); strings.Trim(n, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
		t.Error(n)
	}
}

func FuzzReadSMF(f *testing.F) {
	var b bytes.Buffer
	WriteSong(&b, aSong())
	f.Add(b.Bytes())
	f.Fuzz(func(t *testing.T, b []byte) {
		if s, _, err := ReadSMF(b); err == nil {
			if d, _, err := s.SplitDrums().Tidy(); err == nil {
				if _, err := score.ReadDoc(d.Text()); err != nil {
					t.Fatalf("%v in\n%s", err, d.Text())
				}
			}
		}
	})
}

// A song has so many parts at most, whatever the file says.
func TestReadHoldsTheParts(t *testing.T) {
	file := func(n int) []byte {
		b := []byte("MThd\x00\x00\x00\x06\x00\x01\x00\x01\x01\xe0")
		for range n {
			b = append(b, "MTrk\x00\x00\x00\x0d\x00\x90\x3c\x40\x81\x70\x80\x3c\x00\x00\xff\x2f\x00"...)
		}
		return b
	}
	if song, _, err := ReadSMF(file(score.MostParts)); err != nil || len(song.Parts) != score.MostParts {
		t.Errorf("%d parts: %d are read, %v", score.MostParts, len(song.Parts), err)
	}
	if _, _, err := ReadSMF(file(score.MostParts + 1)); err == nil {
		t.Error("one more is read")
	}
}
