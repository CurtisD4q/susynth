//go:build !windows

package recovery

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// errLocked means another open of the lock file holds it.
var errLocked = errors.New("recovery: locked")

// tryLock opens the lock file at path, creating it, and takes its lock
// without waiting. The lock lasts until the file is closed or the program
// ends, however it ends.
func tryLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() || !ownedByMe(fi) {
		f.Close()
		return nil, fmt.Errorf("recovery: %s is not a file of yours", path)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, errLocked
		}
		return nil, err
	}
	return f, nil
}

func ownedByMe(fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == geteuid()
}

// checkPrivateDir checks that dir is a real folder of this user's that no
// one else can open. One this user owns that is open to others is closed.
func checkPrivateDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("recovery: %s is not a folder", dir)
	}
	if !ownedByMe(fi) {
		return fmt.Errorf("recovery: %s belongs to another user", dir)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("recovery: %s can be opened by other users", dir)
		}
	}
	return nil
}
