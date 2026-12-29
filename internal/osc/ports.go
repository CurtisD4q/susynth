package osc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/CurtisD4q/susynth/internal/dirlock"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// A port that a susynth takes OSC in on moves faders and knobs, and is not for sets to
// send to (Sets). So that every susynth here knows of it, there is a folder for the port,
// which whoever listens has a lock on: the lock goes with them, however they end.

func portDir(port int) string {
	return filepath.Join(paths.CacheDir(), "osc-in", strconv.Itoa(port))
}

// mark says that this program listens on a port, until unmark. Where that cannot be
// said (no folder can be made), it goes on without.
func mark(port int) (unmark func()) {
	dir, err := paths.Ensure(portDir(port))
	if err != nil {
		return func() {}
	}
	for until := time.Now().Add(time.Second); ; time.Sleep(5 * time.Millisecond) {
		unlock, err := dirlock.Share(dir)
		if err == nil {
			return unlock
		}
		if !errors.Is(err, dirlock.ErrHeld) || time.Now().After(until) { // held: it is being asked for
			return func() {}
		}
	}
}

// marked reports whether a susynth on this computer listens on a port.
func marked(port int) bool {
	dir := portDir(port)
	if _, err := os.Stat(dir); err != nil {
		return false
	}
	unlock, err := dirlock.Wait(context.Background(), dir, 0)
	if err == nil {
		unlock()
	}
	return err != nil
}
