package glicolvm

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modtest"
)

// options are what these tests start a Glicol of a version with: its
// engine file in the Glicol module the tests are pinned to.
func options(version string) Options {
	src, err := modtest.Glicol.Source()
	if err != nil {
		panic(err)
	}
	wasm, err := os.ReadFile(filepath.Join(src, map[string]string{"0.13.4": "engine.wasm", "0.13.5": "engine-0-13-5.wasm"}[version]))
	if err != nil {
		panic(err)
	}
	return Options{SampleRate: 48000, BPM: 120, Seed: 42, Engine: wasm, Version: version,
		Fixed: func(code string) bool { return strings.Contains(code, "// glicol: fixed") }}
}

func start(t *testing.T) *VM {
	t.Helper()
	v, err := New(context.Background(), options("0.13.4"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	return v
}

func peak(s []float32) (p float64) {
	for _, x := range s {
		p = math.Max(p, math.Abs(float64(x)))
	}
	return p
}

func TestSine(t *testing.T) {
	v := start(t)
	if err := v.Update("o: sin 440 >> mul 0.5"); err != nil {
		t.Fatal(err)
	}
	// A length that is not a whole number of blocks, read in two parts.
	out := make([]float32, 2*48000)
	if err := v.Read(out[:2*1000]); err != nil {
		t.Fatal(err)
	}
	if err := v.Read(out[2*1000:]); err != nil {
		t.Fatal(err)
	}
	if p := peak(out); math.Abs(p-0.5) > 0.01 {
		t.Fatalf("peak %v, want 0.5", p)
	}
	ups := 0
	for i := 2; i < len(out); i += 2 {
		if out[i-2] < 0 && out[i] >= 0 {
			ups++
		}
	}
	if ups < 439 || ups > 441 {
		t.Fatalf("%d cycles in a second, want 440", ups)
	}
	for i := 0; i < len(out); i += 2 {
		if out[i] != out[i+1] {
			t.Fatalf("left and right differ at frame %d", i/2)
		}
	}
}

func TestSeqPlaysEveryStep(t *testing.T) {
	v := start(t)
	if err := v.Update("o: seq 60 72 60 67"); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*96000) // one bar at 120 BPM
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	var hits []int
	for i := 0; i < len(out); i += 2 {
		if out[i] != 0 {
			hits = append(hits, i/2)
		}
	}
	if len(hits) != 4 {
		t.Fatalf("triggers at %v, want four", hits)
	}
	for k, at := range hits {
		if d := at - k*24000; d < -1 || d > 1 {
			t.Fatalf("step %d at frame %d, want %d", k, at, k*24000)
		}
	}
}

func TestBadCodeIsRefusedAndTheMusicCarriesOn(t *testing.T) {
	v := start(t)
	if err := v.Update("o: sin 220 >> mul 0.25"); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*4800)
	v.Read(out)
	err := v.Update("o: sin 220 >> mul 0.25\nb: sin 110 >> nosuchnode 3")
	var ge *Error
	if !errors.As(err, &ge) || ge.Line != 2 || ge.Col < 2 || ge.Text == "" {
		t.Fatalf("got %#v", err)
	}
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	if p := peak(out); math.Abs(p-0.25) > 0.01 {
		t.Fatalf("peak %v after a refused change, want 0.25", p)
	}
}

func TestSamples(t *testing.T) {
	v := start(t)
	err := v.Update(`o: seq 60 >> sp \click`)
	var ge *Error
	if !errors.As(err, &ge) || ge.Line != 0 {
		t.Fatalf("a missing sample: got %#v", err)
	}
	click := make([]float32, 64)
	for i := range click {
		click[i] = 0.5
	}
	if err := v.AddSample("click", click, nil, 48000); err != nil {
		t.Fatal(err)
	}
	if err := v.Update(`o: seq 60 >> sp \click`); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*512)
	v.Read(out)
	if peak(out) < 0.1 {
		t.Fatalf("the sample made no sound: peak %v", peak(out))
	}
}

func TestTempo(t *testing.T) {
	v := start(t)
	if err := v.SetBPM(240); err != nil {
		t.Fatal(err)
	}
	if err := v.Update("o: seq 60 60"); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*48000) // one bar at 240 BPM
	v.Read(out)
	var hits []int
	for i := 0; i < len(out); i += 2 {
		if out[i] != 0 {
			hits = append(hits, i/2)
		}
	}
	if len(hits) != 2 || hits[1] < 23999 || hits[1] > 24001 {
		t.Fatalf("triggers at %v, want 0 and 24000", hits)
	}
}

