package live

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/plughost"
	"github.com/susynth/susynth-sonicpi/internal/plugin"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// Run with PLUGHOST_TEST set, the test binary is the plug-in host.
func TestMain(m *testing.M) {
	if os.Getenv("PLUGHOST_TEST") != "" {
		out, err := plughost.OwnStdout()
		if err != nil {
			os.Exit(1)
		}
		if err := plughost.Serve(os.Stdin, out); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// A Ruby sandbox takes a good deal of memory, and under the race detector
// much more, so the tests here and in link_test.go share one: each begins
// by stopping whatever the last left running.
var (
	sharedOnce sync.Once
	sharedRuby *rubyvm.VM
)

func sharedVM(t *testing.T) *rubyvm.VM {
	t.Helper()
	sharedOnce.Do(func() {
		v := rubyvm.Start(filepath.Join(os.TempDir(), "susynth-sonicpi-test-wasm"))
		v.SetTables(synth.SynthNames(), synth.SampleNames())
		select {
		case <-v.Ready():
		case <-time.After(5 * time.Minute):
		}
		sharedRuby = v
	})
	if sharedRuby == nil || !sharedRuby.IsReady() {
		t.Fatalf("Ruby did not start: %v", sharedRuby.Err())
	}
	if _, err := sharedRuby.StopAll(); err != nil {
		t.Fatal(err)
	}
	return sharedRuby
}

// testSynthDir builds the test CLAP synth into a folder of its own.
func testSynthDir(t *testing.T) string {
	t.Helper()
	if !plughost.Supported() {
		t.Skip("plug-ins are not supported on this system")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler to build the test plug-in")
	}
	dir := t.TempDir()
	args := []string{"-shared", "-fPIC", "-O2", "-o", filepath.Join(dir, "testsynth.clap"), filepath.Join("..", "plugin", "clap", "testdata", "testsynth.c"), "-lm"}
	if runtime.GOOS == "darwin" {
		args[0] = "-dynamiclib"
	}
	if b, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	// and the VST3 one, as a bundle, where VST3 can be hosted
	if arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]; runtime.GOOS == "linux" && arch != "" {
		so := filepath.Join(dir, "TestSynth.vst3", "Contents", arch+"-linux")
		if err := os.MkdirAll(so, 0o755); err != nil {
			t.Fatal(err)
		}
		src := filepath.Join("..", "plugin", "vst3", "testdata", "testsynth.c")
		if b, err := exec.Command(cc, "-shared", "-fPIC", "-O2", "-o", filepath.Join(so, "TestSynth.so"), src, "-lm").CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
	}
	return dir
}

// pluginRender renders code with the test CLAP synth installed.
func pluginRender(t *testing.T, code string, secs float64, noShm bool) ([]float32, []Note, []string) {
	t.Helper()
	dir := testSynthDir(t)
	exe, _ := os.Executable()
	var said []string
	s := plughost.NewSession(plughost.SessionConfig{Path: exe, Env: []string{"PLUGHOST_TEST=1", "SUSYNTH_SONICPI_PLUGIN_PATH_ONLY=1", "CLAP_PATH=" + dir, "VST3_PATH=" + dir, "HOME=" + dir},
		Rate: engine.SampleRate, MaxFrames: 4096, Wait: true, NoShm: noShm,
		Log: func(text string, warn bool) { said = append(said, text) }})
	defer s.Close()
	v := sharedVM(t)
	v.SetCapabilities([]string{rubyvm.CapPlugins})
	e := engine.New()
	e.SetPlugins(s)
	var out []float32
	notes, err := Render(v, e, code, secs, func(b []float32) error { out = append(out, b...); return nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if n.Kind == "err" {
			t.Fatalf("line %d: %s", n.Line, n.Text)
		}
	}
	return out, notes, said
}

// Ruby code plays a real CLAP plug-in, in its helper program, and each
// note starts and ends on its own sample of the rendered file.
func TestPluginPlaysFromCode(t *testing.T) {
	code := `
use_bpm 120
use_plugin "Test Synth"
plugin_set "Gain", 0.5
live_loop :keys do
  play :a4, sustain: 0.5, amp: 0.5
  sleep 1
  with_plugin nil do
    sleep 1
  end
end
`
	out, _, said := pluginRender(t, code, 0.9, false)
	// the test synth is a sine from the note's first sample to its last:
	// a4 for a quarter second from 0 and nothing after
	first, last := -1, -1
	for i := 0; i < len(out)/2; i++ {
		if math.Abs(float64(out[2*i])) > 1e-4 {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 1 || first > 3 {
		t.Errorf("the note starts at frame %d, want 1 (a sine is 0 on its very first)", first)
	}
	if last < 11990 || last > 12001 {
		t.Errorf("the note ends at frame %d, want 12000 (a quarter second)", last)
	}
	var peak float64
	for _, v := range out {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	// velocity 0.8 × gain 0.5 from the plug-in, × amp 0.5 × the engine's own scale
	want := 0.8 * 0.5 * 0.5 * 0.8 * 28800 / 32768
	if math.Abs(peak-want) > 0.01 {
		t.Errorf("peak %.4f, want %.4f", peak, want)
	}
	if !strings.Contains(strings.Join(said, "\n"), "plug-in Test Synth is ready") {
		t.Errorf("said %q", said)
	}
	// shared memory or text lines, the file is the same
	lines, _, _ := pluginRender(t, code, 0.9, true)
	if len(lines) != len(out) {
		t.Fatalf("%d and %d samples", len(lines), len(out))
	}
	for i := range out {
		if out[i] != lines[i] {
			t.Fatalf("sample %d differs between shared memory and text lines: %v %v", i, out[i], lines[i])
		}
	}
}

// A VST3 plug-in plays from the same code as a CLAP one, sample for sample
// (the two test synths make the same sound).
func TestVST3PlaysFromCode(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("VST3 is hosted on Linux only so far")
	}
	code := "use_bpm 120\nuse_plugin %q\nplugin_set \"Gain\", 0.5\nplay :a4, sustain: 0.5, amp: 0.5\nsleep 1\nplay [:c4, :e4], sustain: 0.25, gain: 0.2\nsleep 1\n"
	vst, _, said := pluginRender(t, fmt.Sprintf(code, "Test Synth 3"), 1, false)
	if !strings.Contains(strings.Join(said, "\n"), "plug-in Test Synth 3 is ready") {
		t.Fatalf("said %q", said)
	}
	clap, _, _ := pluginRender(t, fmt.Sprintf(code, "clap:Test Synth"), 1, false)
	var peak, worst float64
	for i := range vst {
		peak = math.Max(peak, math.Abs(float64(vst[i])))
		worst = math.Max(worst, math.Abs(float64(vst[i]-clap[i])))
	}
	if peak < 0.1 {
		t.Fatalf("the VST3 plug-in is silent (peak %v)", peak)
	}
	if worst > 1e-6 {
		t.Errorf("VST3 and CLAP differ by up to %v (peak %v)", worst, peak)
	}
}

// A plug-in that is not installed does not stop the music: the built-in
// stand-in plays its notes and the person is told once.
func TestMissingPluginPlaysTheStandIn(t *testing.T) {
	out, _, said := pluginRender(t, "use_plugin \"No Such Synth\"\nplay 60\nsleep 1\nplay 64\nsleep 1\n", 1, false)
	var sum float64
	for _, v := range out {
		sum += math.Abs(float64(v))
	}
	if sum == 0 {
		t.Error("the stand-in synth should play")
	}
	n := strings.Count(strings.Join(said, "\n"), `plug-in "No Such Synth": it is not installed`)
	if n != 1 {
		t.Errorf("want one warning, got %d: %q", n, said)
	}
}

// Without plug-ins on this machine the same code still runs, on the
// built-in synth, with one warning.
func TestPluginCodeRunsWithoutPlugins(t *testing.T) {
	v := sharedVM(t)
	v.SetCapabilities(nil)
	var out []float32
	notes, err := Render(v, engine.New(), "use_plugin \"Surge XT\"\nplugin_set \"Cutoff\", 0.2\nplay 60, cutoff: 0.4\nsleep 1\n", 1,
		func(b []float32) error { out = append(out, b...); return nil })
	if err != nil {
		t.Fatal(err)
	}
	warned := 0
	for _, n := range notes {
		if n.Kind == "err" {
			t.Fatalf("line %d: %s", n.Line, n.Text)
		}
		if strings.Contains(n.Text, "plug-ins can't run here") {
			warned++
		}
	}
	var sum float64
	for _, x := range out {
		sum += math.Abs(float64(x))
	}
	if sum == 0 || warned != 1 {
		t.Errorf("sound %v, warnings %d", sum > 0, warned)
	}
}

// Live, as the app runs it: the plug-in loads in the background while the
// loop is already going, joins in when it is ready, and no block is late.
func TestPluginPlaysLive(t *testing.T) {
	dir := testSynthDir(t)
	exe, _ := os.Executable()
	ps := plughost.NewSession(plughost.SessionConfig{Path: exe, Env: []string{"PLUGHOST_TEST=1", "SUSYNTH_SONICPI_PLUGIN_PATH_ONLY=1", "CLAP_PATH=" + dir, "VST3_PATH=" + dir, "HOME=" + dir},
		Rate: engine.SampleRate, MaxFrames: 4096})
	defer ps.Close()
	v := sharedVM(t)
	v.SetCapabilities([]string{rubyvm.CapPlugins})
	e := engine.New()
	e.SetPlugins(ps)
	s := New(v, e)
	ctx, cancel := context.WithCancel(context.Background())
	// stop the session and wait for it: the Ruby VM is shared with the next test
	defer func() { cancel(); s.Wait() }()
	s.Start(ctx)
	var mu sync.Mutex
	var sum float64
	go e.Run(ctx, func(b []float32) error {
		mu.Lock()
		for _, x := range b {
			sum += math.Abs(float64(x))
		}
		mu.Unlock()
		return nil
	}, 0)
	s.Run("use_plugin \"Test Synth\"\nlive_loop :keys do\n  play :a4, sustain: 0.2\n  sleep 0.25\nend\n", 0)
	deadline := time.Now().Add(20 * time.Second)
	for {
		mu.Lock()
		heard := sum > 1
		mu.Unlock()
		if heard {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the plug-in was never heard (status %v, %v)", ps.Status("test synth"), ps.Err("test synth"))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if ps.Status("Test Synth") != plugin.Ready {
		t.Fatalf("what was heard was not the plug-in: %v", ps.Err("test synth"))
	}
	time.Sleep(500 * time.Millisecond)
	blocks, late := ps.Stats()
	if blocks < 20 || late*20 > blocks {
		t.Errorf("%d of %d blocks were late", late, blocks)
	}
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Errorf("line %d: %s", n.Line, n.Text)
		}
	}
}

func TestTranslatePluginEvents(t *testing.T) {
	h, err := Translate(rubyvm.Msg{"ev", "0.5", "keys", "3", "g", "Surge XT", "n=64.0,amp=0.5,s=0.25,r=0.05,gv=0.9,q_cutoff=0.4,id=3", "1"})
	if err != nil || h.Plugin == nil || h.Plugin.Name != "Surge XT" || h.Plugin.Velocity != 0.9 || h.Plugin.Sets["cutoff"] != 0.4 || len(h.Plugin.Sets) != 1 {
		t.Fatalf("%+v %+v %v", h, h.Plugin, err)
	}
	if h.At != 24000 || h.Gate != 12000 || h.Params.Note != 64 || h.Params.Gain != 0.5 || h.Word == "" {
		t.Errorf("%+v", h)
	}
	h, err = Translate(rubyvm.Msg{"ev", "1", "keys", "3", "gs", "Surge XT", "q_cutoff=0.4,q_filter1type=2", "1"})
	if err != nil || h.PluginSet == nil || h.PluginSet.Name != "Surge XT" || len(h.PluginSet.Sets) != 2 || h.Plugin != nil {
		t.Errorf("%+v %v", h, err)
	}
}

// A preset is asked for by name from code, two copies of one plug-in each
// keep a sound of their own, and sfz: without sfizz installed says what is
// missing and the set plays on.
func TestPresetsAndCopiesFromCode(t *testing.T) {
	peakOf := func(b []float32) (p float64) {
		for _, v := range b {
			p = math.Max(p, math.Abs(float64(v)))
		}
		return p
	}
	loud, _, _ := pluginRender(t, "use_plugin \"Test Synth\", preset: \"Loud\"\nplay :a4, sustain: 0.5\nsleep 1\n", 0.5, false)
	soft, _, said := pluginRender(t, "use_plugin \"Test Synth#b\", preset: \"soft\"\nplay :a4, sustain: 0.5\nsleep 1\n", 0.5, false)
	if l, s := peakOf(loud), peakOf(soft); s < 0.01 || l < 8*s {
		t.Errorf("Loud peaks at %v and Soft at %v: the presets were not loaded (%v)", l, s, said)
	}
	both, _, _ := pluginRender(t, "use_plugin \"Test Synth\", preset: \"Loud\"\nplay :a4, sustain: 0.5\nuse_plugin \"Test Synth#b\", preset: \"soft\"\nplay :a4, sustain: 0.5\nsleep 1\n", 0.5, false)
	if b, want := peakOf(both), peakOf(loud)+peakOf(soft); math.Abs(b-want) > 0.02*want {
		t.Errorf("two copies together peak at %v, want %v", b, want)
	}
	_, _, said = pluginRender(t, "use_plugin sfz: \"~/piano.sfz\"\nplay :a4\nsleep 1\n", 0.25, false)
	if !strings.Contains(strings.Join(said, "\n"), `"sfizz#piano"`) {
		t.Errorf("sfz: should ask for a copy of sfizz named after the file: %v", said)
	}
}

// with_plugin_fx puts a block's sound through an effect plug-in: its
// controls are set by name, mix: blends as on with_fx, a loop that opens
// it on every pass shares one effect, and without the plug-in the sound
// plays on as it is.
func TestWithPluginFX(t *testing.T) {
	rms := func(b []float32) float64 {
		var e float64
		for _, v := range b {
			e += float64(v) * float64(v)
		}
		return math.Sqrt(e / float64(len(b)))
	}
	note := "use_synth :beep\nplay :a4, sustain: 0.4, release: 0\nsleep 1\n"
	plain, _, _ := pluginRender(t, note, 0.5, false)
	quarter, _, said := pluginRender(t, "with_plugin_fx \"Test Gain\", gain: 0.25 do\n"+note+"end\n", 0.5, false)
	if r := rms(quarter) / rms(plain); math.Abs(r-0.25) > 0.02 {
		t.Errorf("through a gain of 0.25 the note is %.3f of itself (%v)", r, said)
	}
	// mix: 0 is all the unprocessed sound
	dry, _, _ := pluginRender(t, "with_plugin_fx \"Test Gain\", gain: 0, mix: 0 do\n"+note+"end\n", 0.5, false)
	if r := rms(dry) / rms(plain); math.Abs(r-1) > 0.02 {
		t.Errorf("with mix: 0 the note is %.3f of itself, want all of it", r)
	}
	// a loop opening it every pass, and plugin_set reaching it
	loop, _, said := pluginRender(t, "live_loop :a do\n  with_plugin_fx \"Test Gain\" do\n    use_synth :beep\n    play :a4, sustain: 0.2, release: 0\n    sleep 0.25\n  end\nend\nplugin_set \"Test Gain\", gain: 0.5\n", 1, false)
	ref, _, _ := pluginRender(t, "live_loop :a do\n  use_synth :beep\n  play :a4, sustain: 0.2, release: 0\n  sleep 0.25\nend\n", 1, false)
	if r := rms(loop) / rms(ref); math.Abs(r-0.5) > 0.03 {
		t.Errorf("a loop through a gain set to 0.5 is %.3f of itself (%v)", r, said)
	}
	// no such effect: said once, and the sound is as it was
	none, _, said := pluginRender(t, "with_plugin_fx \"No Such Effect\" do\n"+note+"end\n", 0.5, false)
	if r := rms(none) / rms(plain); math.Abs(r-1) > 0.02 || !strings.Contains(strings.Join(said, "\n"), "goes by without it") {
		t.Errorf("without the effect the note is %.3f of itself: %v", r, said)
	}
}

// Delay compensation: an effect that gives its sound out late (Test Gain,
// by 32 frames) does not put its loop behind the others. A note through
// it on the right and a note beside it on the left start together.
func TestDelayCompensation(t *testing.T) {
	onset := func(b []float32, ch int) int {
		for i := ch; i < len(b); i += 2 {
			if math.Abs(float64(b[i])) > 0.01 {
				return i / 2
			}
		}
		return -1
	}
	note := func(pan string) string {
		return "use_synth :pulse\nplay :a4, attack: 0, sustain: 0.2, release: 0, pan: " + pan + "\n"
	}
	both, _, said := pluginRender(t, "in_thread do\n"+note("-1")+"end\nwith_plugin_fx \"Test Gain\" do\n"+note("1")+"sleep 1\nend\n", 0.4, false)
	l, r := onset(both, 0), onset(both, 1)
	if l < 0 || r < 0 || l != r {
		t.Errorf("the note beside the effect starts at frame %d and the one through it at %d: they should start together (%v)", l, r, said)
	}
	// and it is the effect's 32 frames that everything waits
	alone, _, _ := pluginRender(t, note("-1")+"sleep 1\n", 0.4, false)
	if a := onset(alone, 0); l-a != 32 {
		t.Errorf("with the effect in use the mix is %d frames later, want its 32", l-a)
	}
}
