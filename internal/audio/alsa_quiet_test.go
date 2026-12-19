package audio

import (
	"sync"

	"github.com/susynth/susynth-glicol/internal/pcm"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestDropConversions(t *testing.T) {
	for in, want := range map[string]string{
		"Unknown PCM %s":                 "Unknown PCM ",
		"cannot find card '%d'":          "cannot find card ''",
		"%s: %.*s at %-4li, 100%% done":  ":  at , 100% done",
		"function %s returned error: %s": "function  returned error: ",
		"no conversions":                 "no conversions",
		"ends with %":                    "ends with ",
	} {
		if got := dropConversions(in); got != want {
			t.Errorf("dropConversions(%q) = %q, want %q", in, got, want)
		}
	}
}

// Opening the native output where there is no sound card says so, in an
// error, and libasound writes nothing to standard error, which is the
// screen. It is run in a child, as oto has one context a process.
func TestNoSoundCardIsAnErrorAndPrintsNothing(t *testing.T) {
	if os.Getenv("SUSYNTH_ALSA_CHILD") != "" {
		if _, err := Open("native"); err != nil {
			os.Stdout.WriteString("error: " + err.Error() + "\n")
		} else {
			os.Stdout.WriteString("opened\n")
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestNoSoundCardIsAnErrorAndPrintsNothing$")
	cmd.Env = append(os.Environ(), "SUSYNTH_ALSA_CHILD=1", "PULSE_SERVER=unix:/nonexistent", "XDG_RUNTIME_DIR="+t.TempDir())
	var errOut strings.Builder
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %s %s", err, out, errOut.String())
	}
	got := string(out)
	if strings.Contains(got, "opened") {
		t.Skip("this machine has a sound card")
	}
	if !strings.Contains(got, "error: native audio: no sound device answered") {
		t.Fatalf("want an error, got %q", got)
	}
	if strings.Contains(errOut.String(), "ALSA lib") {
		t.Errorf("libasound printed to standard error:\n%s", errOut.String())
	}
	t.Log(strings.TrimSpace(got))
}

// A device that stops taking sound makes Write fail, after a while, where
// it waited for ever and stopped the playing with it.
func TestWriteGivesUpOnADeviceThatTakesNothing(t *testing.T) {
	old := nativeStuck
	nativeStuck = 100 * time.Millisecond
	t.Cleanup(func() { nativeStuck = old })
	s := newTestNativeSink()
	block := make([]float32, 2*480)
	start := time.Now()
	var err error
	for i := 0; i < 1000 && err == nil; i++ { // nothing reads: the queue fills
		err = s.Write(block)
	}
	if err == nil {
		t.Fatal("Write should fail once the device has taken nothing for a while")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("it took %v to give up", d)
	}
	t.Log(err)
}

func newTestNativeSink() *nativeSink {
	s := &nativeSink{enc: pcm.NewEncoder(pcm.Float32)}
	s.cond = sync.NewCond(&s.mu)
	return s
}
