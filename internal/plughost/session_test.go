package plughost

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/internal/plugin/clap"
	"github.com/CurtisD4q/susynth/internal/plugin/vst3"
	"github.com/CurtisD4q/susynth/internal/words"
	"github.com/CurtisD4q/susynth/kit/lang"
)

func testSession(t *testing.T, cfg SessionConfig) (*Session, func() []string) {
	t.Helper()
	synth := buildTestSynth(t)
	exe, _ := os.Executable()
	var mu sync.Mutex
	var said []string
	cfg.Path = exe
	cfg.Env = []string{"PLUGHOST_TEST=1", "SUSYNTH_PLUGIN_PATH_ONLY=1", "CLAP_PATH=" + filepath.Dir(synth), "HOME=" + t.TempDir()}
	cfg.Rate, cfg.MaxFrames = 48000, 480
	cfg.Log = func(text string, warn bool) {
		mu.Lock()
		said = append(said, text)
		mu.Unlock()
	}
	s := NewSession(cfg)
	t.Cleanup(s.Close)
	return s, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), said...)
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited too long for %s", what)
}

// isBack waits for a plug-in that is to crash, or just has, to be back. Its
// helper runs again a moment before the crash is dealt with, and it looks
// ready then: a note given in that moment is lost, as one from before the
// crash is.
func isBack(t *testing.T, s *Session, name string) {
	t.Helper()
	p := s.plug(name)
	waitFor(t, "the plug-in to come back", func() bool { return p.crashes.Load() > 0 && s.Status(name) == plugin.Ready })
}

func peakOf(buf []float32) (p float64) {
	for _, v := range buf {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return p
}

// A plug-in plays through a Session with each event on its own frame, over
// shared memory and over text lines alike.
func TestSessionPlaysOnTheFrame(t *testing.T) {
	for _, noShm := range []bool{false, true} {
		s, _ := testSession(t, SessionConfig{Wait: true, NoShm: noShm})
		s.Want("test synth")
		if st := s.Status("Test Synth"); st != plugin.Ready {
			t.Fatalf("status %v: %v", st, s.Err("test synth"))
		}
		if (s.plug("test synth").mem != nil) == noShm {
			t.Fatalf("shared memory in use: %v, NoShm %v", !noShm, noShm)
		}
		s.Set("test synth", "gain", 0.8, 0)
		s.Note("test synth", true, 69, 1, 100)
		s.Tick(480)
		out := s.Out("test synth")
		if len(out) != 960 {
			t.Fatalf("%d samples", len(out))
		}
		if p := peakOf(out[:200]); p != 0 {
			t.Errorf("sound before the note's frame: %v", p)
		}
		if out[2*101] == 0 {
			t.Error("no sound right after the note's frame")
		}
		if p := peakOf(out); p < 0.75 || p > 0.81 {
			t.Errorf("peak %v, want the gain 0.8", p)
		}
		s.Note("test synth", false, 69, 0, 0)
		s.Tick(480)
		s.Tick(480)
		if p := peakOf(s.Out("test synth")); p != 0 {
			t.Errorf("sound after the note ended: %v", p)
		}
		s.Close()
	}
}

// A plug-in that crashes mid-set is started again with the parameters the
// set had given it; in between it is Pending, never Failed.
func TestSessionComesBackAfterACrash(t *testing.T) {
	s, said := testSession(t, SessionConfig{})
	s.Want("Test Synth")
	waitFor(t, "the plug-in to load", func() bool { return s.Status("test synth") == plugin.Ready })
	s.Set("test synth", "Gain", 0.25, 0)
	s.Tick(480)
	p := s.plug("test synth")
	p.lock <- struct{}{}
	p.h.Send("crash")
	<-p.lock
	waitFor(t, "the crash to be noticed", func() bool { return s.Status("test synth") != plugin.Ready })
	s.Tick(480) // a block while it is away: silent, and nothing hangs
	if s.Out("test synth") != nil {
		t.Error("a plug-in that is away should give no sound")
	}
	if s.Status("test synth") == plugin.Failed {
		t.Fatal("a crash is not a failure")
	}
	isBack(t, s, "test synth")
	s.Note("test synth", true, 60, 1, 0)
	// blocks until its sound is back (a slow machine takes a few), then
	// its level: the gain the set gave it, put back
	var peak float64
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
		s.Tick(480)
		time.Sleep(20 * time.Millisecond)
		if peak = math.Max(peak, peakOf(s.Out("test synth"))); peak > 0 {
			s.Tick(480)
			time.Sleep(20 * time.Millisecond)
			peak = math.Max(peak, peakOf(s.Out("test synth")))
			break
		}
	}
	if peak < 0.22 || peak > 0.27 {
		t.Errorf("peak %v after the restart, want the gain 0.25 put back", peak)
	}
	waitFor(t, "the crash to be reported", func() bool { return strings.Contains(strings.Join(said(), "\n"), "crashed; it has been started again") })
}

