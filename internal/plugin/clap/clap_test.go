//go:build (linux && (amd64 || arm64)) || darwin

package clap

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// testSynth builds testdata/testsynth.c, a tiny CLAP instrument, with the
// system's C compiler (only the test needs one; susynth-glicol does not).
func testSynth(t *testing.T) string { return buildPlugin(t, "testsynth") }

// buildPlugin builds testdata/<name>.c into <name>.clap.
func buildPlugin(t *testing.T, name string) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler to build the test plug-in")
	}
	out := filepath.Join(t.TempDir(), name+".clap")
	args := []string{"-shared", "-fPIC", "-O2", "-o", out, filepath.Join("testdata", name+".c"), "-lm"}
	if runtime.GOOS == "darwin" {
		args = append([]string{"-dynamiclib"}, args[1:]...)
	}
	if b, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("building the test plug-in: %v\n%s", err, b)
	}
	return out
}

// peak and crossings describe the left channel of interleaved stereo.
func peak(buf []float32) (p float64) {
	for i := 0; i < len(buf); i += 2 {
		p = math.Max(p, math.Abs(float64(buf[i])))
	}
	return p
}

func crossings(buf []float32) int {
	n := 0
	for i := 2; i < len(buf); i += 2 {
		if (buf[i-2] < 0) != (buf[i] < 0) {
			n++
		}
	}
	return n
}

func TestHostsACLAPSynth(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := Open(testSynth(t))
	if err != nil {
		t.Fatal(err)
	}
	ps := lib.Plugins()
	if len(ps) != 2 || ps[1].Kind != plugin.Effect || ps[0].ID != "org.susynth.testsynth" || ps[0].Name != "Test Synth" || ps[0].Vendor != "susynth" ||
		ps[0].Kind != plugin.Instrument || ps[0].Format != "clap" {
		t.Fatalf("%+v", ps)
	}
	in, err := lib.New("org.susynth.testsynth")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	params := in.Params()
	if len(params) != 2 || params[0].ID != 7 || params[0].Name != "Gain" || params[0].Max != 1 || params[0].Default != 0.5 || params[0].Group != "Out" {
		t.Fatalf("%+v", params)
	}
	// what it says of its controls: a group, a list declared stepped, its words
	if m := params[1]; m.Name != "Mode" || m.Group != "Out/Shape" || m.Flags != plugin.FlagStepped || m.Max != 2 {
		t.Errorf("%+v", m)
	}
	if s, ok := in.ValueText(8, 1); !ok || s != "Hard" {
		t.Errorf("the words for Mode 1: %q %v", s, ok)
	}
	if _, ok := in.ValueText(7, 0.5); ok {
		t.Error("Gain has no words")
	}
	d := plugin.DescribeHead(in)
	for params, from := in.Params(), 0; from < len(params); {
		from = plugin.DescribeShapes(in, params, from, 0, d.Shapes)
	}
	if sh := d.Shapes[8]; sh.Kind != plugin.Options || len(sh.Options) != 3 || sh.Options[2].Label != "Off" || len(d.Shapes) != 1 {
		t.Errorf("shapes %+v", d.Shapes)
	}
	if len(d.Features) == 0 || d.Features[0] != "instrument" {
		t.Errorf("features %v", d.Features)
	}
	if err := in.Activate(48000, 480); err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 2*480)
	// silent until a note
	if err := in.Process(buf, 480); err != nil || peak(buf) != 0 {
		t.Fatal(err, peak(buf))
	}
	// A4 at full velocity, gain 0.5: a 440 Hz sine of 0.5
	in.Note(true, 69, 1, 0)
	var second []float32
	for b := 0; b < 100; b++ { // one second
		if err := in.Process(buf, 480); err != nil {
			t.Fatal(err)
		}
		second = append(second, buf...)
	}
	if p := peak(second); math.Abs(p-0.5) > 0.01 {
		t.Errorf("peak %v, want 0.5", p)
	}
	if c := crossings(second); c < 878 || c > 882 { // 440 Hz: 880 a second
		t.Errorf("%d zero crossings in a second, want 880", c)
	}
	if buf[0] != buf[1] {
		t.Error("left and right differ")
	}
	// a parameter change takes effect at its frame
	in.SetParam(7, 1, 240)
	in.Process(buf, 480)
	if a, b := peak(buf[:400]), peak(buf[560:]); a > 0.51 || b < 0.95 {
		t.Errorf("before the change %v, after %v", a, b)
	}
	if v, ok := in.Value(7); !ok || v != 1 {
		t.Errorf("value %v %v", v, ok)
	}
	// state: save at 0.2, move to 0.9, load: 0.2 again
	in.SetParam(7, 0.2, 0)
	in.Process(buf, 480)
	st, err := in.SaveState()
	if err != nil || len(st) != 8 {
		t.Fatal(st, err)
	}
	in.SetParam(7, 0.9, 0)
	in.Process(buf, 480)
	if err := in.LoadState(st); err != nil {
		t.Fatal(err)
	}
	if v, _ := in.Value(7); math.Abs(v-0.2) > 1e-9 {
		t.Errorf("after loading the state the gain is %v, want 0.2", v)
	}
	// note off: silent again
	in.Note(false, 69, 0, 0)
	in.Process(buf, 480)
	in.Process(buf, 480)
	if p := peak(buf); p != 0 {
		t.Errorf("still sounding after note off: %v", p)
	}
	// many blocks with events: nothing grows without end
	for i := 0; i < 2000; i++ {
		in.Note(true, 60+i%12, 0.5, i%480)
		in.Note(false, 60+i%12, 0, (i+100)%480)
		if err := in.Process(buf, 480); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpenRefusesWhatIsNotCLAP(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "missing.clap")); err == nil {
		t.Fatal("opened a missing file")
	}
	junk := filepath.Join(t.TempDir(), "junk.clap")
	os.WriteFile(junk, []byte("not a library"), 0o644)
	if _, err := Open(junk); err == nil {
		t.Fatal("opened junk")
	}
}

