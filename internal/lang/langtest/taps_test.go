package langtest

import (
	"testing"

	"github.com/susynth/susynth-glicol/internal/lang"
)

const tapsSong = `# a song in taps
tempo 96

lead: 60 _ 64 67
  # indented, and still a comment
kick!: x _ x _ x _ _ x
hat!: _ x
`

// The toy language passes what every language is held to, as a reader, a
// writer and an engine.
func TestTapsIsALanguage(t *testing.T) {
	var _ lang.PartWriter = Taps.Reader.(lang.PartWriter)
	Check(t, Taps.Reader, tapsSong, "one: 60")
	CheckEngine(t, Taps, tapsSong, 400, 480)
}

func TestTapsReadsWhatItSays(t *testing.T) {
	r := Taps.Read(tapsSong + "what is this\nlead: 62\nbass: 40 q\ntempo 9\n")
	if len(r.Parts) != 3 || r.Parts[1].Name != "kick" || r.Parts[1].First != 6 || r.Tempo != 96 || len(r.Comments) != 2 {
		t.Fatalf("%+v", r)
	}
	if len(r.Mistakes) != 4 || r.Mistakes[2].Line != 10 || r.Mistakes[2].From != 9 || r.Mistakes[2].To != 10 {
		t.Fatalf("mistakes %+v", r.Mistakes)
	}
	// a drum's notes say they are drums, a pitch's do not, and a note says its line
	p, err := Taps.Start(lang.Options{SampleRate: 48000})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Update(tapsSong); err != nil {
		t.Fatal(err)
	}
	b, _ := p.Render(480)
	if len(b.Notes) != 2 || b.Notes[0].Part != "lead" || b.Notes[0].Drum != "" || b.Notes[0].Pitch != 60 || b.Notes[0].Line != 4 || b.Notes[1].Drum != "kick" {
		t.Fatalf("first block %+v", b.Notes)
	}
	// what Taps is and is not, of the things of playing live
	if _, ok := p.(lang.BarWaiter); !ok {
		t.Errorf("taps does not wait for the bar")
	}
	if _, ok := p.(lang.Sender); ok {
		t.Errorf("taps takes numbers, which it has nowhere to put")
	}
	// new code waits for the bar line: the old bar's last notes, then the new set's first
	w := p.(lang.BarWaiter)
	w.WaitForBar(true)
	if err := p.Update("lead: 72 72 72 72"); err != nil || w.Taken() != 1 {
		t.Fatalf("taken %d, %v", w.Taken(), err)
	}
	bar := 4 * 60 * 48000 / 96 // frames
	var pitches []float64
	for at := 480; at < bar+480; at += 480 {
		b, _ := p.Render(480)
		for _, n := range b.Notes {
			if n.Part == "lead" {
				pitches = append(pitches, n.Pitch)
			}
		}
	}
	if w.Taken() != 2 || len(pitches) != 3 || pitches[0] != 64 || pitches[1] != 67 || pitches[2] != 72 {
		t.Fatalf("across the bar line lead played %v, taken %d", pitches, w.Taken())
	}
	if p.Update("lead: 60 oops") == nil {
		t.Fatalf("it took a set with a mistake")
	}
}

// A registry tells Taps from another language by a file's ending.
func TestTapsInARegistry(t *testing.T) {
	var r lang.Registry
	if err := r.Add(Taps); err != nil {
		t.Fatal(err)
	}
	if l, ok := r.ByFile("demo.taps"); !ok || l.Describe().CommentMark != "#" {
		t.Fatalf("demo.taps: %v", ok)
	}
}