func TestSessionFailsSoftly(t *testing.T) {
	s, said := testSession(t, SessionConfig{Wait: true})
	s.Want("No Such Synth")
	if s.Status("no such synth") != plugin.Failed {
		t.Fatal("a plug-in that is not installed should be Failed")
	}
	if !strings.Contains(strings.Join(said(), "\n"), `plug-in "No Such Synth": no instrument plug-in here has that name`) {
		t.Errorf("said %q", said())
	}
	if s.Status("never asked for") != plugin.Failed {
		t.Error("a plug-in nobody wanted is Failed")
	}
	s.Note("no such synth", true, 60, 1, 0) // nothing to do, and no panic
	s.Tick(480)
	s.Want("test")
	if s.Status("test") != plugin.Ready {
		t.Fatalf("part of a name should find the one plug-in it fits: %v", s.Err("test"))
	}
	s.Set("test", "cutoff", 1, 0)
	s.Set("test", "gai", 1, 0)
	all := strings.Join(said(), "\n")
	if !strings.Contains(all, `has no control named "cutoff"; susynth plugins`) || !strings.Contains(all, `did you mean "Gain"?`) {
		t.Errorf("said %q", said())
	}
	if ps := s.Params("test"); len(ps) != 2 || ps[0].Name != "Gain" || ps[1].Group != "Out/Shape" || ps[1].Flags != plugin.FlagStepped {
		t.Errorf("params %v", ps)
	}
	// what it says of itself, and its words for a value, come when asked for
	var d plugin.Desc
	for ok, until := false, time.Now().Add(5*time.Second); !ok && time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		d, ok = s.Describe("test")
	}
	if sh := d.Shapes[8]; sh.Kind != plugin.Options || len(sh.Options) != 3 || sh.Options[1].Label != "Hard" {
		t.Errorf("describe: %+v", d)
	}
	var word string
	for ok, until := false, time.Now().Add(5*time.Second); !ok && time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		word, ok = s.Text("test", 8, 2)
	}
	if word != "Off" {
		t.Errorf("the words for Mode 2: %q", word)
	}
	var now map[uint32]float64
	for until := time.Now().Add(5 * time.Second); now == nil && time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		now = s.Now("test")
	}
	if _, ok := now[7]; !ok || len(now) != 2 {
		t.Errorf("every control's value now: %v", now)
	}
	if v, ok := s.ValueOf("test", 8, "Hard"); !ok || v != 1 {
		t.Errorf("the value it shows as Hard: %v %v", v, ok)
	}
	if _, ok := s.ValueOf("test", 8, "Loud"); ok {
		t.Error("Loud is no value of Mode")
	}
	if _, ok := s.Text("test", 7, 0.5); ok {
		t.Error("Gain has no words, however often it is asked")
	}
}

// A plug-in that prints to standard output, in the middle of a line, does
// not break the helper's conversation with susynth: it loads and plays.
func TestAChattyPluginDoesNoHarm(t *testing.T) {
	synth := buildTestSynth(t)
	exe, _ := os.Executable()
	s := NewSession(SessionConfig{Path: exe, Rate: 48000, MaxFrames: 480, Wait: true,
		Env: []string{"PLUGHOST_TEST=1", "SUSYNTH_PLUGIN_PATH_ONLY=1", "TESTSYNTH_CHATTY=1", "CLAP_PATH=" + filepath.Dir(synth), "HOME=" + t.TempDir()}})
	defer s.Close()
	s.Want("test synth")
	if s.Status("test synth") != plugin.Ready {
		t.Fatalf("it should load all the same: %v", s.Err("test synth"))
	}
	s.Note("test synth", true, 69, 1, 0)
	s.Tick(480)
	if peakOf(s.Out("test synth")) == 0 {
		t.Error("it should play")
	}
}

