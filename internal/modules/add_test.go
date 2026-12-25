package modules

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/dirlock"
)

// version is a taps module of that version, in a folder of its own.
func version(t *testing.T, v string) string {
	t.Helper()
	m := taps()
	m.Version = v
	return write(t, filepath.Join(t.TempDir(), "taps"), m, tapsFiles)
}

// has holds the modules folder to one well module of that version and, on
// any system, nothing left beside it. "" is no module.
func has(t *testing.T, dir, v string) {
	t.Helper()
	got := List(dir)
	if v == "" && len(got) != 0 || v != "" && (len(got) != 1 || got[0].Err != nil || got[0].Version != v) {
		t.Errorf("the modules are %+v, and %q was to be there", got, v)
	}
	if untidy(dir) {
		ents, _ := os.ReadDir(dir)
		t.Errorf("left behind: %v", ents)
	}
}

// Stopped as it copies, an add leaves nothing, and a replacing leaves the
// module that was there.
func TestAddStopped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "modules")
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := AddContext(ctx, dir, version(t, "0.1.0"), false); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
	has(t, dir, "")
	if _, err := Add(dir, version(t, "0.1.0"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := AddContext(ctx, dir, version(t, "0.2.0"), true); !errors.Is(err, context.Canceled) {
		t.Errorf("a replacing stopped: %v", err)
	}
	has(t, dir, "0.1.0")
}

// Killed, it can clean nothing up: the next susynth does, and puts back a
// module whose place was left empty.
func TestTidyAfterAKill(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "modules")
	if Tidy(dir) != nil {
		t.Error("tidied a folder that is not there")
	}
	add := func(v string, replace bool) {
		t.Helper()
		if _, err := Add(dir, version(t, v), replace); err != nil {
			t.Fatal(err)
		}
	}
	halfCopied := func() {
		half := filepath.Join(dir, adding+"123")
		os.Mkdir(half, 0o700)
		os.WriteFile(filepath.Join(half, "reader.wasm"), []byte("\x00as"), 0o644)
	}
	add("0.1.0", false)
	// killed as it copied
	halfCopied()
	if back := Tidy(dir); back != nil {
		t.Errorf("put back %v", back)
	}
	has(t, dir, "0.1.0")
	// killed between the old one's going and the new one's coming
	halfCopied()
	os.Rename(filepath.Join(dir, "taps"), filepath.Join(dir, replaced+"taps"))
	if back := Tidy(dir); len(back) != 1 || back[0] != "taps" {
		t.Errorf("put back %v", back)
	}
	has(t, dir, "0.1.0")
	// the same, and the next thing done is to add: the module is there
	// again, and is not replaced unasked
	halfCopied()
	os.Rename(filepath.Join(dir, "taps"), filepath.Join(dir, replaced+"taps"))
	if _, err := Add(dir, version(t, "0.2.0"), false); !errors.Is(err, ErrExists) {
		t.Errorf("added over the module that was there: %v", err)
	}
	has(t, dir, "0.1.0")
	// killed with the new one in place and the old one not yet gone
	add("0.2.0", true)
	write(t, filepath.Join(dir, replaced+"taps"), taps(), tapsFiles)
	if back := Tidy(dir); back != nil {
		t.Errorf("put back %v over a newer one", back)
	}
	has(t, dir, "0.2.0")
	// and one taken away does not come back
	write(t, filepath.Join(dir, replaced+"taps"), taps(), tapsFiles)
	if err := Remove(dir, "taps"); err != nil {
		t.Error(err)
	}
	Tidy(dir)
	has(t, dir, "")
	// nothing is tidied under another susynth that is adding
	os.MkdirAll(filepath.Join(dir, adding+"456"), 0o755)
	unlock, err := dirlock.Try(dir)
	if err != nil {
		t.Skip("no locks here: ", err)
	}
	Tidy(dir)
	if !untidy(dir) {
		t.Error("what another susynth was adding is gone")
	}
	unlock()
	Tidy(dir)
	has(t, dir, "")
}

