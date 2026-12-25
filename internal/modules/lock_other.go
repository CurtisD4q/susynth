//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package modules

import "errors"

// tryLock has no lock to take here: one process at a time is not made sure
// of, and nothing left behind is tidied.
func tryLock(string) (func(), error) { return nil, errors.New("no locks here") }
