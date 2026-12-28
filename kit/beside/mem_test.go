package beside

import (
	"fmt"
	"os"
	"runtime"
	"testing"
)

// Two that share a region see the same bytes, nobody can open it once its file
// is let go, and on Linux nobody can make it shorter: the pages that were cut
// off would end whoever reads them.
func TestARegionIsSharedAndKeepsItsSize(t *testing.T) {
	if !CanShare() {
		t.Skip("no shared memory here")
	}
	const size = 1 << 16
	a, err := Share("test it/", size)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Open(a.Path, size)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	a.Data[0], b.Data[size-1] = 7, 9
	if b.Data[0] != 7 || a.Data[size-1] != 9 {
		t.Error("they do not see the same bytes")
	}
	if _, err := Open(a.Path, size+1); err == nil {
		t.Error("it opens as more than it is")
	}
	if runtime.GOOS == "linux" {
		f, err := os.OpenFile(a.Path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		if f.Truncate(0) == nil || f.Truncate(2*size) == nil || os.Truncate(a.Path, size/2) == nil {
			t.Error("its size can be changed")
		}
		f.Close()
	}
	other, err := os.Create(t.TempDir() + "/a recording")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	other.Truncate(size)
	if runtime.GOOS == "linux" { // a number that is another file's by now
		if c, err := Open(fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), other.Fd()), size); err == nil {
			c.Close()
			t.Error("a file that is no region opens as one")
		}
	}
	path := a.Path
	if err := a.Unlink(); err != nil {
		t.Error(err)
	}
	if c, err := Open(path, size); err == nil {
		c.Close()
		t.Error("it opens though its file was let go")
	}
	if a.Data[size-1] != 9 {
		t.Error("the memory went with the file")
	}
	if err := a.Close(); err != nil {
		t.Error(err)
	}
}
