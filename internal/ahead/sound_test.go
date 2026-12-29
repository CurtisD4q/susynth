package ahead_test

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/ahead/aheadtest"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

func parts(code string) (names []string) {
	for _, p := range rounds.New().Read(code).Parts {
		names = append(names, p.Name)
	}
	return names
}

func player(t *testing.T, o ahead.Options) *ahead.Player {
	t.Helper()
	o.Parts = parts
	p, err := ahead.Engine(func() (lang.NotePlayer, io.Closer, error) { return rounds.New(), nil, nil }, o).Start(lang.Options{SampleRate: aheadtest.Rate})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p.(*ahead.Player)
}

// rendered is what p plays in so many blocks of 480 frames: each part's left
// side, and its notes with the frame each starts on.
func rendered(t *testing.T, p *ahead.Player, blocks int) (sound map[string][]float32, notes []lang.Note) {
	t.Helper()
	sound = map[string][]float32{}
	for b := range blocks {
		blk, err := p.Render(480)
		if err != nil {
			t.Fatal(err)
		}
		for i, part := range blk.Parts {
			for len(sound[part]) < b*480 {
				sound[part] = append(sound[part], 0)
			}
			for f := range 480 {
				sound[part] = append(sound[part], blk.Sound[i][2*f])
			}
		}
		for _, n := range blk.Notes {
			n.Frame += b * 480
			notes = append(notes, n)
		}
	}
	return sound, notes
}

const voiced = `tempo 120

lead:
  play 60 for 0.5 level 0.75
  rest 1

drums:
  hit thud for 0.25 level 0.5
  rest 0.5
  hit mine for 0.25
  rest 0.5
  play 40 on organ for 0.25
  rest 1
`

// The source is given the notes it sounds and no others, and each part's
// sound is what it makes of them, on their frames. A note it has is marked, so
// that nothing sounds it twice. The person's own sample is theirs to play,
// though the source has one of its name; and what nothing has is silent. The
// set is told of all there is.
func TestTheSourceMakesTheSoundOfItsNotes(t *testing.T) {
	src := &aheadtest.Steps{Voices: []string{"bell"}, Samples: []string{"thud", "mine"}}
	p := player(t, ahead.Options{Wait: 5 * time.Second, Sound: src.Open, Samples: func() []string { return []string{"mine"} }})
	if err := p.Update(voiced); err != nil {
		t.Fatal(err)
	}
	sound, notes := rendered(t, p, 100) // a second: two beats
	for f, want := range map[int]float32{0: 0.75, 11999: 0.75, 12000: 0, 23999: 0, 24000: 0.75, 35999: 0.75, 36000: 0} {
		if got := sound["lead"][f]; got != want {
			t.Errorf("the lead is at %v at frame %d, want %v", got, f, want)
		}
	}
	for f, want := range map[int]float32{0: 0.5, 5999: 0.5, 6000: 0, 12000: 0, 24000: 0, 47999: 0} {
		if got := sound["drums"][f]; got != want {
			t.Errorf("the drums are at %v at frame %d, want %v", got, f, want)
		}
	}
	marks := map[string]bool{}
	for _, n := range notes {
		marks[n.Part+" "+n.Voice] = n.Sounded
	}
	if !marks["lead bell"] || !marks["drums thud"] || marks["drums mine"] || marks["drums organ"] || len(marks) != 4 {
		t.Errorf("sounded: %v", marks)
	}
	var said []string
	for _, ev := range p.Said() {
		said = append(said, ev.Text)
	}
	if !slices.Equal(said, []string{"there is no voice called organ"}) {
		t.Errorf("the set was told %q", said)
	}
	if c := p.Counts(); c != (ahead.Counts{}) {
		t.Errorf("%+v", c)
	}
}

// takes is a source that sounds the person's own samples but one that is too long.
type takes struct {
	*aheadtest.Steps
	ready []string
	waits time.Duration
}

func (*takes) Own(names []string) map[string]bool { return map[string]bool{"mine": true, "bell": true} }
func (s *takes) Ready(names []string, wait time.Duration) {
	s.ready, s.waits = append(s.ready, names...), max(s.waits, wait)
}

