package plughost

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestServe(t *testing.T) {
	var out strings.Builder
	if err := Serve(strings.NewReader("ping\n\nfly\tx\nload\t/x/none.vst9\tid\n"), &out); err != nil {
		t.Fatal(err)
	}
	want := "hello susynth-sonicpi-plughost 7\npong\nok\nerr\tfly: not known to this plug-in host\nerr\tno plug-in format can load this\n"
	if out.String() != want {
		t.Fatalf("%q", out.String())
	}
}

// buildTestSynth compiles the CLAP test synth (the clap package's
// testdata) with the system's C compiler.
func buildTestSynth(t testing.TB) string {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("CLAP is hosted on Linux and macOS so far")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler to build the test plug-in")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "testsynth.clap")
	args := []string{"-shared", "-fPIC", "-O2", "-o", out, filepath.Join("..", "plugin", "clap", "testdata", "testsynth.c"), "-lm"}
	if runtime.GOOS == "darwin" {
		args[0] = "-dynamiclib"
	}
	if b, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	return out
}

// The host, as its own process, loads a CLAP synth, plays a note, and is
// started again after a crash with its plug-in put back from saved state.
func TestHostPlaysACLAPSynth(t *testing.T) {
	synth := buildTestSynth(t)
	exe, _ := os.Executable()
	lines := make(chan string, 64)
	restarted := make(chan bool, 2)
	h, err := StartHost(HostConfig{Path: exe, Env: []string{"PLUGHOST_TEST=1", "SUSYNTH_SONICPI_PLUGIN_PATH_ONLY=1", "CLAP_PATH=" + filepath.Dir(synth)},
		OnLine: func(l string) { lines <- l }, OnRestart: func(int, string) { restarted <- true }})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Stop(2 * time.Second)
	// ask sends a command and returns the lines up to ok, or fails on err
	ask := func(cmd string) []string {
		t.Helper()
		if err := h.Send(cmd); err != nil {
			t.Fatal(err)
		}
		var got []string
		for {
			select {
			case l := <-lines:
				if l == "ok" {
					return got
				}
				if strings.HasPrefix(l, "err\t") {
					t.Fatalf("%s: %s", cmd, l)
				}
				got = append(got, l)
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: no answer", cmd)
			}
		}
	}
	scan := ask("scan")
	if len(scan) != 2 || !strings.Contains(scan[0], "org.susynth.testsynth\tTest Synth\tsusynth\tinstrument") {
		t.Fatalf("%q", scan)
	}
	loaded := ask("load\t" + synth + "\torg.susynth.testsynth")
	if len(loaded) != 1 || !strings.HasPrefix(loaded[0], "loaded\t1\tTest Synth") {
		t.Fatal(loaded)
	}
	if p := ask("params\t1"); len(p) != 2 || p[0] != "param\t7\tGain\t0\t1\t0.5\tOut\t0\t0" || p[1] != "param\t8\tMode\t0\t2\t0\tOut/Shape\t1\t0" {
		t.Fatalf("%q", p)
	}
	if d := ask("describe\t1"); len(d) != 3 || d[0] != "feature\tinstrument" || d[1] != "feature\tsynthesizer" || d[2] != "shape\t8\toptions\t0\t0=Soft\x1f1=Hard\x1f2=Off" {
		t.Fatalf("describe: %q", d)
	}
	if d := ask("describe\t1\t1"); len(d) != 1 || !strings.HasPrefix(d[0], "shape\t8\t") {
		t.Fatalf("describe from the second control: %q", d)
	}
	if v := ask("values\t1\t1"); len(v) != 1 || v[0] != "v\t8\t0" {
		t.Fatalf("values from the second control: %q", v)
	}
	if v := ask("values\t1"); len(v) != 2 || v[0] != "v\t7\t0.5" || v[1] != "v\t8\t0" {
		t.Fatalf("values: %q", v)
	}
	if v := ask("value\t1\t8\tHard"); len(v) != 1 || v[0] != "value\t8\t1" {
		t.Fatalf("value: %q", v)
	}
	if x := ask("text\t1\t8=2;7=0.5"); len(x) != 1 || x[0] != "text\t8\t2\tOff" {
		t.Fatalf("text: %q", x)
	}
	ask("activate\t1\t48000\t480")
	ask("set\t1\t7\t0.8\t0")
	ask("note\t1\ton\t69\t1\t0")
	audio := ask("run\t1\t480")
	buf, err := DecodeAudio(strings.TrimPrefix(audio[0], "audio\t"))
	if err != nil || len(buf) != 960 {
		t.Fatal(len(buf), err)
	}
	var peak float64
	for _, v := range buf {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	if peak < 0.75 || peak > 0.81 {
		t.Fatalf("peak %v, want 0.8", peak)
	}
	state := strings.TrimPrefix(ask("save\t1")[0], "state\t")

	// the host dies (as if a plug-in crashed); it comes back, and the
	// plug-in is loaded again and put back as it was from its state
	h.Send("crash")
	select {
	case <-restarted:
	case <-time.After(10 * time.Second):
		t.Fatal("not restarted")
	}
	ask("load\t" + synth + "\torg.susynth.testsynth")
	ask("restore\t1\t" + state)
	ask("activate\t1\t48000\t480")
	ask("note\t1\ton\t69\t1\t0")
	buf, _ = DecodeAudio(strings.TrimPrefix(ask("run\t1\t480")[0], "audio\t"))
	peak = 0
	for _, v := range buf {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	if peak < 0.75 || peak > 0.81 {
		t.Fatalf("after the restart the gain was not put back: peak %v", peak)
	}
}
