//go:build windows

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

// errSharingViolation is ERROR_SHARING_VIOLATION, which syscall does not
// name: the file is open elsewhere with no sharing.
const errSharingViolation syscall.Errno = 32

// tryLock opens the lock file at path, creating it, with no sharing: while
// it is open no one else can open it. That lasts until the file is closed
// or the program ends, however it ends.
func tryLock(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		if errors.Is(err, errSharingViolation) || errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
			return nil, errLocked
		}
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("recovery: %s is not a file", path)
	}
	return f, nil
}

// ownedByMe is true on Windows: the folder is in the person's own
// LocalAppData, which others cannot open.
func ownedByMe(fs.FileInfo) bool { return true }

// checkPrivateDir checks that dir is a real folder, not a link.
func checkPrivateDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("recovery: %s is not a folder", dir)
	}
	return nil
}
