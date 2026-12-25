//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package dirlock

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Try takes the lock of the folder dir, or says ErrHeld if another has
// it. The lock is on the folder itself, so that no file is left for it,
// and goes with the process that has it, however that ends. A network disk
// may lock only a file open for writing (NFS): there it is on one in the
// folder, which stays.
func Try(dir string) (unlock func(), err error) { return take(dir, syscall.LOCK_EX) }

// Share takes a lock of the folder dir that many may have at once, and
// none while another has Try's: for one that uses what is in it, and only
// asks that it stays. ErrHeld is that another has Try's now, or has taken
// the folder away meanwhile: ask again.
func Share(dir string) (unlock func(), err error) { return take(dir, syscall.LOCK_SH) }

func take(dir string, how int) (unlock func(), err error) {
	unlock, err = flock(how)(os.Open(dir))
	if err == nil || errors.Is(err, ErrHeld) {
		return unlock, err
	}
	return flock(how)(os.OpenFile(filepath.Join(dir, ".lock"), os.O_RDWR|os.O_CREATE, 0o644))
}

func flock(how int) func(*os.File, error) (func(), error) {
	return func(f *os.File, err error) (unlock func(), _ error) {
		if err != nil {
			return nil, err
		}
		for {
			err = syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
			if !errors.Is(err, syscall.EINTR) {
				break
			}
		}
		if errors.Is(err, syscall.EWOULDBLOCK) {
			err = ErrHeld
		}
		if err == nil && how == syscall.LOCK_SH && !still(f) {
			err = ErrHeld
		}
		if err != nil {
			f.Close()
			return nil, err
		}
		return func() { f.Close() }, nil
	}
}

// still reports whether f, opened a moment ago, is still what its name
// says.
func still(f *os.File) bool {
	was, err := f.Stat()
	if err != nil {
		return false
	}
	is, err := os.Stat(f.Name())
	return err == nil && os.SameFile(was, is)
}
