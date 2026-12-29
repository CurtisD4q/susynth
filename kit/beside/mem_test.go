package beside

import (
	"bytes"
	"fmt"
	"io"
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

// What is given is read as it was written, and nobody changes it: not who has it, and not who gave it.
func TestWhatIsGivenIsReadAndNoMore(t *testing.T) {
	if !CanShare() {
		t.Skip("no shared memory here")
	}
	want := bytes.Repeat([]byte("sound "), 5000)
	write := func(b []byte) func(io.Writer) error {
		return func(w io.Writer) error { _, err := w.Write(b); return err }
	}
	g, err := Give("given", len(want), write(want))
	if err != nil {
		t.Fatal(err)
	}
	read := func(size int) (got []byte, err error) {
		err = Read(g.Path, size, func(b []byte) { got = bytes.Clone(b) })
		return got, err
	}
	if got, err := read(len(want)); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%d bytes are read of %d: %v", len(got), len(want), err)
	}
	for _, size := range []int{0, 1, len(want) + 1, MaxRegion + 1} {
		if _, err := read(size); err == nil {
			t.Errorf("%d bytes are read of %d", size, len(want))
		}
	}
	if f, err := os.OpenFile(g.Path, os.O_RDWR, 0); err == nil {
		if _, err := f.Write([]byte("x")); err == nil || f.Truncate(1) == nil {
			t.Error("it can be changed")
		}
		if b, err := mapFile(f, len(want)); err == nil {
			unmap(b)
			t.Error("it can be had to write to")
		}
		f.Close()
	}
	if runtime.GOOS == "linux" {
		if a, err := Share("shared", 4096); err != nil || Read(a.Path, 4096, func([]byte) {}) == nil {
			t.Errorf("what can be written to is read as given: %v", err)
		}
	}
	path := g.Path
	g.Close()
	if err := Read(path, len(want), func([]byte) {}); err == nil {
		t.Error("it is read though it was let go")
	}
	for _, b := range [][]byte{want[1:], append(want, 0)} {
		if g, err := Give("given", len(want), write(b)); err == nil {
			g.Close()
			t.Errorf("%d bytes are taken for %d", len(b), len(want))
		}
	}
}
