package synth

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/synth/sfztest"
)

// A sample being read from disk does not hold up one that is already in
// memory: the audio thread starts samples while files are read on the side.
func TestReadingASampleDoesNotBlockOthers(t *testing.T) {
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(file)
	slow := &Sample{Name: "slow", path: filepath.Join(dir, "a3.wav")}
	ready := &Sample{Name: "ready", path: filepath.Join(dir, "a4.wav")}
	if err := ready.ensure(); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan bool), make(chan bool)
	readSample = func(p string) (*Sample, error) {
		started <- true
		<-release
		return readAudio(p)
	}
	defer func() { readSample = readAudio }()
	done := make(chan error)
	go func() { done <- slow.ensure() }()
	select { // the slow file is being read now
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the slow read never began")
	}
	quick := make(chan error)
	go func() { quick <- ready.ensure() }()
	select {
	case err := <-quick:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("a sample in memory waited for another to be read")
	}
	close(release)
	if err := <-done; err != nil || slow.Data == nil {
		t.Fatalf("the slow sample: %v", err)
	}
}
