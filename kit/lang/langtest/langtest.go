// Package langtest is what every language is held to, and a small
// language to hold the program to. Check asks a language the questions the
// program will, of text it should read and text it should not, and fails
// where an answer is one the program could not use. Taps is a language of
// a few lines that is nothing like Glicol: what works with it does not
// lean on Glicol being the language. Only tests use this package.
package langtest

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
)

// Check holds a language's Reader to what the program needs of it, on each
// of sets (text it reads well), and on text that is none of its own. A
// Reader that is a PartWriter is also asked to write back every part it
// can read the notes of.
func Check(t *testing.T, r lang.Reader, sets ...string) {
	t.Helper()
	if l, ok := r.(lang.Language); ok {
		r = l.Reader // the Reader itself, which may be a PartWriter
	}
	d := r.Describe()
	if d.Name == "" || d.Name != strings.ToLower(d.Name) || strings.ContainsAny(d.Name, " \t/") {
		t.Errorf("its name is %q: one lower-case word", d.Name)
	}
	if d.Kind != lang.Sound && d.Kind != lang.Notes {
		t.Errorf("its kind is %q", d.Kind)
	}
	if len(d.Extensions) == 0 {
		t.Errorf("it has no file ending")
	}
	for _, e := range d.Extensions {
		if !strings.HasPrefix(e, ".") || len(e) < 2 || e != strings.ToLower(e) {
			t.Errorf("its file ending %q: a dot and lower-case letters", e)
		}
	}
	if strings.TrimSpace(d.CommentMark) == "" || d.CommentMark != strings.TrimSpace(d.CommentMark) {
		t.Errorf("its comment mark is %q", d.CommentMark)
	}
	if d.PartWord == "" || d.PartWord != strings.ToLower(strings.TrimSpace(d.PartWord)) {
		t.Errorf("its word for a part is %q", d.PartWord)
	}
	if !(d.MinTempo > 0 && d.MaxTempo > d.MinTempo) {
		t.Errorf("its tempos are %v to %v", d.MinTempo, d.MaxTempo)
	}
	if d.StartTempo != 0 && !(d.StartTempo >= d.MinTempo && d.StartTempo <= d.MaxTempo) {
		t.Errorf("a set starts at %v, and its tempos are %v to %v", d.StartTempo, d.MinTempo, d.MaxTempo)
	}
	if d.Version != "" && len(d.Versions) > 0 && !slices.Contains(d.Versions, d.Version) {
		t.Errorf("its version %s is not one of %v", d.Version, d.Versions)
	}
	if !reflect.DeepEqual(d, r.Describe()) {
		t.Errorf("it describes itself two ways")
	}
	if len(sets) == 0 {
		t.Errorf("Check was given no set to read")
	}
	for i, code := range sets {
		got := checkReading(t, r, d, code)
		if len(got.Parts) == 0 {
			t.Errorf("set %d: no parts read in a set that should have some", i)
		}
		// a comment more is a comment more, and nothing else
		with := checkReading(t, r, d, code+"\n"+d.CommentMark+" langtest was here")
		if len(with.Comments) != len(got.Comments)+1 || !reflect.DeepEqual(with.Parts, got.Parts) {
			t.Errorf("set %d: a comment added at the end gives %d comments from %d, parts %v from %v", i, len(with.Comments), len(got.Comments), with.Parts, got.Parts)
		} else if c := with.Comments[len(with.Comments)-1]; c.Text != "langtest was here" || c.Line != strings.Count(code, "\n")+2 {
			t.Errorf("set %d: the comment added reads %+v", i, c)
		}
		if w, ok := r.(lang.PartWriter); ok {
			checkWriting(t, w, i, code, got)
		}
	}
	// what is not its own: read, never refused, and never a crash
	for _, code := range []string{"", "\n\n", "\x00\xff\xfe", strings.Repeat("(((", 500), "한국어 🎹\r\n\ttab", d.CommentMark, strings.Repeat(d.CommentMark+" x\n", 300)} {
		checkReading(t, r, d, code)
	}
}