// A plug-in with a side input and extra outputs is given every port it
// declares (it fails the block, here, if it is not; a real one would write
// outside its buffers and crash). Sound goes through its main pair.
func TestEveryDeclaredPortIsReal(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := Open(buildPlugin(t, "testports"))
	if err != nil {
		t.Fatal(err)
	}
	ps := lib.Plugins()
	if len(ps) != 1 || ps[0].Kind != plugin.Effect {
		t.Fatalf("%+v", ps)
	}
	in, err := lib.New(ps[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if err := in.Activate(48000, 256); err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 512)
	for i := range buf {
		buf[i] = 0.25
	}
	for block := 0; block < 3; block++ {
		if err := in.Process(buf[:400], 200); err != nil {
			t.Fatalf("the plug-in was not given the ports it declared: %v", err)
		}
	}
	// left passes through, right at half each time: the main pair, in and out
	if buf[0] != 0.25 || buf[1] != 0.25/8 || buf[398] != 0.25 {
		t.Errorf("through the main ports: %v %v", buf[0], buf[1])
	}
	// a sidechain goes to the second input, for one block
	key := make([]float32, 400)
	for i := range key {
		key[i] = 0.5
	}
	in.SetKey(key)
	if err := in.Process(buf[:400], 200); err != nil {
		t.Fatal(err)
	}
	if buf[0] != 0.75 {
		t.Errorf("with a sidechain of 0.5 the left is %v, want 0.75", buf[0])
	}
	if err := in.Process(buf[:400], 200); err != nil || buf[0] != 0.75 {
		t.Errorf("the block after has no sidechain: %v %v", buf[0], err)
	}
}

// Presets: the ones a plug-in carries and the files in the folders it
// names are listed, those meant for another plug-in are left out, and each
// loads.
func TestPresets(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Quiet Keys.tsp"), []byte("0.25"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not a preset"), 0o644)
	t.Setenv("TESTSYNTH_PRESETS", dir)
	lib, err := Open(buildPlugin(t, "testsynth"))
	if err != nil {
		t.Fatal(err)
	}
	in, err := lib.New("org.susynth.testsynth")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	ps := in.Presets()
	var names []string
	for _, p := range ps {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "Loud,Quiet Keys,Soft" {
		t.Fatalf("presets: %v", names)
	}
	for _, c := range []struct {
		name string
		gain float64
	}{{"loud", 0.9}, {"quiet", 0.25}, {"Soft", 0.1}} {
		p, err := plugin.FindPreset(ps, c.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := in.LoadPreset(p); err != nil {
			t.Fatal(err)
		}
		if v, _ := in.Value(7); v != c.gain {
			t.Errorf("after %s the gain is %v, want %v", p.Name, v, c.gain)
		}
	}
	if err := in.LoadPreset(plugin.Preset{Location: filepath.Join(dir, "notes.txt")}); err == nil {
		t.Error("a file that is no preset loaded")
	}
	if _, err := plugin.FindPreset(ps, "o"); err == nil || !strings.Contains(err.Error(), "fits") {
		t.Errorf("an unclear name: %v", err)
	}
}