func TestSameSeedSameSound(t *testing.T) {
	render := func() []float32 {
		v := start(t)
		if err := v.Update("o: noiz 42 >> mul 0.1"); err != nil {
			t.Fatal(err)
		}
		out := make([]float32, 2*2048)
		v.Read(out)
		return out
	}
	a, b := render(), render()
	if peak(a) == 0 {
		t.Fatal("no noise")
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("differs at %d", i)
		}
	}
}

func TestNotANumberIsSilence(t *testing.T) {
	v := start(t)
	// Note 6060 is far beyond hearing; Glicol's hi-hat answers with
	// infinities.
	if err := v.Update("o: seq 6060 >> hh 0.03"); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*4800)
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	for i, x := range out {
		if x != x || math.IsInf(float64(x), 0) {
			t.Fatalf("sample %d is %v", i, x)
		}
	}
	if v.NotNumbers() == 0 {
		t.Skip("this Glicol gave numbers for note 6060")
	}
}

func TestChainsAddUpToTheMix(t *testing.T) {
	code := "lead: sin 440 >> mul 0.2\nbass: saw 55 >> lpf 300.0 1.0 >> mul 0.3\n~lfo: sin 2 >> mul 0.5 >> add 0.5\ndrums: seq 60 60 >> bd 0.2 >> mul ~lfo"
	a, b := start(t), start(t)
	for _, v := range []*VM{a, b} {
		if err := v.Update(code); err != nil {
			t.Fatal(err)
		}
	}
	mix := make([]float32, 2*1000)
	for round := 0; round < 5; round++ { // 1000 frames is not a whole number of blocks
		if err := a.Read(mix); err != nil {
			t.Fatal(err)
		}
		names, bufs, err := b.Chains(1000)
		if err != nil {
			t.Fatal(err)
		}
		if len(names) != 3 || names[0] != "bass" || names[1] != "drums" || names[2] != "lead" {
			t.Fatalf("chains %v", names)
		}
		for i := range mix {
			sum := bufs[0][i] + bufs[1][i] + bufs[2][i]
			if d := sum - mix[i]; d > 1e-5 || d < -1e-5 {
				t.Fatalf("round %d sample %d: chains %v, mix %v", round, i, sum, mix[i])
			}
		}
	}
}

func TestWaitForBarAndClear(t *testing.T) {
	v := start(t)
	if err := v.WaitForBar(true); err != nil {
		t.Fatal(err)
	}
	if err := v.Update("a: sin 220 >> mul 0.1"); err != nil {
		t.Fatal(err)
	}
	names, _, _ := v.Chains(4800)
	if len(names) != 1 || v.Taken() != 0 {
		t.Fatalf("first code: chains %v, taken %d", names, v.Taken())
	}
	if err := v.Update("a: sin 220 >> mul 0.1\nb: sin 330 >> mul 0.1"); err != nil {
		t.Fatal(err)
	}
	// Half a bar on: not yet. Past the bar line (96000 frames): there.
	names, _, _ = v.Chains(48000)
	if len(names) != 1 || v.Taken() != 0 {
		t.Fatalf("before the bar: chains %v, taken %d", names, v.Taken())
	}
	names, bufs, _ := v.Chains(48000)
	if len(names) != 2 || v.Taken() != 1 {
		t.Fatalf("after the bar: chains %v, taken %d", names, v.Taken())
	}
	// b begins on the block that reaches the bar line: silent before it.
	first := -1
	for i := 0; i < len(bufs[1]); i += 2 {
		if bufs[1][i] != 0 {
			first = i / 2
			break
		}
	}
	if want := 96000 - 4800 - 48000; first < want-2*v.Block() || first > want+1 {
		t.Fatalf("b begins at frame %d of the call, want about %d", first, want)
	}
	if err := v.Clear(); err != nil {
		t.Fatal(err)
	}
	if names, _, _ := v.Chains(480); len(names) != 0 {
		t.Fatalf("after Clear: %v", names)
	}
}

// A crash in Glicol (a panic, a WebAssembly trap) comes back as an error,
// and does not take the program down. No code is known to crash the Glicol
// kept here, so the engine has gl_fail, which does it on purpose.
func TestACrashIsAnError(t *testing.T) {
	v := start(t)
	_, err := v.mod.ExportedFunction("gl_fail").Call(v.ctx)
	if err == nil {
		t.Fatal("gl_fail did not fail")
	}
	if !strings.Contains(err.Error(), "unreachable") {
		t.Fatalf("not a crash: %v", err)
	}
}