// A control set before the plug-in has loaded (plugin_set at the top of a
// set) is made once it is ready, not lost; and several plug-ins wanted at
// once look through the folders once between them.
func TestSetBeforeReadyIsKept(t *testing.T) {
	s, _ := testSession(t, SessionConfig{})
	s.Want("Test Synth")
	s.Set("test synth", "Gain", 0.125, 0) // it cannot be ready yet
	for _, n := range []string{"nothing a", "nothing b", "nothing c"} {
		s.Want(n)
	}
	waitFor(t, "the plug-in to load", func() bool { return s.Status("test synth") == plugin.Ready })
	waitFor(t, "the others to be given up on", func() bool { return s.Status("nothing c") == plugin.Failed && s.Status("nothing a") == plugin.Failed })
	s.Note("test synth", true, 69, 1, 0)
	var peak float64
	for i := 0; i < 4; i++ {
		s.Tick(480)
		time.Sleep(15 * time.Millisecond)
		peak = math.Max(peak, peakOf(s.Out("test synth")))
	}
	if peak < 0.12 || peak > 0.13 {
		t.Errorf("peak %v, want the gain 0.125 set while it loaded", peak)
	}
	if v := s.Values("test synth"); v[7] != 0.125 {
		t.Errorf("values %v", v)
	}
	s.mu.Lock()
	scans := s.scans
	s.mu.Unlock()
	if scans > 2 {
		t.Errorf("four plug-ins wanted at once looked through the folders %d times", scans)
	}
}

// A loop that names its preset on every pass does not cost the plug-in a
// block each time.
func TestSamePresetAgainIsFree(t *testing.T) {
	s, _ := testSession(t, SessionConfig{Wait: true})
	s.Want("test synth")
	s.Preset("test synth", "/no/such.vstpreset") // refused, once, with a message
	p := s.plug("test synth")
	for i := 0; i < 50; i++ {
		s.Preset("test synth", "/no/such.vstpreset")
		select {
		case p.lock <- struct{}{}:
			<-p.lock
		default:
			t.Fatal("asking for the same preset again took the plug-in's lock")
		}
	}
}

func TestResolve(t *testing.T) {
	found := []plugin.Info{{ID: "a.b.surge", Name: "Surge XT"}, {ID: "a.b.fx", Name: "Surge XT Effects"}, {ID: "x.dexed", Name: "Dexed"}}
	for name, want := range map[string]string{"Surge XT": "a.b.surge", "surge xt": "a.b.surge", "x.dexed": "x.dexed", "dex": "x.dexed", "effects": "a.b.fx"} {
		if got, err := Resolve(found, name); err != nil || got.ID != want {
			t.Errorf("%q: %v %v, want %s", name, got.ID, err, want)
		}
	}
	both := append(found, plugin.Info{ID: "ABCD", Name: "Dexed", Format: "vst3"})
	both[2].Format = "clap"
	for name, want := range map[string]string{"Dexed": "x.dexed", "vst3:Dexed": "ABCD", "VST3: dex": "ABCD", "clap:dexed": "x.dexed"} {
		if got, err := Resolve(both, name); err != nil || got.ID != want {
			t.Errorf("%q: %v %v, want %s", name, got.ID, err, want)
		}
	}
	if _, err := Resolve(found, "surge"); err == nil || !strings.Contains(err.Error(), "Surge XT, Surge XT Effects") {
		t.Errorf("an unclear name should list what it fits: %v", err)
	}
	// for a name to play notes on, instruments come first: an effect that
	// shares part of the name does not make it unclear
	mixed := []plugin.Info{{ID: "fx", Name: "Surge XT Effects", Kind: plugin.Effect}, {ID: "syn", Name: "Surge XT", Kind: plugin.Instrument}, {ID: "rev", Name: "Hall Reverb", Kind: plugin.Effect}}
	for name, want := range map[string]string{"surge": "syn", "Surge XT Effects": "fx", "hall": "rev"} {
		if got, err := resolveKind(mixed, name, plugin.Instrument); err != nil || got.ID != want {
			t.Errorf("for an instrument, %q: %v %v, want %s", name, got.ID, err, want)
		}
	}
	if _, err := Resolve(found, "moog"); err == nil {
		t.Error("a name that fits nothing should fail")
	}
}