// checkReading reads code and holds the reading to its text.
func checkReading(t *testing.T, r lang.Reader, d lang.Description, code string) lang.Reading {
	t.Helper()
	got := r.Read(code)
	if again := r.Read(code); !reflect.DeepEqual(got, again) {
		t.Errorf("the same text read twice differs:\n%+v\n%+v", got, again)
	}
	lines := strings.Split(code, "\n")
	names, last := map[string]bool{}, 0
	for _, p := range got.Parts {
		if p.Name == "" || names[p.Name] {
			t.Errorf("a part is called %q, twice or not at all", p.Name)
		}
		names[p.Name] = true
		if p.First <= last || p.Last < p.First || p.Last > len(lines) {
			t.Errorf("part %s is lines %d to %d, after line %d of %d: parts are in order and apart", p.Name, p.First, p.Last, last, len(lines))
		}
		last = max(last, p.Last)
	}
	last = 0
	for _, c := range got.Comments {
		if c.Line <= last || c.Line > len(lines) {
			t.Errorf("a comment is at line %d, after %d of %d", c.Line, last, len(lines))
			continue
		}
		last = c.Line
		text, ok := strings.CutPrefix(strings.TrimSpace(lines[c.Line-1]), d.CommentMark)
		if !ok || strings.TrimSpace(text) != c.Text {
			t.Errorf("line %d is %q, and its comment reads %q", c.Line, lines[c.Line-1], c.Text)
		}
	}
	for _, m := range got.Mistakes {
		if m.Line < 0 || m.Line > len(lines) || strings.TrimSpace(m.Text) == "" || m.From < 0 || m.To < 0 || (m.To > 0 && m.To < m.From) {
			t.Errorf("a mistake that cannot be shown: %+v", m)
		}
	}
	if got.Tempo != 0 && !(got.Tempo >= d.MinTempo && got.Tempo <= d.MaxTempo) {
		t.Errorf("it reads a tempo of %v, outside its own %v to %v", got.Tempo, d.MinTempo, d.MaxTempo)
	}
	if math.IsNaN(got.Tempo) {
		t.Errorf("it reads a tempo that is not a number")
	}
	return got
}

// checkWriting has each part whose notes can be read written back, and
// read again: the same notes, and nothing else in the set changed.
func checkWriting(t *testing.T, w lang.PartWriter, i int, code string, got lang.Reading) {
	t.Helper()
	wrote := 0
	for _, p := range got.Parts {
		notes, err := w.PartNotes(code, p.Name)
		if err != nil {
			continue // not every part is notes: an error says so
		}
		edits, err := w.WritePart(code, p.Name, notes)
		if err != nil {
			continue // nor can every part be written
		}
		wrote++
		now, err := lang.Apply(code, edits)
		if err != nil {
			t.Errorf("set %d, part %s: its edits cannot be made: %v", i, p.Name, err)
			continue
		}
		back, err := w.PartNotes(now, p.Name)
		if err != nil || !sameNotes(back, notes) {
			t.Errorf("set %d, part %s: written and read again it is\n%+v (%v), from\n%+v\nas\n%s", i, p.Name, back, err, notes, now)
		}
		after := w.Read(now)
		if len(after.Parts) != len(got.Parts) || len(after.Comments) != len(got.Comments) {
			t.Errorf("set %d, part %s: writing it left %d parts and %d comments of %d and %d", i, p.Name, len(after.Parts), len(after.Comments), len(got.Parts), len(got.Comments))
		}
	}
	if _, err := w.PartNotes(code, "no such part, surely"); err == nil {
		t.Errorf("set %d: a part that is not there has notes", i)
	}
	if wrote == 0 {
		t.Logf("set %d: no part of it could be written back", i)
	}
}

// sameNotes reports whether two parts are the same notes: every note the
// same, and at the same time to within lang.Near of a beat (a language
// may have no way to write a time exactly: Glicol places a note inside a
// step by a count of underscores).
func sameNotes(a, b score.Part) bool {
	near := func(x, y float64) bool { return math.Abs(x-y) <= lang.Near }
	if !near(a.Beats, b.Beats) || len(a.Notes) != len(b.Notes) {
		return false
	}
	for i, x := range a.Notes {
		y := b.Notes[i]
		if !near(x.At, y.At) || !near(x.Len, y.Len) || !near(x.Glide, y.Glide) {
			return false
		}
		x.At, x.Len, x.Glide, y.At, y.Len, y.Glide = 0, 0, 0, 0, 0, 0
		if x != y {
			return false
		}
	}
	return true
}

