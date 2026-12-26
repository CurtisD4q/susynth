//go:build !windows

package export

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// slowTool stands in for ffmpeg: it begins the MP3, says so, and then takes
// its time.
func slowTool(t *testing.T) (ran string) {
	bin := t.TempDir()
	ran = filepath.Join(bin, "ran")
	tool := "#!/bin/sh\nfor a; do out=$a; done\necho begun > \"$out\"\n: > '" + ran + "'\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "ffmpeg"), []byte(tool), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return ran
}

// An MP3 is made of the whole sound at the end, which takes seconds for a
// long song. Stopped then, the tool is ended, neither of the two files is
// left, and a file that was there stays.
func TestAnMP3StoppedWhileItIsMadeLeavesNothing(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		ran := slowTool(t)
		dir := t.TempDir()
		out := filepath.Join(dir, "song.mp3")
		if err := os.WriteFile(out, []byte("the one before"), 0o644); err != nil {
			t.Fatal(err)
		}
		w, err := Create(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Write(make([]float32, 4410)); err != nil {
			t.Fatal(err)
		}
		go func() {
			for range 400 {
				if _, err := os.Stat(ran); err == nil {
					break
				}
				time.Sleep(25 * time.Millisecond)
			}
			syscall.Kill(os.Getpid(), sig)
		}()
		began := time.Now()
		if err := w.Close(); !errors.Is(err, ErrStopped) {
			t.Fatalf("%v: %v", sig, err)
		}
		if took := time.Since(began); took > 10*time.Second {
			t.Errorf("%v: the tool was not ended: %v", sig, took)
		}
		if b, _ := os.ReadFile(out); string(b) != "the one before" {
			t.Errorf("%v: the file that was there is gone", sig)
		}
		if all, _ := os.ReadDir(dir); len(all) != 1 {
			t.Errorf("%v: left behind: %v", sig, all)
		}
	}
}

// What is thrown away is not made into an MP3 first.
func TestAnMP3ThatIsNotKeptIsNotMade(t *testing.T) {
	ran := slowTool(t)
	dir := t.TempDir()
	w, err := Create(filepath.Join(dir, "song.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Write(make([]float32, 4410)); err != nil {
		t.Fatal(err)
	}
	w.Discard()
	if _, err := os.Stat(ran); err == nil {
		t.Error("the tool was run")
	}
	if all, _ := os.ReadDir(dir); len(all) != 0 {
		t.Errorf("left behind: %v", all)
	}
}
