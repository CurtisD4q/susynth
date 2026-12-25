package beside

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"
)

// Memory two programs share: one makes a region (Share), tells the other
// its path, and both then read and write the same bytes with no copying
// between them. The region is a file in the system's memory-backed folder
// (/dev/shm on Linux; the temporary folder elsewhere), mapped into both
// programs, which only this account can open. The program that made it
// removes the file when it closes its Region, or as soon as the other has
// it open (Unlink), so that nothing is left if it ends without closing.

// ErrNoShare means this system has no shared memory here yet.
var ErrNoShare = errors.New("memory two programs share is not there on this system yet")

// MaxRegion is the largest region Share and Open will make: 64 MiB.
const MaxRegion = 64 << 20

// Region is a piece of shared memory.
type Region struct {
	Path string // names the region; the other program opens it with Open
	Data []byte // the shared bytes; not to be used after Close

	owner bool
}

// CanShare reports whether Share and Open work on this system.
func CanShare() bool { return canShare }

func shareDir() string {
	if fi, err := os.Stat("/dev/shm"); err == nil && fi.IsDir() {
		return "/dev/shm"
	}
	return os.TempDir()
}

// Share makes a zeroed region of size bytes. name starts its file's name
// (letters, digits, - and _; anything else is dropped).
func Share(name string, size int) (*Region, error) {
	if !canShare {
		return nil, ErrNoShare
	}
	if size <= 0 || size > MaxRegion {
		return nil, fmt.Errorf("a shared region of %d bytes is not allowed", size)
	}
	var clean strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			clean.WriteRune(r)
		}
	}
	f, err := os.CreateTemp(shareDir(), clean.String()+"-*.shm") // made 0600: this account only
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := f.Truncate(int64(size)); err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	data, err := mapFile(f, size)
	if err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	return &Region{Path: f.Name(), Data: data, owner: true}, nil
}

// Open maps a region another program made. size is no more than the
// region holds.
func Open(path string, size int) (*Region, error) {
	if !canShare {
		return nil, ErrNoShare
	}
	if size <= 0 || size > MaxRegion {
		return nil, fmt.Errorf("a shared region of %d bytes is not allowed", size)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() < int64(size) {
		return nil, fmt.Errorf("%s does not hold %d bytes", path, size)
	}
	data, err := mapFile(f, size)
	if err != nil {
		return nil, err
	}
	return &Region{Path: path, Data: data}, nil
}

// Close lets go of the memory; the program that made the region also
// removes its file. Closing twice is fine.
func (r *Region) Close() error {
	if r == nil || r.Data == nil {
		return nil
	}
	err := unmap(r.Data)
	r.Data = nil
	if r.owner {
		r.owner = false
		if e := os.Remove(r.Path); err == nil && !os.IsNotExist(e) {
			err = e
		}
	}
	return err
}

// Unlink removes the region's file and keeps the memory, which both
// programs go on sharing until they let it go or end. Call it once the
// other program has opened the region: nobody can from then on.
func (r *Region) Unlink() error {
	if r == nil || !r.owner {
		return nil
	}
	r.owner = false
	return os.Remove(r.Path)
}

// Float32s is b seen as float32 values in this machine's byte order, with
// no copy: writes to one show in the other. Both programs are on one
// machine, so the byte order always matches.
func Float32s(b []byte) []float32 {
	if len(b) < 4 {
		return nil
	}
	return unsafe.Slice((*float32)(unsafe.Pointer(&b[0])), len(b)/4)
}
