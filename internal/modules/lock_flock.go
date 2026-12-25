//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package modules

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// tryLock takes the lock of the folder dir, or says errHeld if another has
// it. The lock is on the folder itself, so that no file is left for it,
// and goes with the process that has it, however that ends. A network disk
// may lock only a file open for writing (NFS): there it is on one in the
// folder, which stays.
func tryLock(dir string) (unlock func(), err error) {
	unlock, err = flock(os.Open(dir))
	if err == nil || errors.Is(err, errHeld) {
		return unlock, err
	}
	return flock(os.OpenFile(filepath.Join(dir, ".lock"), os.O_RDWR|os.O_CREATE, 0o644))
}

func flock(f *os.File, err error) (unlock func(), _ error) {
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errHeld
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
