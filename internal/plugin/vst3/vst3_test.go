//go:build linux && (amd64 || arm64)

package vst3

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// testSynth builds testdata/testsynth.c, a tiny VST3 instrument, into a
// bundle laid out as VST3 says, with the system's C compiler (only the test
// needs one; susynth-glicol does not).
func testSynth(t testing.TB, root string) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler to build the test plug-in")
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	bundle := filepath.Join(root, "TestSynth.vst3")
	dir := filepath.Join(bundle, "Contents", arch+"-linux")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if b, err := exec.Command(cc, "-shared", "-fPIC", "-O2", "-fvisibility=hidden", "-o", filepath.Join(dir, "TestSynth.so"), filepath.Join("testdata", "testsynth.c"), "-lm").CombinedOutput(); err != nil {
		t.Fatalf("building the test plug-in: %v\n%s", err, b)
	}
	return bundle
}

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

func TestHostsAVST3Synth(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := Open(testSynth(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	ps := lib.Plugins()
	if len(ps) != 1 || ps[0].Name != "Test Synth 3" || ps[0].Vendor != "susynth" || ps[0].Kind != plugin.Instrument || ps[0].Format != "vst3" ||
		ps[0].ID != "737573796E7468207465737473796E31" {
		t.Fatalf("%+v", ps)
	}
	in, err := lib.New(ps[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var _ plugin.Instance = in
	if p := in.Params(); len(p) != 1 || p[0].ID != 7 || p[0].Name != "Gain" || p[0].Min != 0 || p[0].Max != 1 || p[0].Default != 0.5 {
		t.Fatalf("params %+v", p)
	}
	if err := in.Activate(48000, 480); err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 960)
	if err := in.Process(buf, 480); err != nil || peak(buf) != 0 {
		t.Fatalf("silence first: %v %v", err, peak(buf))
	}
	// a4 from frame 100, at velocity 1 and the default gain of 0.5
	in.Note(true, 69, 1, 100)
	if err := in.Process(buf, 480); err != nil {
		t.Fatal(err)
	}
	if peak(buf[:200]) != 0 || buf[2*101] == 0 {
		t.Errorf("the note should start on frame 100: before %v, at 101 %v", peak(buf[:200]), buf[2*101])
	}
	if p := peak(buf); p < 0.49 || p > 0.51 {
		t.Errorf("peak %v, want 0.5", p)
	}
	// 440 Hz for 380 frames at 48 kHz is about 7 crossings
	if c := crossings(buf[200:]); c < 6 || c > 8 {
		t.Errorf("%d zero crossings, want about 7 (440 Hz)", c)
	}
	// the gain changes half way through a block, on its frame
	in.SetParam(7, 0.1, 240)
	in.Process(buf, 480)
	if a, b := peak(buf[:480]), peak(buf[482:]); a < 0.49 || b > 0.11 || b < 0.09 {
		t.Errorf("gain change on frame 240: %v before, %v after", a, b)
	}
	if v, ok := in.Value(7); !ok || v != 0.1 {
		t.Errorf("the control reads %v", v)
	}
	// its settings save and come back
	st, err := in.SaveState()
	if err != nil || len(st) < 12 {
		t.Fatal(len(st), err)
	}
	in.SetParam(7, 0.9, 0)
	in.Process(buf, 480)
	if err := in.LoadState(st); err != nil {
		t.Fatal(err)
	}
	in.Process(buf, 480)
	if p := peak(buf); p < 0.09 || p > 0.11 {
		t.Errorf("peak %v after loading the saved state, want 0.1", p)
	}
	in.Note(false, 69, 0, 0)
	in.Process(buf, 480)
	if p := peak(buf); p != 0 {
		t.Errorf("sound after the note ended: %v", p)
	}
	if err := in.LoadState([]byte{1, 2}); err == nil {
		t.Error("a broken state should be refused")
	}
}

// Linux keeps VST3 plug-ins in ~/.vst3: that folder is searched, and a
// bundle is one plug-in, not a folder to look inside.
func TestScan(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	root := filepath.Join(t.TempDir(), ".vst3")
	testSynth(t, filepath.Join(root, "sub"))
	os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "broken.vst3"), []byte("not a plug-in"), 0o644)
	got, err := Format{}.Scan([]string{root, filepath.Join(root, "missing")})
	if err != nil || len(got) != 1 || got[0].Name != "Test Synth 3" {
		t.Fatalf("%+v %v", got, err)
	}
	in, err := Format{}.Load(got[0])
	if err != nil {
		t.Fatal(err)
	}
	in.Close()
	if _, err := Open(filepath.Join(root, "broken.vst3")); err == nil {
		t.Error("a file that is not a plug-in should not open")
	}
}

// A synth's own programs, which its IUnitInfo lists and a program-change
// control picks, are presets by name; picking one plays its sound.
func TestPicksItsOwnPrograms(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := Open(testSynth(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	in, err := lib.New(lib.Plugins()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	ps := in.Presets()
	if len(ps) != 3 || ps[0].Name != "Soft" || ps[2].Name != "Loud" || ps[2].Location != "program:2" {
		t.Fatalf("presets %+v, want Soft, Medium, Loud", ps)
	}
	if err := in.Activate(48000, 480); err != nil {
		t.Fatal(err)
	}
	level := func(name string) float64 {
		p, err := plugin.FindPreset(ps, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := in.LoadPreset(p); err != nil {
			t.Fatal(err)
		}
		in.Note(true, 69, 1, 0)
		buf := make([]float32, 960)
		in.Process(buf, 480)
		in.Process(buf, 480)
		in.Note(false, 69, 0, 0)
		in.Process(make([]float32, 960), 480)
		return peak(buf)
	}
	if soft, loud := level("soft"), level("lou"); math.Abs(soft-0.25) > 0.01 || math.Abs(loud-1) > 0.01 {
		t.Errorf("Soft peaks at %v and Loud at %v, want 0.25 and 1", soft, loud)
	}
	if err := in.LoadPreset(plugin.Preset{Location: "program:9"}); err == nil {
		t.Error("program 9 of 3 loaded")
	}
}
