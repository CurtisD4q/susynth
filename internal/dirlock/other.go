//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package dirlock

import "errors"

// Try has no lock to take here: one process at a time is not made sure
// of, and nothing left behind is tidied.
func Try(string) (func(), error) { return nil, errNone }

// Share has none either.
func Share(string) (func(), error) { return nil, errNone }

var errNone = errors.New("no locks here")
