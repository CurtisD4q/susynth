package hear

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/synth"
)

// song is eight bars at 60 bpm, so a beat is a second and ten measurements.
func song(parts ...Part) Song {
	return Song{BPM: 60, Bar: 4, Bin: 0.1, Parts: parts, Sections: []Section{
		{Name: "a", From: 0, To: 16, Start: 0, End: 16}, {Name: "b", From: 16, To: 32, Start: 16, End: 32}}}
}

// steady is a part at a level (a mean square) in each band all along.
func steady(name string, notes []Note, bands ...float64) Part {
	p := Part{Name: name, Notes: notes, Line: 7}
	var b [synth.BandCount]float64
	copy(b[:], bands)
	for range 320 {
		p.Bands = append(p.Bands, b)
	}
	return p
}

func every(n int, step, long float64, pitch ...int) []Note {
	var out []Note
	for i := range n {
		out = append(out, Note{At: float64(i) * step, Len: long, Pitch: pitch[i%len(pitch)]})
	}
	return out
}

func found(r Report, kind string) *Finding {
	for i := range r.Findings {
		if r.Findings[i].Kind == kind {
			return &r.Findings[i]
		}
	}
	return nil
}

func TestWhatIsFound(t *testing.T) {
	change := func(n []Note) []Note { // a last bar of its own, so it is no loop
		n[len(n)-1].Pitch += 2
		return n
	}
	lead, keys := every(8, 4, 2, 73), every(8, 4, 2, 60)
	r := Listen(song(steady("lead", lead, 0, 0, .01), steady("keys", keys, 0, .01)))
	if f := found(r, Clash); f == nil || !strings.Contains(f.What, "lead C#5 and keys C4 sound together") || !strings.Contains(f.What, "4 times, first at bar 1 beat 1") || f.Section != "a b" || f.Line != 7 {
		t.Errorf("clash: %+v", r.Findings)
	}
	if f := found(r, Loop); f == nil || !strings.Contains(f.What, "the same bar 8 times") {
		t.Errorf("loop: %+v", r.Findings)
	}
	if f := found(r, Same); f == nil {
		t.Errorf("same: %+v", r.Findings)
	}
	// the chord has both: no clash
	s := song(steady("lead", change(lead), 0, 0, .01), steady("keys", keys, 0, .01))
	for i := range s.Sections {
		s.Sections[i].Chords = []Chord{{From: 0, To: 32, Name: "Dbmaj7", Notes: []int{49, 53, 56, 60}}}
	}
	if f := found(Listen(s), Clash); f != nil && f.Section == "a" {
		t.Errorf("the chord's own notes clash: %+v", f)
	}
	// kick and bass in one place, until one makes room
	bass, kick := steady("bass", every(8, 4, 2, 36), .02), steady("kick", every(32, 1, .2, 60), .02)
	kick.Drum = true
	if f := found(Listen(song(bass, kick)), Lows); f == nil || !strings.Contains(f.What, "100% of the time") {
		t.Error("the lows are not shared")
	}
	bass.Ducks = []string{"kick"}
	if found(Listen(song(bass, kick)), Lows) != nil {
		t.Error("the bass ducks, and is told of")
	}
	r = Listen(song(steady("pad", every(8, 4, 4, 60), 0, .02), steady("bell", every(8, 4, 1, 72), 0, .0002), steady("ghost", every(8, 4, 1, 72), 1e-9)))
	if f := found(r, Hidden); f == nil || f.Parts[0] != "bell" || f.Parts[1] != "pad" || !strings.Contains(f.What, "20 dB under") {
		t.Errorf("hidden: %+v", r.Findings)
	}
	if f := found(r, Silent); f == nil || f.Parts[0] != "ghost" {
		t.Errorf("silent: %+v", r.Findings)
	}
	r = Listen(song(steady("c1", every(8, 4, 1, 60), 0, .02), steady("c2", every(8, 4, 1, 64), 0, .02), steady("c3", every(8, 4, 1, 67), 0, .02)))
	if found(r, Crowded) != nil {
		t.Error("the voices of one chord are a crowd")
	}
	if v := r.Sections[0]; v.Bars != 4 || v.Notes != 3 || v.Bands[1] != 1 || v.DB > -12 || v.DB < -12.3 {
		t.Errorf("%+v", v)
	}
	if r := Listen(Song{}); len(r.Findings) != 0 {
		t.Errorf("nothing at all: %+v", r)
	}
}

func TestSinceLastTime(t *testing.T) {
	one := Listen(song(steady("lead", every(8, 4, 2, 73), 0, 0, .01), steady("keys", every(8, 4, 2, 60), 0, .01)))
	was := one.Keep(map[string]string{"lead": "x", "keys": "y"})
	two := Listen(song(steady("lead", every(8, 4, 2, 72), 0, 0, .01), steady("bass", every(8, 4, 2, 36), .01)))
	s := two.Since(&was, map[string]string{"lead": "z", "bass": "w"})
	if strings.Join(s.New, "") != "bass" || strings.Join(s.Gone, "") != "keys" || strings.Join(s.Changed, "") != "lead" || s.Fixed < 1 || len(s.Added) < 1 {
		t.Errorf("%+v", s)
	}
	if two.Since(nil, nil) != nil {
		t.Error("the first time is since something")
	}
}

// A bass with nothing above its lows is one a phone does not play; a saw is
// not one, nor a sine with a part over it, nor a drum, nor a tune.
func TestABassOnlyFelt(t *testing.T) {
	notes := every(8, 4, 2, 31, 33)
	sine, saw := steady("bass", notes, .02, .001, .0000001), steady("bass", notes, .02, .004, .0003)
	for _, c := range []struct {
		parts []Part
		want  bool
	}{
		{[]Part{sine}, true}, {[]Part{saw}, false},
		{[]Part{sine, steady("bass_top", notes, 0, .001, .0003)}, false},
		{[]Part{steady("lead", every(8, 4, 2, 73, 74), .02, .001)}, false},
		{[]Part{{Name: "kick", Drum: true, Notes: notes, Bands: sine.Bands}}, false},
	} {
		if f := found(Listen(song(c.parts...)), Felt); (f != nil) != c.want || f != nil && (f.Section != "a b" || f.Parts[0] != "bass") {
			t.Errorf("%s: %+v", c.parts[len(c.parts)-1].Name, f)
		}
	}
}

// Noise has no notes: a section that has only that is not empty, and one
// with it and one without are not the same.
func TestAPartWithNoNotesIsThere(t *testing.T) {
	wind := steady("wind", nil, 0, 0, 0, .01)
	for i := range 160 { // the second section alone
		wind.Bands[i] = [synth.BandCount]float64{}
	}
	r := Listen(song(wind, steady("still", nil), Part{Name: "hall", Bus: true, Bands: steady("", nil, .01).Bands}))
	if a, b := r.Sections[0], r.Sections[1]; len(a.Parts) != 0 || strings.Join(b.Parts, " ") != "wind" || b.Notes != 0 {
		t.Errorf("%+v %+v", a, b)
	}
}
