package live

import (
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// testCache keeps the compiled engine for every test in the package.
var testCache = func() string {
	d, err := os.MkdirTemp("", "susynth-test-")
	if err != nil {
		return ""
	}
	return d
}()

func render(t *testing.T, code string, seconds float64) ([]float32, []Note, *engine.Engine) {
	t.Helper()
	eng := engine.New()
	var out []float32
	notes, err := Render(eng, testCache, code, seconds, func(b []float32) error {
		out = append(out, b...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out, notes, eng
}

func peak(s []float32) (p float64) {
	for _, x := range s {
		p = math.Max(p, math.Abs(float64(x)))
	}
	return p
}

func TestRenderIsGlicolsSoundThroughTheMixer(t *testing.T) {
	out, notes, eng := render(t, "lead: sin 440 >> mul 0.25\nbass: sin 110 >> mul 0.25", 1)
	for _, n := range notes {
		if n.Kind == "err" {
			t.Fatalf("refused: %+v", n)
		}
	}
	if len(out) != 2*engine.SampleRate {
		t.Fatalf("%d samples", len(out))
	}
	// Two sines at 0.25 each: the peak is just under 0.5, as Glicol alone
	// gives it, and well under what the limiter holds down.
	if p := peak(out[len(out)/2:]); p < 0.45 || p > 0.5 {
		t.Fatalf("peak %v, want about 0.5", p)
	}
	if got := eng.Played(); len(got) != 2 || got[0] != "lead" || got[1] != "bass" {
		t.Fatalf("tracks, in the order of the code: %v", got)
	}
}

func TestRefusedCode(t *testing.T) {
	out, notes, _ := render(t, "a: sin 440\nb: sin 110 >> nosuch 1", 0.1)
	if len(notes) != 1 || notes[0].Kind != "err" || notes[0].Line != 2 {
		t.Fatalf("%+v", notes)
	}
	if len(out) != 0 {
		t.Fatal("refused code was rendered")
	}
}

// Code that used to make Glicol itself fail (a psynth pattern, an expr or
// meta script it cannot read, sendpass) is refused with the line and the
// reason, and nothing is heard.
func TestCodeGlicolCannotMakeIsRefused(t *testing.T) {
	for code, why := range map[string]string{
		"b: sin 220 >> mul 0.1\na: psynth `1`":                      "psynth: \"1\" is not a note",
		"b: sin 220 >> mul 0.1\na: sin 1 >> expr `q`":               "expr: \"q\" cannot be worked out",
		"b: sin 220 >> mul 0.1\na: meta `1 +`":                      "meta: its script cannot run",
		"b: sin 220 >> mul 0.1\na: sin 1 >> sendpass ~b\n~b: sin 2": "Instead: use the ~chain itself",
	} {
		out, notes, _ := render(t, code, 0.1)
		if len(notes) != 1 || notes[0].Kind != "err" || !strings.Contains(notes[0].Text, why) || notes[0].Line != 2 {
			t.Errorf("%q: %+v", code, notes)
		}
		if len(out) != 0 {
			t.Errorf("%q was rendered", code)
		}
	}
}

// pan with a number is given to Glicol as a chain
// made from the number, so the code plays as glicol.org's does.
func TestPanWithANumberPlays(t *testing.T) {
	out, notes, _ := render(t, "a: sin 440 >> pan 0.5 >> mul 0.5", 0.1)
	for _, n := range notes {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("%+v", notes)
		}
	}
	if p := peak(out); p < 0.1 {
		t.Fatalf("peak %v: silent", p)
	}
}

func TestTempoFromAComment(t *testing.T) {
	// At 240 bpm a bar is a second: two steps are half a second apart.
	out, _, eng := render(t, "// bpm 240\no: seq 60 60 >> bd 0.05", 1)
	if eng.BPM() != 240 {
		t.Fatalf("bpm %v", eng.BPM())
	}
	// The kick's loudest moments: one near the start, one near the middle.
	first, second := peak(out[:2*4800]), peak(out[2*24000:2*28800])
	quiet := peak(out[2*16000 : 2*23000])
	if first < 0.2 || second < 0.2 || quiet > first/4 {
		t.Fatalf("kicks %v and %v, between them %v", first, second, quiet)
	}
}

// play renders seconds of sound from a live sequencer, a block at a time,
// with no clock but the engine's own.
func play(s *Seq, seconds float64) []float32 {
	var out []float32
	for left := int(seconds * engine.SampleRate); left > 0; left -= 480 {
		s.tick()
		out = append(out, s.Eng.Render(480)...)
	}
	return out
}

func trackNames(e *engine.Engine) (names []string) {
	for _, t := range e.Snapshot().Tracks {
		names = append(names, t.Name)
	}
	return names
}

func TestAChangeWaitsForTheBarAndStopStartsAgain(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	const a = "a: sin 220 >> mul 0.1"
	s.Run(a, 0)
	if ns := s.Notes(); len(ns) != 1 || ns[0].Kind != "ran" || ns[0].When != "" {
		t.Fatalf("the first run: %+v", ns)
	}
	play(s, 1)
	if got := trackNames(s.Eng); len(got) != 1 || got[0] != "a" {
		t.Fatalf("tracks %v", got)
	}

	// A second chain, a second in: it waits for the bar line, at 2 s.
	s.Run(a+"\nb: sin 330 >> mul 0.1", 0)
	if ns := s.Notes(); len(ns) != 1 || ns[0].Kind != "ran" || ns[0].When != OnBar {
		t.Fatalf("the change: %+v", ns)
	}
	play(s, 0.9)
	if got := trackNames(s.Eng); len(got) != 1 {
		t.Fatalf("before the bar: tracks %v", got)
	}
	play(s, 0.2)
	if got := trackNames(s.Eng); len(got) != 2 || got[1] != "b" {
		t.Fatalf("after the bar: tracks %v", got)
	}

	// Code Glicol refuses changes nothing.
	s.Run("a: sin 220 >> nosuch 1", 0)
	if ns := s.Notes(); len(ns) != 1 || ns[0].Kind != "err" || ns[0].Line != 1 {
		t.Fatalf("refused code: %+v", ns)
	}
	if out := play(s, 0.5); peak(out[len(out)/2:]) < 0.1 || !s.Running() {
		t.Fatal("the music stopped at refused code")
	}

	// With changes at once, a chain is gone within a block or two.
	s.SetChangeOn(OnNow)
	s.Run("b: sin 330 >> mul 0.1", 0)
	play(s, 0.05)
	if got := s.feed.names; len(got) != 1 || got[0] != "b" {
		t.Fatalf("at once: Glicol plays %v", got)
	}

	s.Stop(false)
	if out := play(s, 0.5); peak(out[len(out)/2:]) > 1e-4 || s.Running() || len(trackNames(s.Eng)) != 0 {
		t.Fatalf("after Stop: peak %v, running %v, tracks %v", peak(out[len(out)/2:]), s.Running(), trackNames(s.Eng))
	}
	s.Run(a, 0)
	if out := play(s, 0.5); peak(out[len(out)/2:]) < 0.09 {
		t.Fatalf("after running again: peak %v", peak(out))
	}
	if got := trackNames(s.Eng); len(got) != 1 || got[0] != "a" {
		t.Fatalf("after running again: tracks %v", got)
	}
}

func TestASampleAModuleBringsPlays(t *testing.T) {
	out, notes, _ := render(t, `kick: seq 60 _ 60 _ >> sp \test_kick >> mul 0.8`, 1.5)
	for _, n := range notes {
		if n.Kind == "err" {
			t.Fatalf("%+v", n)
		}
	}
	// at 120 bpm a bar is 2 s: the kicks fall at 0 and 1 s
	first, second, between := peak(out[:2*4800]), peak(out[2*48000:2*52800]), peak(out[2*30000:2*46000])
	if first < 0.2 || second < 0.2 || between > first/3 {
		t.Fatalf("kicks %v and %v, between them %v", first, second, between)
	}
}

func TestAMissingSampleIsNamedOnItsLine(t *testing.T) {
	_, notes, _ := render(t, "a: sin 440 >> mul 0.1\nb: seq 60 >> sp \\no_such_thing", 0.1)
	if len(notes) != 2 || !notes[0].Warn || notes[0].Line != 2 || !strings.Contains(notes[0].Text, `\no_such_thing`) || notes[1].Kind != "ran" {
		t.Fatalf("%+v", notes)
	}
}

// ~input with no audio input connected says why it is silent, once.
func TestInputWithNoInputSaysSo(t *testing.T) {
	_, notes, _ := render(t, "o: ~input >> mul 0.5\nb: sin 440 >> mul 0.1", 0.1)
	said := 0
	for _, n := range notes {
		if n.Warn && strings.Contains(n.Text, "Audio input") {
			said++
		}
	}
	if said != 1 {
		t.Fatalf("said %d times: %+v", said, notes)
	}
	_, notes, _ = render(t, "// ~input in a comment\nb: sin 440 >> mul 0.1", 0.1)
	for _, n := range notes {
		if n.Warn {
			t.Fatalf("%+v", notes)
		}
	}
}

// hpf as every Glicol release has it lets the bass through thousands of
// times louder than it went in (Glicol's issue 195: a saw through hpf 90).
// The limiter holds what is heard under full scale, and the fix, asked for
// with "// glicol: fixed", makes it an ordinary sound.
func TestTheLimiterHoldsAFilterThatBlowsUp(t *testing.T) {
	const blast = "o: saw 55 >> hpf 90.0 1.0"
	vm, err := main.Engine().Start(lang.Options{SampleRate: engine.SampleRate, CacheDir: testCache})
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	if err := vm.Update(blast); err != nil {
		t.Fatal(err)
	}
	raw := make([]float32, 2*engine.SampleRate)
	if err := vm.(runner.Mixer).Mix(raw); err != nil {
		t.Fatal(err)
	}
	if p := peak(raw); p < 100 {
		t.Fatalf("Glicol's own sound peaks at %v: the filter no longer blows up, so this tests nothing", p)
	}
	out, notes, _ := render(t, blast, 2)
	for _, n := range notes {
		if n.Kind == "err" {
			t.Fatal(n.Text)
		}
	}
	if p := peak(out); !(p < 1) || p < 0.5 {
		t.Errorf("heard, it peaks at %v: want it held just under full scale", p)
	}
	if err := vm.Update("// glicol: fixed\n" + blast); err != nil {
		t.Fatal(err)
	}
	vm.(runner.Mixer).Mix(raw) // the blast dies away
	if err := vm.(runner.Mixer).Mix(raw); err != nil {
		t.Fatal(err)
	}
	if p := peak(raw); p > 3 || p < 0.5 {
		t.Errorf("fixed, Glicol's own sound peaks at %v: want about a saw's", p)
	}
}

// A set that names a sample there is none of plays: its other chains are
// heard, that one is silent, no other sound plays in its place, and it is
// said once on its line. Checking the set still finds a mistake.
func TestASetPlaysWithoutASampleThatIsNotThere(t *testing.T) {
	const code = "a: sin 440 >> mul 0.1\nb: seq 60 60 >> sp \\no_such_thing\nc: seq 60 >> sp \\no_such_thing"
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run(code, 1)
	play(s, 1)
	said := 0
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Errorf("refused: %+v", n)
		}
		if n.Warn && n.Line == 2 && strings.Contains(n.Text, `there is no sample called \no_such_thing`) {
			said++
		}
	}
	if l := levels(s); l["a"] < 0.05 || l["b"] != 0 || l["c"] != 0 {
		t.Errorf("levels: %v", l)
	}
	if said != 1 {
		t.Errorf("said %d times", said)
	}
	if n := s.Check(code); len(n) != 1 || n[0].Kind != "err" || n[0].Line != 2 {
		t.Errorf("checked: %+v", n)
	}
	// and one it fits to the tempo
	_, notes, _ := render(t, "// fit \\no_such_thing 2 beats\na: sin 440 >> mul 0.1\nb: seq 60 >> sp \\no_such_thing", 0.5)
	warned := 0
	for _, n := range notes {
		if n.Kind == "err" {
			t.Errorf("fitted, refused: %+v", n)
		}
		if n.Warn && strings.Contains(n.Text, "no sample called") {
			warned++
		}
	}
	if warned != 1 {
		t.Errorf("fitted, said %d times: %+v", warned, notes)
	}
}

// A sample that was not there, and is put in the folder while the set
// plays, is heard when the set is run again as it is: the silence the
// engine was given for it is not kept.
func TestASampleThatComesLaterIsHeard(t *testing.T) {
	dir := ownFolders(t)
	os.MkdirAll(dir, 0o755)
	synth.LoadSamples(dir)
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	const code = "// bpm 240\nb: seq 60 60 60 60 >> sp \\late_one >> mul 0.5"
	s.Run(code, 1)
	play(s, 1)
	if l := levels(s)["b"]; l != 0 {
		t.Fatalf("a sample that is not there sounds: %v", l)
	}
	if err := os.WriteFile(filepath.Join(dir, "late_one.wav"), toneWAV(), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Run(code, 2)
	play(s, 1)
	if l := levels(s)["b"]; l < 0.01 {
		t.Errorf("the sample is there now, and the chain is at %v:\n%s", l, kinds(s.Notes()))
	}
	for _, tr := range s.Eng.Snapshot().Tracks { // and it is called what the set calls it
		if strings.TrimPrefix(tr.Src, "@sp.") != "late_one" {
			t.Errorf("track %s says it plays %q", tr.Name, tr.Src)
		}
	}
}