// A source that sounds the person's own samples is given their notes too, and has them made ready as the set
// is run. A file waits for them.
func TestTheSourceSoundsTheirOwnSamples(t *testing.T) {
	src := &takes{Steps: &aheadtest.Steps{Voices: []string{"bell"}, Samples: []string{"thud", "mine"}}}
	p := player(t, ahead.Options{Wait: 5 * time.Second, Samples: func() []string { return []string{"mine", "long"} },
		Uses: func(code string) []string { return rounds.New().Read(code).Samples },
		Sound: func(o lang.Options) (ahead.Source, error) {
			_, err := src.Open(o)
			return src, err
		}})
	p.Unheard(true)
	if err := p.Update(voiced + "  hit long for 0.25\n"); err != nil {
		t.Fatal(err)
	}
	_, notes := rendered(t, p, 100)
	marks := map[string]bool{}
	for _, n := range notes {
		marks[n.Voice+n.Drum] = n.Sounded
	}
	if !marks["minemine"] || marks["longlong"] {
		t.Errorf("sounded: %v", marks)
	}
	if !slices.Contains(src.ready, "mine") || src.waits == 0 {
		t.Errorf("made ready are %v, and it waits %v", src.ready, src.waits)
	}
}

// A part that is taken out of the set sounds until its long note is over, and
// is then gone. A set with nothing in it ends everything at once, and so does
// starting again; the clock then begins anew, for the source too.
func TestAPartThatIsGoneRingsOut(t *testing.T) {
	src := &aheadtest.Steps{Voices: []string{"bell"}}
	p := player(t, ahead.Options{Wait: 5 * time.Second, Sound: src.Open})
	const lead = "\nlead:\n  play 60 for 0.1\n  rest 0.5\n"
	if err := p.Update("tempo 120\n" + lead + "\npad:\n  play 48 for 2 level 0.5\n  rest 8\n"); err != nil {
		t.Fatal(err)
	}
	rendered(t, p, 20)
	if err := p.Update("tempo 120\n" + lead); err != nil {
		t.Fatal(err)
	}
	sound, _ := rendered(t, p, 200) // the pad's note is over at 1 s: 0.8 s on
	if pad := sound["pad"]; len(pad) < 38400 || pad[38399] != 0.5 || len(pad) > 38400+960 {
		t.Errorf("the pad is given for %d frames", len(pad))
	}
	if sound["lead"][95999] != 0 || len(sound["lead"]) != 96000 {
		t.Errorf("the lead is given for %d frames", len(sound["lead"]))
	}
	for name, stop := range map[string]func() error{"emptied": func() error { return p.Update("") }, "restarted": p.Restart} {
		if err := p.Update("tempo 120\n\npad:\n  play 48 for 8 level 0.5\n  rest 16\n"); err != nil {
			t.Fatal(err)
		}
		rendered(t, p, 50)
		began := src.Began
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if src.Began <= began {
			t.Errorf("%s: the source was not told", name)
		}
		if sound, notes := rendered(t, p, 50); len(sound) != 0 || len(notes) != 0 {
			t.Errorf("%s: %d parts still sound, %d notes", name, len(sound), len(notes))
		}
		if err := p.Update("tempo 120\n\npad:\n  play 48 for 1\n  rest 1\n"); err != nil {
			t.Fatal(err)
		}
		sound, notes := rendered(t, p, 100)
		if len(notes) == 0 || !notes[0].Sounded {
			t.Fatalf("%s, and run again: %+v", name, notes)
		}
		if at := notes[0].Frame; sound["pad"][at] != 0.5 || at > 0 && sound["pad"][at-1] != 0 {
			t.Errorf("%s, and run again: the note is at %d and its sound is not", name, at)
		}
	}
}

