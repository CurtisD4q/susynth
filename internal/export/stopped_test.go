//go:build !windows

package export

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// A render that is mastered goes through its sound again when all of it is
// there, to set its loudness, and for a long song that takes as long as the
// render did. Stopped at any block of it, nothing is left beside the file,
// and the file that was there stays.
func TestAMasteredRenderStoppedLeavesNothing(t *testing.T) {
	sound := make([]float32, 2*4800)
	for i := range sound {
		sound[i] = float32(i%200)/400 - 0.25
	}
	const blocks = 200
	// how many blocks the sound is asked to stop after, counted from the
	// render's first: those past the render's own are of the mastering
	for _, kind := range []string{".wav", ".flac"} {
		for _, at := range []int{0, 1, blocks / 2, blocks, blocks + 1, 2 * blocks, 3 * blocks} {
			dir := t.TempDir()
			out := filepath.Join(dir, "song"+kind)
			if err := os.WriteFile(out, []byte("the one before"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, stop := context.WithCancel(context.Background())
			n := 0
			passed := func() { // a block has gone by, of the render or of the mastering
				if n++; n > at {
					stop()
				}
			}
			watched := &countedCtx{Context: ctx, each: passed}
			_, err := WriteTagged(watched, out, &Target{LUFS: -14, PeakDB: -1}, Tags{}, func(write func([]float32) error) error {
				for range blocks {
					if err := write(sound); err != nil {
						return err
					}
				}
				return nil
			})
			stop()
			if !errors.Is(err, ErrStopped) {
				t.Fatalf("%s, stopped after %d blocks: %v", kind, at, err)
			}
			if b, _ := os.ReadFile(out); string(b) != "the one before" {
				t.Errorf("%s, stopped after %d blocks: the file that was there is gone", kind, at)
			}
			if all, _ := os.ReadDir(dir); len(all) != 1 {
				t.Errorf("%s, stopped after %d blocks: left behind: %v", kind, at, all)
			}
		}
	}
}

// countedCtx is a context that is asked at every block whether the render
// is stopped, and counts the asking.
type countedCtx struct {
	context.Context
	each func()
}

func (c *countedCtx) Err() error {
	err := c.Context.Err()
	c.each()
	return err
}

// An MP3 of a render that is stopped by who asked for it, and not by a
// signal (the editor closing), is ended as it is made, and nothing is left.
func TestAnMP3StoppedByItsRenderLeavesNothing(t *testing.T) {
	ran := slowTool(t)
	dir := t.TempDir()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go func() {
		for range 400 {
			if _, err := os.Stat(ran); err == nil {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		stop()
	}()
	began := time.Now()
	_, err := WriteTagged(ctx, filepath.Join(dir, "song.mp3"), nil, Tags{}, func(write func([]float32) error) error {
		return write(make([]float32, 4410))
	})
	if !errors.Is(err, ErrStopped) || time.Since(began) > 10*time.Second {
		t.Errorf("%v, after %v", err, time.Since(began))
	}
	if all, _ := os.ReadDir(dir); len(all) != 0 {
		t.Errorf("left behind: %v", all)
	}
}

// What a render left behind when it was ended with no time to clear up is
// taken away by the next render into that folder: an hour old, and of no
// program that is running. What is newer, or of a running program, or no
// hidden file of a render, stays.
func TestWhatARenderLeftIsTakenAwayByTheNext(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	gone := 0
	for pid := 4_000_000; pid < 4_100_000 && gone == 0; pid += 7919 { // a number no program has
		if !running(pid) {
			gone = pid
		}
	}
	if gone == 0 {
		t.Skip("no number was found that no program has")
	}
	files := map[string]bool{ // whether it is to stay
		fmt.Sprintf(".export-%d-abc.wav", gone):         false,
		fmt.Sprintf(".export-%d-1f3e5a7b9c.flac", gone): false,
		fmt.Sprintf(".export-%d-123.mp3", gone):         false,
		fmt.Sprintf(".export-%d-123.wav", gone):         false, // the sound an MP3 is made from
		fmt.Sprintf(".master-%d-123.f32", gone):         false,
		".export-378921465.wav":                         false, // as 2.0.1 and older named them
		".master-1942644492.f32":                        false,
		fmt.Sprintf(".export-%d-abc.wav", os.Getpid()):  true,
		fmt.Sprintf(".master-%d-9.f32", os.Getppid()):   true,
		fmt.Sprintf(".export-%d-new.wav", gone):         true, // no name of ours, and written within the hour
		fmt.Sprintf(".export-%d-aaa.wav.new", gone):     true,
		fmt.Sprintf(".export-%d-fe.wav", gone):          true, // ours, and written within the hour
		"song.wav":                                      true,
		".exported.wav":                                 true,
		fmt.Sprintf(".export-%d-folder", gone):          true,
		// a person's own files, which only begin as ours do
		".master-key":                            true,
		".master-notes.md":                       true,
		".master-2.wav":                          true,
		".master-12.f32.bak":                     true,
		".export-list.txt":                       true,
		".export-settings.json":                  true,
		".export-2024-12-01.csv":                 true,
		".export-2024.wav.txt":                   true,
		fmt.Sprintf(".export-%d-abc.txt", gone):  true,
		fmt.Sprintf(".export-%d-xyz.wav", gone):  true,
		fmt.Sprintf(".export-%d-abc.wav~", gone): true,
		fmt.Sprintf("x.export-%d-abc.wav", gone): true,
		fmt.Sprintf(".Export-%d-abc.wav", gone):  true,
		fmt.Sprintf(".master-%d-abc.f32", gone):  true,
		fmt.Sprintf(".master-%d-12.wav", gone):   true,
		fmt.Sprintf(".export-%d-12.wav\n", gone): true,
	}
	for name := range files {
		p := filepath.Join(dir, name)
		if strings.HasSuffix(name, "folder") {
			os.Mkdir(p, 0o755)
		} else if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(name, "new") && !strings.HasSuffix(name, "-fe.wav") {
			os.Chtimes(p, old, old)
		}
	}
	w, err := Create(filepath.Join(dir, "next.wav"))
	if err != nil {
		t.Fatal(err)
	}
	w.Discard()
	for name, stays := range files {
		if _, err := os.Lstat(filepath.Join(dir, name)); (err == nil) != stays {
			t.Errorf("%s: there %v, want %v", name, err == nil, stays)
		}
	}
}

// The folder a render goes into is read as it is named: signs in its name
// are no pattern, so that what lies in another folder is never touched, and
// what a render left in this one is found.
func TestTheFolderIsReadAsItIsNamed(t *testing.T) {
	gone := 0
	for pid := 4_000_000; pid < 4_100_000 && gone == 0; pid += 7919 {
		if !running(pid) {
			gone = pid
		}
	}
	if gone == 0 {
		t.Skip("no number was found that no program has")
	}
	old := time.Now().Add(-2 * time.Hour)
	left := fmt.Sprintf(".export-%d-abc.wav", gone)
	for into, beside := range map[string][]string{
		"mix [ab]": {"mix a", "mix b"},
		"what?":    {"whatX"},
		"all*":     {"all of it", "all"},
		`back\[a]`: {"back[a]", "backa"},
	} {
		top := t.TempDir()
		for _, dir := range append([]string{into}, beside...) {
			if err := os.Mkdir(filepath.Join(top, dir), 0o755); err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(top, dir, left)
			if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			os.Chtimes(p, old, old)
		}
		w, err := Create(filepath.Join(top, into, "next.wav"))
		if err != nil {
			t.Fatal(err)
		}
		w.Discard()
		if _, err := os.Lstat(filepath.Join(top, into, left)); err == nil {
			t.Errorf("%q: what a render left in it is still there", into)
		}
		for _, dir := range beside {
			if _, err := os.Lstat(filepath.Join(top, dir, left)); err != nil {
				t.Errorf("a render into %q took a file out of %q", into, dir)
			}
		}
	}
}
