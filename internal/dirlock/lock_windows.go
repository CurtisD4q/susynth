package dirlock

import (
	"errors"
	"path/filepath"
	"syscall"
)

const (
	sharingViolation  = syscall.Errno(32)
	deleteOnClose     = 0x04000000
	deleteAccessRight = 0x00010000
)

// Try takes the lock of the folder dir, or says ErrHeld if another has
// it. Windows has no lock of a folder: it is a file opened for one process
// alone, which goes when that process closes it, or ends.
func Try(dir string) (unlock func(), err error) {
	name, err := syscall.UTF16PtrFromString(filepath.Join(dir, ".lock"))
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_WRITE|deleteAccessRight, 0, nil,
		syscall.CREATE_ALWAYS, syscall.FILE_ATTRIBUTE_HIDDEN|deleteOnClose, 0)
	if errors.Is(err, sharingViolation) {
		return nil, ErrHeld
	}
	if err != nil {
		return nil, err
	}
	return func() { syscall.CloseHandle(h) }, nil
}