// Without its source the set plays on, and what the source was to sound is
// silent, and said: nothing stands in for it. A source that is late is said
// to be. A file is not made with either missing.
func TestWithoutItsSourceASetIsSilentAndSaidToBe(t *testing.T) {
	heard := func(p *ahead.Player, what string) {
		t.Helper()
		if err := p.Update(voiced); err != nil {
			t.Fatal(err)
		}
		sound, notes := rendered(t, p, 100)
		if len(notes) < 3 || !slices.ContainsFunc(notes, func(n lang.Note) bool { return n.Sounded }) {
			t.Errorf("%s: its notes are %+v", what, notes)
		}
		for part, x := range sound {
			if slices.ContainsFunc(x, func(v float32) bool { return v != 0 }) {
				t.Errorf("%s: %s sounds", what, part)
			}
		}
		if said := p.Said(); !slices.ContainsFunc(said, func(ev lang.Event) bool {
			return ev.Kind == lang.EventMistake && strings.Contains(ev.Text, what)
		}) {
			t.Errorf("%s: said %+v", what, said)
		}
	}
	none := func(lang.Options) (ahead.Source, error) { return nil, errors.New("it has no program") }
	heard(player(t, ahead.Options{Sound: none, Wait: time.Second}), "the voices are not here, and what they play is silent: it has no program")
	late := &aheadtest.Steps{Voices: []string{"bell"}, Samples: []string{"thud"}}
	late.Say("something of its own")
	p := player(t, ahead.Options{Sound: late.Open, Wait: 2 * time.Millisecond})
	if err := p.Update(voiced); err != nil {
		t.Fatal(err)
	}
	for began := false; !began; { // it is not in time once the set has begun: until then the set waits for it
		_, notes := rendered(t, p, 1)
		began = len(notes) > 0
	}
	late.Hang(true)
	heard(p, "the voices were late")
	if p.Counts().Silent != 100 {
		t.Errorf("%+v", p.Counts())
	}
	for what, open := range map[string]func(lang.Options) (ahead.Source, error){"it has no program": none, "the voices did not answer, 0.0 seconds into the set": late.Open} {
		p := player(t, ahead.Options{Sound: open, Limit: 100 * time.Millisecond})
		p.Unheard(true)
		if err := p.Update(voiced); err != nil {
			t.Fatal(err)
		}
		var err error
		for range 5 {
			if _, err = p.Render(480); err != nil {
				break
			}
		}
		if err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("a file: %v, want %q", err, what)
		}
	}
}

// The effects that the code opens, and the changes, go to the source with the
// notes. Their numbers are its alone:
// those of a set in another copy of the language are others, and what the copy
// before had open is ended. A sample of the person's own goes by its effect, and
// that is said.
func TestTheEffectsOfTheCodeGoToTheSource(t *testing.T) {
	src := &aheadtest.Steps{Voices: []string{"bell"}, Samples: []string{"thud"}}
	p := player(t, ahead.Options{Wait: 5 * time.Second, Sound: src.Open, Samples: func() []string { return []string{"mine"} }})
	const code = "tempo 120\n\nlead:\n  through echo time 0.5\n  play 60\n  rest 0.5\n  turn level 0.25\n  turn it all time 1\n  hit mine\n  rest 0.5\n"
	p.OfSet(1)
	if err := p.Update(code); err != nil {
		t.Fatal(err)
	}
	rendered(t, p, 100)
	p.OfSet(2)
	if err := p.Update(code + "\n"); err != nil {
		t.Fatal(err)
	}
	rendered(t, p, 100)
	open, had := map[int64]bool{}, map[int64]bool{}
	effects, turns := 0, 0
	for _, ev := range src.Other() {
		switch ev.Kind {
		case lang.EventEffect:
			if effects++; had[ev.ID] || ev.Voice != "echo" || len(ev.Options) != 1 {
				t.Errorf("an effect: %+v", ev)
			}
			open[ev.ID], had[ev.ID] = true, true
		case lang.EventEffectEnd:
			if !open[ev.ID] {
				t.Errorf("it ends what is not open: %+v", ev)
			}
			delete(open, ev.ID)
		case lang.EventChange:
			turns++
		default:
			t.Errorf("%+v", ev)
		}
	}
	if effects < 4 || turns < 7 || len(open) != 1 {
		t.Errorf("%d effects opened, %d changes, and %d are open at the end", effects, turns, len(open))
	}
	dry := 0
	for _, ev := range p.Said() {
		if ev.Line == 9 && ev.Text == "mine is a sample of your own, and plays without the effect it is in" {
			dry++
		}
	}
	if dry != 2 { // once for each set
		t.Errorf("it is said %d times", dry)
	}
	if c := p.Counts(); c != (ahead.Counts{}) {
		t.Errorf("%+v", c)
	}
}