// Code that crashed Glicol 0.13.4 is refused, each with its reason and its
// line, and what plays carries on.
func TestWhatCrashedIsRefused(t *testing.T) {
	v := start(t)
	if err := v.Update("o: sin 440 >> mul 0.5"); err != nil {
		t.Fatal(err)
	}
	for code, why := range map[string]string{
		"o: sin 440\n  >> expr `q * 2`":        "expr: ",
		"o: psynth `0.0 60, x`":                "psynth: ",
		"o: meta `output[999] = 1.0; output`":  "meta: its script cannot run",
		"o: sin 440 >> sendpass ~b\n~b: sin 2": "sendpass: no release of Glicol has made it",
		"o: saw 110 >> lpf \"300@0\" 1.0":      "lpf: a pattern says how many bars",
		"o: sin ~f\n~f: sig \"220@0\"(0)":      "sig: a pattern lasts some part of a bar",
	} {
		err := v.Update(code)
		var refused *Error
		if !errors.As(err, &refused) || !strings.Contains(refused.Text, why) || refused.Line == 0 {
			t.Errorf("%q: %v", code, err)
		}
	}
	buf := make([]float32, 960)
	if err := v.Read(buf); err != nil {
		t.Fatal(err)
	}
	if p := peak(buf); p < 0.45 || p > 0.55 {
		t.Errorf("what played does not carry on: peak %v", p)
	}
}

// "// glicol: fixed" has hpf filter as Glicol fixed it; without, as every
// release does, where the bass comes through louder than it went in.
func TestFixedFilters(t *testing.T) {
	level := func(code string) float64 {
		v := start(t)
		if err := v.Update(code); err != nil {
			t.Fatal(err)
		}
		buf := make([]float32, 2*48000)
		if err := v.Read(buf); err != nil {
			t.Fatal(err)
		}
		var sum float64
		for _, x := range buf[len(buf)/2:] {
			sum += float64(x) * float64(x)
		}
		return math.Sqrt(sum / float64(len(buf)/2))
	}
	const code = "o: sin 50 >> mul 0.1 >> hpf 2000.0 1.0"
	if l := level(code); l < 0.07 {
		t.Errorf("as released, 50 Hz through hpf 2000 is %v: it was louder than it went in", l)
	}
	if l := level("// glicol: fixed\n" + code); l > 0.001 {
		t.Errorf("fixed, 50 Hz through hpf 2000 is %v", l)
	}
}

func TestAStereoSampleKeepsItsChannels(t *testing.T) {
	v := start(t)
	left, right := make([]float32, 4800), make([]float32, 4800)
	for i := range left {
		left[i], right[i] = 0.5, -0.25
	}
	if err := v.AddSample("lr", left, right, 48000); err != nil {
		t.Fatal(err)
	}
	if err := v.Update(`o: seq 60 >> sp \lr`); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*2400)
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	// well inside the sample: left near 0.5, right near -0.25
	l, r := out[2*1200], out[2*1200+1]
	if math.Abs(float64(l)-0.5) > 0.02 || math.Abs(float64(r)+0.25) > 0.02 {
		t.Fatalf("left %v, right %v", l, r)
	}
}

// Each note a seq plays comes out with the chain it is heard in, the frame
// it starts on, its pitch and what plays it, however the frames are asked
// for.
func TestNotes(t *testing.T) {
	v := start(t)
	code := "~mel: seq 60 _ 67 _ >> sawsynth 0.01 0.2\nlead: mix ~mel >> mul 0.5\n" +
		"drums: seq 60 _60 _ _ >> sp \\808bd\n~bd: seq 60 >> bd 0.2\nkick: ~bd >> mul 0.5"
	click := make([]float32, 256)
	click[0] = 1
	if err := v.AddSample("808bd", click, click, 48000); err != nil {
		t.Fatal(err)
	}
	if err := v.Update(code); err != nil {
		t.Fatal(err)
	}
	type got struct {
		chain string
		at    int
		note  float64
		voice string
	}
	var all []got
	for at := 0; at < 96000; at += 700 { // one bar at 120 bpm, in pieces that are not blocks
		if _, _, err := v.Chains(700); err != nil {
			t.Fatal(err)
		}
		for _, n := range v.Notes() {
			if at+n.Frame >= 96000 {
				continue // the next bar
			}
			all = append(all, got{n.Chain, at + n.Frame, math.Round(n.Note*100) / 100, n.Voice})
			if n.Voice == "sawsynth" && math.Abs(n.Length-0.21) > 1e-6 {
				t.Errorf("a sawsynth 0.01 0.2 note lasts %v s", n.Length)
			}
		}
	}
	want := []got{
		{"drums", 0, 60, "sp:808bd"}, {"kick", 0, 60, "bd"}, {"lead", 0, 60, "sawsynth"},
		{"drums", 36000, 60, "sp:808bd"},
		{"lead", 48000, 67, "sawsynth"},
	}
	if len(all) != len(want) {
		t.Fatalf("got %v\nwant %v", all, want)
	}
	for i := range want {
		if all[i] != want[i] {
			t.Errorf("note %d: got %v, want %v", i, all[i], want[i])
		}
	}
}