// One block there and back, with memory shared and without.
func BenchmarkTick(b *testing.B) {
	for _, mode := range []struct {
		name  string
		noShm bool
		slow  bool
	}{{"shm, woken", false, false}, {"shm, text answer", false, true}, {"lines", true, false}} {
		b.Run(mode.name, func(b *testing.B) {
			synth := buildTestSynth(b)
			exe, _ := os.Executable()
			s := NewSession(SessionConfig{Path: exe, Env: []string{"PLUGHOST_TEST=1", "SUSYNTH_PLUGIN_PATH_ONLY=1", "CLAP_PATH=" + filepath.Dir(synth)}, Rate: 48000, MaxFrames: 480, Wait: true, NoShm: mode.noShm, SlowAnswers: mode.slow})
			defer s.Close()
			s.Want("test synth")
			if s.Status("test synth") != plugin.Ready {
				b.Fatal(s.Err("test synth"))
			}
			s.Note("test synth", true, 60, 1, 0)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.Tick(480)
			}
		})
	}
}

// buildTestVST3 builds the VST3 test synth into a bundle under dir.
func buildTestVST3(t testing.TB, dir string) {
	t.Helper()
	if !vst3.Supported {
		t.Skip("VST3 is not supported on this system")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler to build the test plug-in")
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	so := filepath.Join(dir, "TestSynth.vst3", "Contents", arch+"-linux")
	if err := os.MkdirAll(so, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join("..", "plugin", "vst3", "testdata", "testsynth.c")
	if b, err := exec.Command(cc, "-shared", "-fPIC", "-O2", "-o", filepath.Join(so, "TestSynth.so"), src, "-lm").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
}

// A VST3 plug-in goes through the same helper and the same Session as a
// CLAP one: it is found by name, plays on the frame, takes a control by
// its name, and comes back after a crash as it was.
func TestSessionPlaysVST3(t *testing.T) {
	dir := t.TempDir()
	buildTestVST3(t, dir)
	exe, _ := os.Executable()
	s := NewSession(SessionConfig{Path: exe, Env: []string{"PLUGHOST_TEST=1", "SUSYNTH_PLUGIN_PATH_ONLY=1", "VST3_PATH=" + dir, "HOME=" + t.TempDir()}, Rate: 48000, MaxFrames: 480})
	defer s.Close()
	found, err := s.Scan()
	if err != nil || len(found) != 1 || found[0].Format != "vst3" || found[0].Name != "Test Synth 3" {
		t.Fatalf("%+v %v", found, err)
	}
	s.Want("test synth 3")
	waitFor(t, "the plug-in to load", func() bool { return s.Status("test synth 3") == plugin.Ready })
	s.Set("test synth 3", "gain", 0.25, 0)
	s.Note("test synth 3", true, 69, 1, 100)
	var out []float32
	waitFor(t, "a block", func() bool { s.Tick(480); out = s.Out("test synth 3"); return out != nil })
	if p := peakOf(out[:200]); p != 0 {
		t.Errorf("sound before the note's frame: %v", p)
	}
	if p := peakOf(out); p < 0.24 || p > 0.26 {
		t.Errorf("peak %v, want the gain 0.25", p)
	}
	p := s.plug("test synth 3")
	p.lock <- struct{}{}
	p.h.Send("crash")
	<-p.lock
	isBack(t, s, "test synth 3")
	s.Note("test synth 3", true, 60, 1, 0)
	// a slow machine may take a while to give the first block after a restart
	var peak float64
	for end := time.Now().Add(3 * time.Second); peak == 0 && time.Now().Before(end); {
		s.Tick(480)
		time.Sleep(20 * time.Millisecond)
		peak = math.Max(peak, peakOf(s.Out("test synth 3")))
	}
	if peak < 0.24 || peak > 0.26 {
		t.Errorf("peak %v after the restart, want the gain 0.25 put back", peak)
	}
}

// A .vstpreset file gives a VST3 plug-in its sound, whether it is asked for
// before the plug-in has loaded or after, and one for another plug-in is
// refused with a message.
func TestSessionLoadsAPreset(t *testing.T) {
	dir := t.TempDir()
	buildTestVST3(t, dir)
	// the test synth's whole state is its gain, as a float64
	gain := func(g float64) []byte { return binary.LittleEndian.AppendUint64(nil, math.Float64bits(g)) }
	write := func(name, class string, g float64) string {
		b, err := vst3.WritePreset(class, gain(g), nil)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	const class = "737573796E7468207465737473796E31"
	quiet, loud := write("quiet one.vstpreset", class, 0.125), write("loud.vstpreset", class, 0.75)
	other := write("other.vstpreset", "00000000000000000000000000000000", 0.3)
	exe, _ := os.Executable()
	var mu sync.Mutex
	var said []string
	s := NewSession(SessionConfig{Path: exe, Env: []string{"PLUGHOST_TEST=1", "SUSYNTH_PLUGIN_PATH_ONLY=1", "VST3_PATH=" + dir, "HOME=" + t.TempDir()}, Rate: 48000, MaxFrames: 480, Wait: true,
		Log: func(text string, warn bool) { mu.Lock(); said = append(said, text); mu.Unlock() }})
	defer s.Close()
	level := func() float64 {
		s.Note("test synth 3", true, 69, 1, 0)
		s.Tick(480)
		p := peakOf(s.Out("test synth 3"))
		s.Note("test synth 3", false, 69, 0, 0)
		s.Tick(480)
		return p
	}
	s.Want("Test Synth 3")
	s.Preset("test synth 3", quiet)
	if p := level(); p < 0.12 || p > 0.13 {
		t.Errorf("peak %v with the quiet preset, want 0.125", p)
	}
	s.Preset("test synth 3", loud)
	if p := level(); p < 0.74 || p > 0.76 {
		t.Errorf("peak %v with the loud preset, want 0.75", p)
	}
	s.Preset("test synth 3", other)
	s.Preset("test synth 3", filepath.Join(dir, "missing.vstpreset"))
	if p := level(); p < 0.74 || p > 0.76 {
		t.Errorf("peak %v after presets that could not load, want the 0.75 it had", p)
	}
	mu.Lock()
	all := strings.Join(said, "\n")
	mu.Unlock()
	if !strings.Contains(all, "that preset is for a different plug-in") || !strings.Contains(all, "missing.vstpreset") {
		t.Errorf("said %q", said)
	}
	// a crash: the plug-in comes back with the preset last asked for
	s.Preset("test synth 3", quiet)
	p := s.plug("test synth 3")
	p.lock <- struct{}{}
	p.h.Send("crash")
	<-p.lock
	isBack(t, s, "test synth 3")
	// the first blocks after a restart can come before its sound does (on a
	// slow machine they did): wait for sound, then look at how loud it is
	var after float64
	waitFor(t, "sound after the restart", func() bool { after = level(); return after > 0 })
	if after < 0.12 || after > 0.13 {
		t.Errorf("peak %v after the restart, want the quiet preset's 0.125 back", after)
	}
}

// What a screen is told about the plug-ins: each one's state, its late
// blocks and crashes; and a plug-in that was given up on can be started
// afresh.
func TestSessionViewAndRestart(t *testing.T) {
	s, _ := testSession(t, SessionConfig{Wait: true})
	s.Want("Test Synth")
	s.Want("No Such Synth")
	s.Set("test synth", "gain", 0.3, 0)
	s.Tick(480)
	ps := s.Plugs()
	if len(ps) != 2 || ps[0].State != "ready" || ps[0].Info.Format != "clap" || ps[0].Blocks != 1 || ps[0].Late != 0 || ps[0].Crashes != 0 {
		t.Fatalf("%+v", ps)
	}
	if ps[1].State != "stand-in" || !strings.Contains(ps[1].Why, "no instrument plug-in here has that name") {
		t.Errorf("%+v", ps[1])
	}
	if v := s.Values("test synth"); len(v) != 1 || v[7] != 0.3 {
		t.Errorf("values %v", v)
	}
	if s.ReloadPreset("test synth") {
		t.Error("there is no preset to load again")
	}
	p := s.plug("test synth")
	p.lock <- struct{}{}
	p.h.Send("crash")
	<-p.lock
	isBack(t, s, "test synth")
	s.Restart("Test Synth")
	if st := s.Status("test synth"); st != plugin.Ready {
		t.Fatalf("after a restart it should be loaded afresh: %v", st)
	}
	ps = s.Plugs()
	if len(ps) != 2 || ps[1].Name != "Test Synth" || ps[1].Crashes != 0 {
		t.Errorf("a restarted plug-in starts its counts again: %+v", ps)
	}
	s.Note("test synth", true, 69, 1, 0)
	s.Tick(480)
	if peakOf(s.Out("test synth")) == 0 {
		t.Error("the restarted plug-in should play")
	}
}

// peakPlaying plays a note on a ready plug-in and returns how loud it came.
func peakPlaying(s *Session, name string) float64 {
	s.Note(name, true, 69, 1, 0)
	var peak float64
	for i := 0; i < 4; i++ {
		s.Tick(480)
		time.Sleep(15 * time.Millisecond)
		peak = math.Max(peak, peakOf(s.Out(name)))
	}
	s.Note(name, false, 69, 0, 0)
	s.Tick(480)
	return peak
}

// A plug-in's sound is saved with the set and given back when the set is
// opened again; and a name with a tag ("Test Synth#two") is a copy of the
// plug-in with a sound of its own.
func TestSoundKeptWithTheSet(t *testing.T) {
	set := filepath.Join(t.TempDir(), "song.rb")
	a, _ := testSession(t, SessionConfig{Wait: true})
	a.Want("Test Synth")
	a.Want("Test Synth#two")
	a.Set("test synth", "Gain", 0.3, 0)
	a.Tick(480)
	// as an earlier version kept them beside the set
	kept, _ := json.Marshal(savedFile{Version: 1, Plugins: a.Save()})
	if err := os.WriteFile(SavedPath(set), kept, 0o644); err != nil {
		t.Fatal(err)
	}
	saved, err := ReadSaved(set)
	if err != nil || len(saved) != 2 || saved["Test Synth"].ID != "org.susynth.testsynth" {
		t.Fatalf("saved: %v %v", saved, err)
	}

	b, _ := testSession(t, SessionConfig{Wait: true})
	b.Keep(saved)
	b.Want("test synth")
	b.Want("test synth#two")
	if p := peakPlaying(b, "test synth"); p < 0.29 || p > 0.31 {
		t.Errorf("peak %v, want the 0.3 saved with the set", p)
	}
	if p := peakPlaying(b, "test synth#two"); p < 0.49 || p > 0.51 {
		t.Errorf("the second copy's peak %v, want its own 0.5", p)
	}
	// given to one that is playing already (another set is opened)
	saved["Test Synth#two"] = saved["Test Synth"]
	b.Keep(saved)
	if p := peakPlaying(b, "test synth#two"); p < 0.29 || p > 0.31 {
		t.Errorf("peak %v after the saved sound was given to a playing plug-in", p)
	}
}

// Presets are listed, and one is loaded by its name or part of it.
func TestPresetByName(t *testing.T) {
	s, said := testSession(t, SessionConfig{Wait: true})
	s.Want("test synth")
	list, ok := s.Presets("test synth")
	if !ok || len(list) != 2 || list[0].Name != "Loud" || !list[0].Internal {
		t.Fatalf("presets: %v %v", list, ok)
	}
	s.Preset("test synth", "loud")
	if p := peakPlaying(s, "test synth"); p < 0.89 || p > 0.91 {
		t.Errorf("peak %v, want the Loud preset's 0.9", p)
	}
	s.Preset("test synth", "sof")
	if p := peakPlaying(s, "test synth"); p < 0.09 || p > 0.11 {
		t.Errorf("peak %v, want the Soft preset's 0.1", p)
	}
	s.Preset("test synth", "no such sound")
	if !strings.Contains(strings.Join(said(), "\n"), `no preset is called "no such sound"`) {
		t.Errorf("a wrong name should be said: %v", said())
	}
}

// An effect plug-in: sound goes through it and comes back changed, it says
// how late it is, and its controls are set like an instrument's. A plug-in
// asked for as the wrong kind is refused with the right word to use.
func TestEffectPlugin(t *testing.T) {
	s, said := testSession(t, SessionConfig{Wait: true, Words: func(text string) string {
		return words.In(lang.Description{PartWord: "loop", CommentMark: "#"}, text)
	}})
	s.WantFX("Test Gain")
	if st := s.Status("test gain"); st != plugin.Ready {
		t.Fatalf("status %v: %v", st, said())
	}
	if l := s.Latency("test gain"); l != 32 {
		t.Errorf("latency %d, want the 32 frames it says", l)
	}
	s.Set("test gain", "Gain", 0.5, 0)
	buf := make([]float32, 2*480)
	for i := range buf {
		buf[i] = 0.8
	}
	if !s.Process("test gain", buf, nil) {
		t.Fatal("the block was not processed")
	}
	// 32 frames of what it held (nothing), then the input at half
	if buf[0] != 0 || buf[2*31+1] != 0 || buf[2*32] != 0.4 || buf[len(buf)-1] != 0.4 {
		t.Errorf("through the effect: %v … %v %v … %v", buf[0], buf[2*31+1], buf[2*32], buf[len(buf)-1])
	}
	s.Tick(480) // instruments' turn: the effect is not run a second time
	clear(buf)
	s.Process("test gain", buf, nil)
	if buf[0] != 0.4 || buf[2*32] != 0 {
		t.Errorf("the held sound should come out next, once: %v %v", buf[0], buf[2*32])
	}
	// the wrong kind, each way
	s.WantFX("Test Synth")
	s.Want("Test Gain#2")
	all := strings.Join(said(), "\n")
	for _, want := range []string{"it is an instrument: a loop plays it (# lead plays NAME)", "it is an effect: a loop goes through it (# lead through NAME)"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %s", want, all)
		}
	}
	if s.Process("test synth", buf, nil) {
		t.Error("an instrument processed sound as an effect")
	}

	// started afresh, it is an effect still
	s.Restart("Test Gain")
	if st := s.Status("test gain"); st != plugin.Ready {
		t.Errorf("started afresh it is %v: %v", st, said())
	}
	buf = make([]float32, 2*480)
	if !s.Process("test gain", buf, nil) {
		t.Error("started afresh, no sound goes through it")
	}
}

// A preset that takes a while to load does not silence the plug-in: it
// loads on a thread of its own, the plug-in is told truly which thread is
// its main one and which its audio one, and the blocks asked for while it
// loads come in time. Loaded on the helper's one thread, as it was, every
// block for the 400 ms was late and the plug-in silent.
func TestPresetLoadsBesideTheSound(t *testing.T) {
	if clap.ThreadID() == 0 {
		t.Skip("threads cannot be told apart here: presets load between blocks")
	}
	synth := buildTestSynth(t)
	exe, _ := os.Executable()
	s := NewSession(SessionConfig{Path: exe, Rate: 48000, MaxFrames: 480,
		Env: []string{"PLUGHOST_TEST=1", "SUSYNTH_PLUGIN_PATH_ONLY=1", "CLAP_PATH=" + filepath.Dir(synth), "HOME=" + t.TempDir(), "TESTSYNTH_SLOW_PRESET=400"},
		Log: func(string, bool) {}})
	defer s.Close()
	s.Want("Test Synth")
	waitFor(t, "the plug-in to load", func() bool { return s.Status("test synth") == plugin.Ready })
	s.Note("test synth", true, 69, 1, 0)
	play := func(blocks int) (late int64, peak float64) {
		_, l0 := s.Stats()
		for i := 0; i < blocks; i++ {
			s.Tick(480)
			time.Sleep(10 * time.Millisecond)
			peak = math.Max(peak, peakOf(s.Out("test synth")))
		}
		_, l := s.Stats()
		return l - l0, peak
	}
	play(10)
	// its presets are listed beside the sound too, and all are told
	var names []string
	waitFor(t, "the presets to be listed", func() bool {
		play(1)
		list, ok := s.Presets("test synth")
		names = names[:0]
		for _, p := range list {
			names = append(names, p.Name)
		}
		return ok
	})
	if got := strings.Join(names, ","); !strings.Contains(got, "Slow") || !strings.Contains(got, "Loud") || len(names) != 3 {
		t.Fatalf("presets listed while it plays: %q", got)
	}
	s.Preset("test synth", "slow")
	late, _ := play(60) // through the 400 ms it takes
	if late > 4 {
		t.Errorf("%d of 60 blocks were late while the preset loaded", late)
	}
	waitFor(t, "the preset to load", func() bool { _, p := play(3); return p > 0.45 })
	if _, peak := play(5); peak < 0.49 || peak > 0.51 {
		t.Errorf("peak %v: want 0.5, what the preset gives only when it is told it loads on the main thread and not the audio one", peak)
	}
}