// CheckEngine starts two Players on code and holds them to what the
// engine needs: blocks of the size asked for, notes inside them on parts
// the set has, and the same from both.
func CheckEngine(t *testing.T, l lang.Language, code string, blocks, frames int) {
	t.Helper()
	d := l.Describe()
	parts := map[string]bool{}
	for _, p := range l.Read(code).Parts {
		parts[p.Name] = true
	}
	start := func() lang.Player {
		p, err := l.Start(lang.Options{SampleRate: 48000})
		if err != nil {
			t.Fatalf("it does not start: %v", err)
		}
		t.Cleanup(func() { p.Close() })
		if err := p.Update(code); err != nil {
			t.Fatalf("it does not take the set: %v", err)
		}
		return p
	}
	a, b := start(), start()
	notes := 0
	for n := range blocks {
		x, err := a.Render(frames)
		if err != nil {
			t.Fatalf("block %d: %v", n, err)
		}
		if len(x.Parts) != len(x.Sound) {
			t.Fatalf("block %d: %d parts and %d sounds", n, len(x.Parts), len(x.Sound))
		}
		if d.Kind == lang.Notes && len(x.Sound) > 0 {
			t.Errorf("block %d: a language of notes gave sound", n)
		}
		for i, s := range x.Sound {
			if len(s) != 2*frames {
				t.Errorf("block %d: %s has %d samples for %d frames of two sides", n, x.Parts[i], len(s), frames)
			}
			if !parts[x.Parts[i]] {
				t.Errorf("block %d: sound for %s, which the set does not have", n, x.Parts[i])
			}
		}
		for _, nt := range x.Notes {
			notes++
			if nt.Frame < 0 || nt.Frame >= frames || !parts[nt.Part] || nt.Level < 0 || nt.Level > 1 || nt.Length < 0 {
				t.Errorf("block %d: a note the engine cannot play: %+v", n, nt)
			}
		}
		y, err := b.Render(frames)
		if err != nil || !reflect.DeepEqual(x, y) {
			t.Fatalf("block %d: two players of the same set differ (%v)", n, err)
		}
	}
	if notes == 0 {
		t.Errorf("no note in %d blocks of %d frames", blocks, frames)
	}
	checkLive(t, a, code, frames)
	if err := a.Update(code + "\n" + strings.Repeat(")", 3) + " not " + d.Name); err == nil {
		t.Logf("it takes text that is not its own without a word")
	}
	if _, err := a.Render(frames); err != nil {
		t.Errorf("after code it could not take, it no longer plays: %v", err)
	}
}

// checkLive asks a Player for each thing of playing live that it says it
// can do, and holds it to its word.
func checkLive(t *testing.T, p lang.Player, code string, frames int) {
	t.Helper()
	if h, ok := p.(lang.HandPlayer); ok && h.HandVoices() > 0 {
		if !h.HandNote(64, 0.5) {
			t.Errorf("it has %d voices for notes by hand, and did not take one", h.HandVoices())
		}
		if _, err := p.Render(frames); err != nil {
			t.Errorf("after a note by hand: %v", err)
		}
	}
	if w, ok := p.(lang.BarWaiter); ok {
		if err := w.WaitForBar(true); err != nil {
			t.Fatalf("it will not wait for the bar: %v", err)
		}
		was := w.Taken()
		if err := p.Update(code + "\n"); err != nil {
			t.Fatalf("it does not take the set again: %v", err)
		}
		// a bar is at most 8 seconds at the slowest tempo here: by then it is in
		for n := 0; w.Taken() == was && n < 8*48000/frames+1; n++ {
			if _, err := p.Render(frames); err != nil {
				t.Fatalf("waiting for the bar: %v", err)
			}
		}
		if w.Taken() != was+1 {
			t.Errorf("code given while it waits for the bar was taken %d times", w.Taken()-was)
		}
		if err := w.WaitForBar(false); err != nil {
			t.Error(err)
		}
		if err := p.Update(code); err != nil || w.Taken() != was+2 {
			t.Errorf("not waiting, code is taken at once: taken %d times (%v)", w.Taken()-was, err)
		}
	}
	if in, ok := p.(lang.InputTaker); ok {
		if err := in.TakeInput(make([]float32, 2*frames)); err != nil {
			t.Errorf("it does not take a block of input: %v", err)
		}
	}
}