// ~input plays what SetInput gives, and Send sets a number as it plays.
func TestInputAndSend(t *testing.T) {
	v := start(t)
	v.SetInput(func(dst []float32) {
		for i := range dst {
			dst[i] = 0.4
		}
	})
	if err := v.Update("o: ~input >> mul ~g\n~g: sig 0.5"); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*4800)
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	if x := out[len(out)-1]; math.Abs(float64(x)-0.2) > 1e-4 {
		t.Fatalf("~input at 0.4 times 0.5 gives %v", x)
	}
	if err := v.Send("~g", 0, 0, 0.25); err != nil {
		t.Fatal(err)
	}
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	if x := out[len(out)-1]; math.Abs(float64(x)-0.1) > 1e-4 {
		t.Fatalf("after Send ~g 0.25: %v", x)
	}
	if err := v.Send("~nope", 0, 0, 1); err == nil || !strings.Contains(err.Error(), "no chain called ~nope") {
		t.Errorf("a chain that is not there: %v", err)
	}
	v.SetInput(nil)
	v.Read(out)
	if x := out[len(out)-1]; x != 0 {
		t.Errorf("with no input, ~input is silent: %v", x)
	}
}

func TestPortablePan(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"o: sin 440 >> mul 0.1", "o: sin 440 >> mul 0.1"},
		{"o: sin 440 >> pan ~p\n~p: sig 0.5", "o: sin 440 >> pan ~p\n~p: sig 0.5"},
		{"o: sin 440 >> pan 0.25 >> mul 0.1", "o: sin 440 >> pan ~zpan1 >> mul 0.1\n~zpan1: sig 0.25\n"},
		// each pan has its own chain, so each can be moved on its own
		{"o: sin 440 >> pan 0.25\nq: saw 55 >> pan 0.25\nr: tri 55 >> pan -1.0\n",
			"o: sin 440 >> pan ~zpan1\nq: saw 55 >> pan ~zpan2\nr: tri 55 >> pan ~zpan3\n~zpan1: sig 0.25\n~zpan2: sig 0.25\n~zpan3: sig -1.0\n"},
		{"// pan 0.5 is the middle\no: sin 440", "// pan 0.5 is the middle\no: sin 440"},
		{"o: sin 440 >> pan 1 // right", "o: sin 440 >> pan ~zpan1 // right\n~zpan1: sig 1\n"},
		{"o: sin 440 >> mul 0.1 >> pan ~zpan1\n~zpan1: sig 0.5\np: sin 2 >> pan 0.5", "o: sin 440 >> mul 0.1 >> pan ~zpan1\n~zpan1: sig 0.5\np: sin 2 >> pan ~zpan1x1\n~zpan1x1: sig 0.5\n"},
		{"o: sin 440 >> mul ~pan 0.5\n~pan: sig 0.5", "o: sin 440 >> mul ~pan 0.5\n~pan: sig 0.5"},
		{"o: sin 440 >> pan 1e3", "o: sin 440 >> pan 1e3"},
		{"o: sin 440 >> pan 0.5>> mul 0.1", "o: sin 440 >> pan ~zpan1>> mul 0.1\n~zpan1: sig 0.5\n"},
		// between backticks is a script, not Glicol: left as it is, on one
		// line or several, and so is a // inside it
		{"o: meta `pan 0.5 // x` >> pan 0.5", "o: meta `pan 0.5 // x` >> pan ~zpan1\n~zpan1: sig 0.5\n"},
		{"o: meta `\n  pan 0.5\n` >> pan 0.5", "o: meta `\n  pan 0.5\n` >> pan ~zpan1\n~zpan1: sig 0.5\n"},
	} {
		if got, _ := portable(c.in); got != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

// Each rewritten pan says where its number is now: its chain and node.
func TestPortableSaysWhereThePanWent(t *testing.T) {
	_, moved := portable("a: sin 440 >> mul 0.1 >> pan 0.5\n~b: saw 55\n  >> lpf 800.0 1.0 >> pan -0.5\n")
	want := map[panAt]string{{"a", 2}: "~zpan1", {"~b", 2}: "~zpan2"}
	if len(moved) != len(want) {
		t.Fatalf("%v", moved)
	}
	for k, v := range want {
		if moved[k] != v {
			t.Errorf("%v: %q, want %q (all: %v)", k, moved[k], v, moved)
		}
	}
}

// A message for a rewritten pan's number (OSC /glicol/o/1/0, a MIDI knob)
// moves it, as it would a pan with a chain.
func TestASendMovesARewrittenPan(t *testing.T) {
	v := start(t)
	if err := v.Update("o: sin 440 >> pan 0.5 >> mul 0.5"); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*4800)
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	if err := v.Send("o", 1, 0, -1.0); err != nil {
		t.Fatal(err)
	}
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	var l, r float64
	for i := 2 * 2400; i < len(out); i += 2 { // the second half: the move has been heard
		l, r = math.Max(l, math.Abs(float64(out[i]))), math.Max(r, math.Abs(float64(out[i+1])))
	}
	if l < 0.3 || r > 0.01 {
		t.Fatalf("after pan -1: left %v, right %v; want it all on the left", l, r)
	}
}

