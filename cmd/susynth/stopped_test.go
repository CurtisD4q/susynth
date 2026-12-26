//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// A render that is stopped, with Ctrl+C, by kill or by its terminal being
// closed, takes away what it had
// written, and a file that was there stays.
func TestAStoppedRenderLeavesNothing(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		dir := t.TempDir()
		out := filepath.Join(dir, "song.wav")
		if err := os.WriteFile(out, []byte("the one before"), 0o644); err != nil {
			t.Fatal(err)
		}
		go func() {
			for range 400 { // once it writes: before that nothing catches the signal
				if there, _ := filepath.Glob(filepath.Join(dir, ".export-*")); len(there) > 0 {
					time.Sleep(300 * time.Millisecond)
					break
				}
				time.Sleep(25 * time.Millisecond)
			}
			syscall.Kill(os.Getpid(), sig)
		}()
		_, _, _, err := renderTo(engine.New(), "s.glicol", "o: saw 110 >> mul 0.1", out, 3600, nil)
		if !errors.Is(err, errStopped) {
			t.Fatalf("%v: %v", sig, err)
		}
		if b, _ := os.ReadFile(out); string(b) != "the one before" {
			t.Errorf("%v: the file that was there is gone", sig)
		}
		if all, _ := os.ReadDir(dir); len(all) != 1 {
			t.Errorf("%v: left behind: %v", sig, all)
		}
	}
}
