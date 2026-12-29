package beside

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unsafe"
)

// Memory two programs share: one makes a region (Share), tells the other
// its path, and both then read and write the same bytes with no copying
// between them. On Linux the region is a file with no name that no program can
// make shorter (sealed_linux.go), and its path is this program's open file.
// Where the system has none it is a file in the memory-backed folder (/dev/shm;
// the temporary folder elsewhere). It is mapped into both programs, and only
// this account can open it. The program that made it lets go of the file when
// it closes its Region, or as soon as the other has it open (Unlink), so that
// nothing is left if it ends without closing.

// ErrNoShare means this system has no shared memory here yet.
var ErrNoShare = errors.New("memory two programs share is not there on this system yet")

// MaxRegion is the largest region Share and Open will make: 64 MiB.
const MaxRegion = 64 << 20

// Region is a piece of shared memory.
type Region struct {
	Path string // names the region; the other program opens it with Open
	Data []byte // the shared bytes; not to be used after Close

	owner bool
	file  *os.File // the sealed file, until Unlink or Close
}

// lingers is how long a region's file is kept that was let go before the other
// program said it has it open: longer than that program is waited for.
const lingers = time.Minute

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
	name = clean(name)
	if f, err := sealed(name, size); err == nil {
		data, err := mapFile(f, size)
		if err != nil {
			f.Close()
			return nil, err
		}
		return &Region{Path: f.Name(), Data: data, owner: true, file: f}, nil
	}
	f, err := os.CreateTemp(shareDir(), name+"-*.shm") // made 0600: this account only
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
	if isProc(path) && !keepsSize(f) {
		return nil, fmt.Errorf("%s is no region of memory", path)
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
	if r.owner && r.file != nil {
		// the other program may be about to open it, by the number it has here:
		// that is not to be another file's by then
		r.owner = false
		time.AfterFunc(lingers, func() { r.file.Close() })
	} else if r.owner {
		if e := r.Unlink(); err == nil && !os.IsNotExist(e) {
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
	if r.file != nil {
		return r.file.Close()
	}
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

// clean is what of a name can be in a file's.
func clean(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return -1
	}, name)
}

// isProc reports whether a path is another program's open file.
func isProc(path string) bool { return strings.HasPrefix(path, "/proc/") }
