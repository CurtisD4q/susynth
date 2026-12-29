package beside

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// Memory whose file another program can make shorter is a danger to whoever
// has it mapped: the pages that are cut off are gone, and to read one ends the
// program (SIGBUS). So on Linux the file is one with no name, in memory
// (memfd), sealed at the size it has: the system then refuses every program to
// change that. The other program opens it as this one's open file, under /proc.

const (
	mfdCloexec, mfdSealing                   = 1, 2
	fAddSeals, fGetSeals                     = 1033, 1034
	sealSeal, sealShrink, sealGrow, allSeals = 1, 2, 4, sealSeal | sealShrink | sealGrow
	sealWrite                                = 8
)

// memfdCreate is the number of the system's call for one, by processor; package
// syscall has none.
var memfdCreate = map[string]uintptr{"amd64": 319, "arm64": 279, "riscv64": 279, "loong64": 279, "386": 356, "arm": 385, "ppc64le": 360, "s390x": 350}[runtime.GOARCH]

// keepsSize reports whether f is sealed as sealed has it.
func keepsSize(f *os.File) bool { return has(f, allSeals) }

// unchanging reports whether f is sealed as sealAll has it.
func unchanging(f *os.File) bool { return has(f, allSeals|sealWrite) }

func has(f *os.File, seals uintptr) bool {
	there, _, e := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), fGetSeals, 0)
	return e == 0 && there&seals == seals
}

func seal(f *os.File, seals uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), fAddSeals, seals); e != 0 {
		return e
	}
	return nil
}

// sealAll has no program write to a file of unnamed's any more, nor change its size.
func sealAll(f *os.File) error { return seal(f, allSeals|sealWrite) }

// sealed is a file of size bytes that no program can make shorter or longer.
func sealed(name string, size int) (*os.File, error) {
	f, err := unnamed(name)
	if err != nil {
		return nil, err
	}
	if err = f.Truncate(int64(size)); err == nil {
		err = seal(f, allSeals)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// unnamed is a file in memory, empty and not sealed yet.
func unnamed(name string) (*os.File, error) {
	if memfdCreate == 0 {
		return nil, syscall.ENOSYS
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, err
	}
	fd, _, e := syscall.Syscall(memfdCreate, uintptr(unsafe.Pointer(n)), mfdCloexec|mfdSealing, 0)
	if e != 0 {
		return nil, e
	}
	f := os.NewFile(fd, fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), fd))
	if _, err := os.Stat(f.Name()); err != nil { // no /proc: the other program could not open it
		f.Close()
		return nil, err
	}
	return f, nil
}
