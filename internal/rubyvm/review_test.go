package rubyvm

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Code that runs other code (run_code) which has a syntax error says so,
// once: the code before it played once, not again under the trace.
func TestBadRunCodeRunsOnce(t *testing.T) {
	v := vm(t)
	evs, other := run(t, v, "play 60\nrun_code \"play 61 +\"\nplay 62\n", 0.2)
	if len(evs) != 1 {
		t.Errorf("%d notes, want 1 (the one before run_code): %v", len(evs), evs)
	}
	errs := 0
	for _, m := range other {
		if m.Kind() == "err" {
			errs++
			if !strings.Contains(strings.Join(m, " "), "SyntaxError") {
				t.Errorf("error %v, want a SyntaxError", m)
			}
		}
	}
	if errs != 1 {
		t.Errorf("%d errors, want 1", errs)
	}
}

// run_code's code that cannot be armed (it evaluates strings) is traced
// while it runs: a loop in it that never sleeps stops just that loop, as
// one in the buffer does, and Ruby is not restarted.
func TestUnarmedRunCodeIsGuarded(t *testing.T) {
	v := vm(t)
	code := "live_loop :a do\n  run_code \"x = ev\" + \"al('1')\\nloop do\\n  x += 1\\nend\"\n  sleep 1\nend\n" +
		"live_loop :beat do\n  play 60\n  sleep 0.5\nend\n"
	// a run id of its own: one a test before marked traced would guard it
	// the old way, and prove nothing
	if _, err := v.StopAll(); err != nil {
		t.Fatal(err)
	}
	m1, err := v.Run(9001, 0, 0, code)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := v.Advance(1.2)
	if err != nil {
		t.Fatalf("Advance: %v (the loop in run_code was not stopped)", err)
	}
	var evs, other []Msg
	for _, m := range append(m1, m2...) {
		if m.Kind() == "ev" {
			evs = append(evs, m)
		} else {
			other = append(other, m)
		}
	}
	v.StopAll()
	stopped := false
	for _, m := range other {
		if m.Kind() == "err" && strings.Contains(strings.Join(m, " "), "did not sleep") {
			stopped = true
		}
	}
	if !stopped {
		t.Errorf("the loop in run_code was not stopped: %v", other)
	}
	if len(evs) < 2 {
		t.Errorf(":beat played %d notes, want it to go on", len(evs))
	}
}

// Close waits for the snapshot the Ruby took to reach the disk: a command
// that stops as soon as Ruby has started (susynth-sonicpi warm) leaves it behind.
func TestCloseLeavesTheSnapshotOnDisk(t *testing.T) {
	if !snapshotsOn() {
		t.Skip("SUSYNTH_SONICPI_SNAPSHOT=off")
	}
	vm(t) // compiled
	snapMu.Lock()
	was, wasLoaded := snap, snapLoaded
	snap, snapLoaded = nil, true // the long way, then a snapshot
	snapMu.Unlock()
	t.Cleanup(func() {
		snapMu.Lock()
		snap, snapLoaded = was, wasLoaded
		snapMu.Unlock()
	})
	dir := t.TempDir()
	v := Start(dir)
	select {
	case <-v.Ready():
	case <-time.After(5 * time.Minute):
		t.Fatal("Ruby did not start")
	}
	if err := v.Err(); err != nil {
		t.Fatal(err)
	}
	v.Close()
	if _, err := os.Stat(snapshotPath(dir, snapshotKey())); err != nil {
		t.Fatalf("no snapshot on disk after Close: %v", err)
	}
}
