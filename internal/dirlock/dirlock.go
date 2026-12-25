// Package dirlock lets one susynth at a time change what is in a folder,
// where a person may have two open.
package dirlock

import (
	"context"
	"errors"
	"time"
)

// ErrHeld is that another process has the folder's lock.
var ErrHeld = errors.New("another susynth is changing it")

// Wait takes the folder's lock, waiting for another that has it: for so
// long at most, or until ctx ends. An error that is neither ErrHeld nor
// ctx's is that the folder's disk has no locks (some network disks), or
// that it cannot be opened.
func Wait(ctx context.Context, dir string, most time.Duration) (unlock func(), err error) {
	for until := time.Now().Add(most); ; {
		unlock, err := Try(dir)
		if err == nil {
			return unlock, nil
		}
		if !errors.Is(err, ErrHeld) || time.Now().After(until) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Long is Wait for something that may take an hour, a download: it waits
// until ctx ends, and calls waiting once if another has the lock. With no
// lock to be had, it goes on without, and locked is false.
func Long(ctx context.Context, dir string, waiting func()) (unlock func(), locked bool, err error) {
	unlock, err = Try(dir)
	if errors.Is(err, ErrHeld) {
		waiting()
		unlock, err = Wait(ctx, dir, 24*time.Hour)
	}
	switch {
	case err == nil:
		return unlock, true, nil
	case ctx.Err() != nil || errors.Is(err, ErrHeld):
		return nil, false, err
	}
	return func() {}, false, nil
}

// Brief is Wait for something small that is to be done in any case: with
// no lock to be had in a second, it goes on without.
func Brief(dir string) (unlock func()) {
	unlock, err := Wait(context.Background(), dir, time.Second)
	if err != nil {
		return func() {}
	}
	return unlock
}