// One at a time: while another adds, an add waits; a susynth that never
// ends is not waited for for ever; and Ctrl+C ends the waiting.
func TestAddWaitsForAnother(t *testing.T) {
	dir := t.TempDir()
	unlock, err := dirlock.Try(dir)
	if err != nil {
		t.Skip("no locks here: ", err)
	}
	was := lockWait
	t.Cleanup(func() { lockWait = was })
	lockWait = 50 * time.Millisecond
	if _, err := Add(dir, version(t, "0.1.0"), false); !errors.Is(err, dirlock.ErrHeld) {
		t.Errorf("added under another's lock: %v", err)
	}
	lockWait = was
	ctx, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer stop()
	if _, err := AddContext(ctx, dir, version(t, "0.1.0"), false); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the waiting was not stopped: %v", err)
	}
	time.AfterFunc(50*time.Millisecond, unlock)
	if _, err := Add(dir, version(t, "0.1.0"), false); err != nil {
		t.Errorf("after the other had done: %v", err)
	}
	has(t, dir, "0.1.0")
}

// Of many adds at the same moment one adds and the others say there is one
// already; of many replacings each leaves a whole module.
func TestAddedAtTheSameMoment(t *testing.T) {
	for _, replace := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "modules")
		var wg sync.WaitGroup
		errs := make([]error, 8)
		for i := range errs {
			src := version(t, "0."+string(rune('1'+i))+".0")
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = Add(dir, src, replace)
			}()
		}
		wg.Wait()
		added := 0
		for _, err := range errs {
			if err == nil {
				added++
			} else if replace || !errors.Is(err, ErrExists) {
				t.Errorf("replace %v: %v", replace, err)
			}
		}
		if !replace && added != 1 {
			t.Errorf("%d of them say they added it", added)
		}
		if got := List(dir); len(got) != 1 || got[0].Err != nil {
			t.Errorf("replace %v left %+v", replace, got)
		}
		if untidy(dir) {
			t.Error("something was left behind")
		}
	}
}

// Where the modules folder cannot be written in, what is there stays, the
// removing of a module takes none of its files, and the answer names the
// folder.
func TestAFolderThatCannotBeWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder this user cannot write in")
	}
	dir := filepath.Join(t.TempDir(), "modules")
	if _, err := Add(dir, version(t, "0.1.0"), false); err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	want := "the modules folder " + dir + " cannot be written in: permission denied"
	if _, err := Add(dir, version(t, "0.2.0"), true); err == nil || err.Error() != want {
		t.Errorf("replace: %v", err)
	}
	if err := Remove(dir, "taps"); err == nil || err.Error() != want {
		t.Errorf("remove: %v", err)
	}
	has(t, dir, "0.1.0")
}

// A disk that fills as the new one is copied leaves the old one. The disk
// is stood in for by a limit on the size of a file, in a process of its
// own, which is the same fault to the copying: a write that is refused.
func TestADiskThatFills(t *testing.T) {
	if dir := os.Getenv("SUSYNTH_TEST_FULL"); dir != "" {
		_, err := Add(dir, os.Getenv("SUSYNTH_TEST_FROM"), true)
		if err == nil || !strings.HasPrefix(err.Error(), "reader.wasm could not be copied: ") {
			t.Errorf("onto a full disk: %v", err)
		}
		return
	}
	sh, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("needs bash's ulimit")
	}
	dir := filepath.Join(t.TempDir(), "modules")
	if _, err := Add(dir, version(t, "0.1.0"), false); err != nil {
		t.Fatal(err)
	}
	big := "\x00asm" + strings.Repeat("x", 3<<20)
	m := taps()
	m.Version, m.Files["reader"] = "0.2.0", File{Name: "reader.wasm", SHA256: sum(big)}
	src := write(t, filepath.Join(t.TempDir(), "taps"), m, map[string]string{"reader.wasm": big, "engine.wasm": "E"})
	cmd := exec.Command(sh, "-c", `trap "" XFSZ; ulimit -f 1024 && exec "$0" -test.run='^TestADiskThatFills$'`, os.Args[0])
	cmd.Env = append(os.Environ(), "SUSYNTH_TEST_FULL="+dir, "SUSYNTH_TEST_FROM="+src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	has(t, dir, "0.1.0")
}
