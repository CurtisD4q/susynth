package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/min-media/flac"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/export"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/loudness"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// Alt+X asks for a file and for how long, and writes the song's sound to
// it in the format the file's name ends with, at the mix as it is now.
func TestAltXExportsTheSound(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	a := stateApp(t)
	t.Setenv("SUSYNTH_CACHE", engineCache) // the second Glicol is the first's, compiled once
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.ed = newEditor("// bpm 120\ntone: sin 440 >> mul 0.4\n")
	a.lineSnap = a.ed.Lines()
	a.setName = "song"
	a.laterMsgs = make(chan laterMsg, 8)
	a.eng.SetMixer(engine.MixerSet{"volume": 0.5})
	altX := key{kind: kRune, r: 'X', alt: true}

	a.handleKey(altX)
	if a.prompt == nil || a.prompt.kind != "sound" || !strings.HasSuffix(string(a.prompt.buf), "song.flac") {
		t.Fatalf("no question, or no name offered: %+v", a.prompt)
	}
	out := filepath.Join(t.TempDir(), "new folder", "take.flac")
	a.prompt.buf = []rune(out)
	a.handleKey(key{kind: kEnter})
	if a.prompt == nil || a.prompt.kind != "soundsecs" || string(a.prompt.buf) != "30" {
		t.Fatalf("no question of how long: %+v %q", a.prompt, lastSaid(a))
	}
	a.prompt.buf = []rune("2")
	a.handleKey(key{kind: kEnter})
	if !said(a, "exporting 2 seconds of sound as FLAC") {
		t.Fatalf("it says %q", lastSaid(a))
	}
	select {
	case m := <-a.laterMsgs:
		if m.isErr || !strings.Contains(m.text, "sound → ") || !strings.Contains(m.text, "(FLAC, 2s, 120 bpm, ") ||
			!strings.Contains(m.text, "LUFS, true peak") || !strings.Contains(m.text, "// master -14 lufs in the set masters it") {
			t.Fatalf("when done it says %q", m.text)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the export did not end")
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	st, err := flac.Decode(b)
	if err != nil || len(st.Samples[0]) != 2*engine.SampleRate || st.Bits != 24 {
		t.Fatalf("the file: %v", err)
	}
	peak := 0.0
	for _, v := range st.Samples[0][engine.SampleRate:] {
		peak = max(peak, math.Abs(float64(v))/(1<<23))
	}
	if math.Abs(peak-0.2) > 0.01 {
		t.Errorf("the sound peaks at %.3f, want 0.2: the tone at 0.4 with the master at half", peak)
	}

	// a set that says how loud it is to be is brought there
	a.ed.SetText("// bpm 120\n// master -20 lufs peak -3\ntone: sin 440 >> mul 0.4\n")
	a.handleKey(altX)
	a.prompt.buf = []rune(out)
	a.handleKey(key{kind: kEnter})
	a.prompt.buf = []rune("3")
	a.handleKey(key{kind: kEnter})
	select {
	case m := <-a.laterMsgs:
		if m.isErr || !strings.Contains(m.text, "-20.0 LUFS, true peak") || !strings.Contains(m.text, "mastered: turned ") {
			t.Fatalf("mastered, it says %q", m.text)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the mastered export did not end")
	}
	b, _ = os.ReadFile(out)
	if st, err = flac.Decode(b); err != nil || len(st.Samples[0]) != 3*engine.SampleRate {
		t.Fatalf("the mastered file: %v", err)
	}
	meter := loudness.New(true)
	for i := range st.Samples[0] {
		meter.Write([]float32{float32(st.Samples[0][i]) / (1 << 23), float32(st.Samples[1][i]) / (1 << 23)})
	}
	if got := meter.Integrated(); math.Abs(got+20) > 0.2 {
		t.Errorf("the mastered file is at %.2f LUFS, asked for -20", got)
	}

	// what cannot be exported says why, and asks no more
	for typed, why := range map[string]string{
		filepath.Join(t.TempDir(), "x.ogg"): "not .ogg",
		filepath.Join(t.TempDir(), "x"):     "has no ending",
		t.TempDir():                         "is a folder",
	} {
		a.handleKey(altX)
		a.prompt.buf = []rune(typed)
		a.handleKey(key{kind: kEnter})
		if a.prompt != nil || !said(a, why) {
			t.Errorf("%s: %q", typed, lastSaid(a))
		}
	}
	for _, secs := range []string{"0", "4000", "long"} {
		a.handleKey(altX)
		a.prompt.buf = []rune(out)
		a.handleKey(key{kind: kEnter})
		a.prompt.buf = []rune(secs)
		a.handleKey(key{kind: kEnter})
		if lastSaid(a) != "seconds must be a number from 1 to 3600" {
			t.Errorf("%s seconds: %q", secs, lastSaid(a))
		}
	}
	// code Glicol refuses is not exported
	a.ed.SetText("tone: sawsinth 440\n")
	a.handleKey(altX)
	a.prompt.buf = []rune(out)
	a.handleKey(key{kind: kEnter})
	a.handleKey(key{kind: kEnter})
	if !said(a, "cannot export: Glicol refuses the code") || len(a.errs) == 0 {
		t.Errorf("refused code: %q", lastSaid(a))
	}
}

// A set that names a sample there is none of is exported all the same, its
// sound and its notes, and what it lacks is said.
func TestASetWithoutASampleIsExported(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	a := stateApp(t)
	t.Setenv("SUSYNTH_CACHE", engineCache)
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.ed = newEditor("tone: seq 60 67 >> sawsynth 0.01 0.1 >> mul 0.4\ngone: seq 60 >> sp \\no_such_thing\nmore: seq 60 60 >> sp \\no_such_thing\n")
	a.lineSnap = a.ed.Lines()
	a.laterMsgs = make(chan laterMsg, 8)
	a.exportFile = filepath.Join(t.TempDir(), "take.wav")
	for what, export := range map[string]func(){"sound → ": func() { a.exportSound("1") }, "MIDI → ": func() { a.exportMIDI(1) }} {
		export()
		select {
		case m := <-a.laterMsgs:
			if !strings.Contains(m.text, what) || !strings.HasSuffix(m.text, ` · without \no_such_thing: there is no sample of that name here`) {
				t.Errorf("%s: %q", what, m.text)
			}
		case <-time.After(60 * time.Second):
			t.Fatalf("%s: %q", what, lastSaid(a))
		}
	}
	if st, err := os.Stat(a.exportFile); err != nil || st.Size() < 100000 {
		t.Errorf("the file: %v", err)
	}
}

// A set that names no tempo is exported at the one it is heard at, its sound and
// its notes: where a section with a tempo of its own plays, at the one it goes back to.
func TestAnExportIsAtTheTempoThatIsHeard(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	a := stateApp(t)
	t.Setenv("SUSYNTH_CACHE", engineCache)
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.laterMsgs = make(chan laterMsg, 8)
	a.exportFile = filepath.Join(t.TempDir(), "take.wav")
	const chain = "tone: seq 60 67 >> sawsynth 0.01 0.1 >> mul 0.4\n"
	a.seq.Run("// bpm 180\n"+chain, 1)
	for _, set := range []string{chain, "// section a 4 bars: tone\n// section b 4 bars: tone\n// a tempo 90\n" + chain} {
		a.seq.Stop(false)
		a.seq.Run(set, 1)
		a.eng.Render(4800)
		a.ed = newEditor(set)
		a.lineSnap = a.ed.Lines()
		if strings.Contains(set, "section") {
			if got := a.eng.BPM(); got != 90 {
				t.Fatalf("the section plays at %g", got)
			}
			if got := a.exportSeconds(); got != 20 { // 4 bars at 90, 4 at 180, and 4 seconds
				t.Errorf("%d seconds are offered", got)
			}
		}
		for what, export := range map[string]func(){"sound": func() { a.exportSound("20") }, "MIDI": func() { a.exportMIDI(20) }} {
			export()
			select {
			case m := <-a.laterMsgs:
				if m.isErr || !strings.Contains(m.text, "180 bpm") {
					t.Errorf("%s of\n%s: %q", what, set, m.text)
				}
			case <-time.After(60 * time.Second):
				t.Fatalf("%s: %q", what, lastSaid(a))
			}
		}
	}
}

// A song of sections that ends is offered at its own length.
func TestASongIsOfferedAtItsLength(t *testing.T) {
	a := testApp()
	for text, want := range map[string]int{
		"a: sin 440": 30,
		"// bpm 120\n// section a 2 bars: x\n// section b 3 bars: x\nx: sin 440":                                        14,
		"// bpm 120\n// section a 2 bars: x\n// song repeat\nx: sin 440":                                                30,
		"// section a 4 bars: x\nx: sin 440":                                                                            12,
		"// bpm 20\n// section a 999 bars: x\nx: sin 440":                                                               3600,
		"##setBPM(240)#\n##return [1, 2, 3].map(i => \"// section s\" + i + \" 4 bars: x\").join(\"\\n\")#\nx: sin 440": 16,
	} {
		a.ed.SetText(text)
		a.eng.SetBPM(120)
		if got := a.exportSeconds(); got != want {
			t.Errorf("%q: %d seconds, want %d", text, got, want)
		}
	}
}

// The Recordings page lists what was exported beside what was recorded,
// each at its own length: a 24-bit WAV was once shown half as long again.
func TestRecordingsAreListedAtTheirLength(t *testing.T) {
	stateApp(t)
	dir := paths.RecordingsDir()
	os.MkdirAll(dir, 0o755)
	for _, name := range []string{"a.wav", "b.flac"} {
		w, err := export.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		w.Write(make([]float32, 2*3*engine.SampleRate))
		w.Close()
	}
	os.WriteFile(filepath.Join(dir, "c.mp3"), []byte("ID3"), 0o644)
	os.WriteFile(filepath.Join(dir, "d.txt"), []byte("notes"), 0o644)
	a := testApp()
	a.refreshRecs()
	got := map[string]time.Duration{}
	for _, r := range a.ps.recs {
		got[r.name] = r.dur
	}
	if len(got) != 3 || got["a.wav"] != 3*time.Second || got["b.flac"] != 3*time.Second || got["c.mp3"] != 0 {
		t.Errorf("listed: %v", got)
	}
}