// pan with a number plays (it is given to Glicol as a chain).
func TestPanWithANumberPlays(t *testing.T) {
	v := start(t)
	if err := v.Update("o: sin 440 >> pan 0.5 >> mul 0.5"); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*4800)
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	if p := peak(out); p < 0.1 {
		t.Fatalf("peak %v: silent", p)
	}
}

// glicol.org's Glicol (0.13.4) scales both sides by an envelope; 0.13.5,
// which this program ran before, left the right side silent.
func TestAnEnvelopePlaysOnBothSides(t *testing.T) {
	v := start(t)
	if err := v.Update("o: noiz 42 >> mul ~e\n~e: imp 4.0 >> envperc 0.001 0.1"); err != nil {
		t.Fatal(err)
	}
	out := make([]float32, 2*24000)
	if err := v.Read(out); err != nil {
		t.Fatal(err)
	}
	var l, r float64
	for i := 0; i < len(out); i += 2 {
		l += float64(out[i] * out[i])
		r += float64(out[i+1] * out[i+1])
	}
	if l == 0 || r < 0.99*l || r > 1.01*l {
		t.Fatalf("left %v, right %v: want the same on both sides", l, r)
	}
}

// Each Glicol a set can ask for is the Glicol it says: a
// sound scaled by an envelope plays on both sides in 0.13.4 and on the
// left alone in 0.13.5.
func TestEveryVersionIsItsOwnGlicol(t *testing.T) {
	for _, ver := range []string{"0.13.4", "0.13.5"} {
		vm, err := New(context.Background(), options(ver))
		if err != nil {
			t.Fatalf("Glicol %s: %v", ver, err)
		}
		if vm.Version() != ver {
			t.Errorf("Glicol %s says it is %s", ver, vm.Version())
		}
		if err := vm.Update("o: sin 440 >> mul ~e >> pan 0.5\n~e: imp 4 >> envperc 0.01 0.2\np: sin 220 >> pan 0.5 >> mul 0.0"); err != nil {
			t.Fatalf("Glicol %s: %v", ver, err)
		}
		if err := vm.Update("o: sin 440 >> mul ~e\n~e: imp 4 >> envperc 0.01 0.2"); err != nil {
			t.Fatalf("Glicol %s: %v", ver, err)
		}
		out := make([]float32, 2*24000)
		if err := vm.Read(out); err != nil {
			t.Fatalf("Glicol %s: %v", ver, err)
		}
		var l, r float32
		for i := 0; i < len(out); i += 2 {
			l, r = max(l, abs32(out[i])), max(r, abs32(out[i+1]))
		}
		if l < 0.5 || (ver == "0.13.4") != (r > 0.5) || (ver == "0.13.5") != (r == 0) {
			t.Errorf("Glicol %s: left %v, right %v", ver, l, r)
		}
		vm.Close()
	}
	wrong := options("0.13.5")
	wrong.Version = "0.14.0"
	if _, err := New(context.Background(), wrong); err == nil || !strings.Contains(err.Error(), "the engine for Glicol 0.14.0 says it is") {
		t.Errorf("a Glicol that is not carried: %v", err)
	}
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}
