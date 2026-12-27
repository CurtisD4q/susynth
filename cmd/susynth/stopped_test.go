//go:build !windows

package main

import (
	"context"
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

// A command that an agent calls off is told to stop as Ctrl+C tells it, and
// so has the time to take away what it has written: it is not ended
// outright, which nothing can catch.
func TestACommandCalledOffIsToldToStop(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "self")
	told := filepath.Join(dir, "told")
	script := "#!/bin/sh\ntrap ': > \"" + told + "\"; exit 1' INT\n: > \"" + filepath.Join(dir, "began") + "\"\nwhile :; do sleep 0.05; done\n"
	if err := os.WriteFile(self, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &songDir{path: dir, self: self}
	ctx, off := context.WithCancel(context.Background())
	defer off()
	go func() {
		for range 400 {
			if _, err := os.Stat(filepath.Join(dir, "began")); err == nil {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		off()
	}()
	began := time.Now()
	if _, failed := d.run(ctx, "render"); !failed {
		t.Error("called off, it is said to have gone well")
	}
	if _, err := os.Stat(told); err != nil || time.Since(began) > 4*time.Second {
		t.Errorf("it was not told to stop (%v), or was waited for until it was ended: %v", err, time.Since(began))
	}
}
