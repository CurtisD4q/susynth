// Package shm is memory two programs share: one makes a region, tells the
// other its path, and both then read and write the same bytes with no
// copying in between. It is how a program hands sound (or anything else
// large and frequent) to a helper program without squeezing it through a
// pipe.
//
// The region is a file in the system's memory-backed folder (/dev/shm on
// Linux; the temporary folder elsewhere), mapped into both programs. Only
// this account can open it. The program that made it removes the file when
// it closes its Region, or sooner with Unlink, once the other has opened
// it, so that a crash leaves nothing behind.
//
// Sharing memory gives no order to who writes when: the two programs agree
// that between themselves (a line on a pipe saying "your turn" is enough).
package shm

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"
)

// ErrUnsupported means this system has no shared memory here yet; callers
// fall back to another way of passing data.
var ErrUnsupported = errors.New("shared memory is not supported on this system")

// MaxSize is the largest region Create and Open will make: 1 GiB.
const MaxSize = 1 << 30

// Region is a piece of shared memory.
type Region struct {
	// Path names the region; the other program opens it with Open.
	Path string
	// Data is the shared bytes. It must not be used after Close.
	Data []byte

	owner bool
}

// Supported reports whether Create and Open work on this system.
func Supported() bool { return supported }

// Dir is the folder regions are made in.
func Dir() string {
	if fi, err := os.Stat("/dev/shm"); err == nil && fi.IsDir() {
		return "/dev/shm"
	}
	return os.TempDir()
}

// Create makes a zeroed region of size bytes. name becomes the start of
// its file name (letters, digits, '-' and '_'; anything else is dropped).
func Create(name string, size int) (*Region, error) {
	if !supported {
		return nil, ErrUnsupported
	}
	if size <= 0 || size > MaxSize {
		return nil, fmt.Errorf("shm: a region of %d bytes is not allowed", size)
	}
	f, err := os.CreateTemp(Dir(), clean(name)+"-*.shm") // made 0600: this account only
	if err != nil {
		return nil, fmt.Errorf("shm: %w", err)
	}
	defer f.Close()
	if err := f.Truncate(int64(size)); err != nil {
		os.Remove(f.Name())
		return nil, fmt.Errorf("shm: %w", err)
	}
	data, err := mapFile(f, size)
	if err != nil {
		os.Remove(f.Name())
		return nil, fmt.Errorf("shm: %w", err)
	}
	return &Region{Path: f.Name(), Data: data, owner: true}, nil
}

// Open maps a region another program made. size must be no more than the
// region holds.
func Open(path string, size int) (*Region, error) {
	if !supported {
		return nil, ErrUnsupported
	}
	if size <= 0 || size > MaxSize {
		return nil, fmt.Errorf("shm: a region of %d bytes is not allowed", size)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("shm: %w", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("shm: %w", err)
	}
	if !fi.Mode().IsRegular() || fi.Size() < int64(size) {
		return nil, fmt.Errorf("shm: %s does not hold %d bytes", path, size)
	}
	data, err := mapFile(f, size)
	if err != nil {
		return nil, fmt.Errorf("shm: %w", err)
	}
	return &Region{Path: path, Data: data}, nil
}

// Close lets go of the memory. The program that made the region also
// removes its file. Closing twice is fine.
func (r *Region) Close() error {
	if r == nil || r.Data == nil {
		return nil
	}
	err := unmap(r.Data)
	r.Data = nil
	if r.owner {
		if e := os.Remove(r.Path); err == nil && !os.IsNotExist(e) {
			err = e
		}
	}
	return err
}

// Float32s views b as float32 values in this machine's byte order, with no
// copy: writes to one show in the other. Both programs are on one machine,
// so the byte order always matches. Spare bytes at the end are left out.
func Float32s(b []byte) []float32 {
	if len(b) < 4 {
		return nil
	}
	return unsafe.Slice((*float32)(unsafe.Pointer(&b[0])), len(b)/4)
}

// Unlink removes the region's name now, while both programs keep the
// memory: call it once the other program has opened the region, and no
// file is left behind even if both crash. After it, nothing new can Open
// the region.
func (r *Region) Unlink() error {
	if r == nil || !r.owner {
		return nil
	}
	r.owner = false
	return os.Remove(r.Path)
}

func clean(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "region"
	}
	return b.String()
}
