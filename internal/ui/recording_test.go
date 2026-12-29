//go:build unix

package ui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// aStuckRecording is a recording to a pipe that nobody reads: what takes it in takes some, and then
// nothing until read is called. It cannot go back in a pipe to write the header, and so fails then.
func aStuckRecording(t *testing.T, a *App) (read func()) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "take.wav")
	if err := syscall.Mkfifo(file, 0o600); err != nil {
		t.Skip(err)
	}
	r, err := os.OpenFile(file, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	if err := a.eng.StartRecording(file); err != nil {
		t.Fatal(err)
	}
	a.recFile = file
	for range 300 {
		a.eng.Render(480)
	}
	return func() { go io.Copy(io.Discard, r) }
}

// A recording that is stopped as the disk is slow is not said to be saved: the screen goes on, and says that it is being
// written, then that the disk does not answer, and at last what came of it.
func TestARecordingOnASlowDiskIsSaidToBeWritten(t *testing.T) {
	a := testApp()
	read := aStuckRecording(t, a)
	began := time.Now()
	a.toggleRecord()
	if took := time.Since(began); took > savedAtOnce+time.Second || !strings.Contains(a.status, "take.wav is still being written") || a.statusErr {
		t.Errorf("stopped, after %v it says %q", took, a.status)
	}
	if a.eng.Snapshot().Recording || len(a.saving) != 1 {
		t.Fatalf("it records on, or %d are being saved", len(a.saving))
	}
	a.pollRecording()
	a.saving[0].since = time.Now().Add(-2 * noAnswer)
	a.pollRecording()
	if !strings.Contains(a.status, "take.wav is not saved yet: the disk does not answer") {
		t.Errorf("it says %q", a.status)
	}
	a.status = ""
	if a.pollRecording(); a.status != "" {
		t.Errorf("it says again %q", a.status)
	}
	read()
	for end := time.Now().Add(10 * time.Second); len(a.saving) > 0; time.Sleep(time.Millisecond) {
		if a.pollRecording(); time.Now().After(end) {
			t.Fatal("it is never done")
		}
	}
	if !strings.Contains(a.status, "recording stopped: ") {
		t.Errorf("at last it says %q", a.status)
	}
}

// As susynth ends, a disk that does nothing is waited for no longer than so long, and that is said;
// one that is slow and goes on is.
func TestSusynthEndsThoughTheDiskDoesNot(t *testing.T) {
	a := testApp()
	read := aStuckRecording(t, a)
	d := a.eng.EndRecording()
	var out bytes.Buffer
	began := time.Now()
	finishRecordings([]*engine.Ending{nil, d, d}, &out)
	if took := time.Since(began); took < noAnswer || took > 3*noAnswer || strings.Count(out.String(), "the disk does not answer") != 1 {
		t.Errorf("after %v it says %q", took, out.String())
	}
	read()
	out.Reset()
	if finishRecordings([]*engine.Ending{d}, &out); !strings.Contains(out.String(), "was not kept whole") {
		t.Errorf("it says %q", out.String())
	}
}

func TestWhatIsSaidOfAGap(t *testing.T) {
	if s := gapSays(engine.Gap{At: 65 * engine.SampleRate, Frames: 12.25 * engine.SampleRate}); s != "the disk was too slow: the recording is silent for 12.2 s from 1:05" {
		t.Error(s)
	}
}
