package beside

import (
	"fmt"
	"io"
	"os"
	"time"
)

// Given is memory that is handed to the other program filled, to be read and no more: what is in
// it does not change, whoever has it open.
type Given struct {
	Path string // names it; the other program has it with Read
	file *os.File
	temp bool // it is a file of a folder, to be removed
}

// Give makes size bytes, which fill writes, all of them. On Linux it is a file with no name, sealed:
// the system lets no program write to it or change its size, this one neither. Elsewhere
// it is a file that is this account's to read.
func Give(name string, size int, fill func(io.Writer) error) (*Given, error) {
	if !canShare {
		return nil, ErrNoShare
	}
	if size <= 0 || size > MaxRegion {
		return nil, fmt.Errorf("a shared region of %d bytes is not allowed", size)
	}
	name = clean(name)
	f, err := unnamed(name)
	g := &Given{file: f}
	if err != nil {
		if f, err = os.CreateTemp(shareDir(), name+"-*.shm"); err != nil {
			return nil, err
		}
		g.file, g.temp = f, true
	}
	g.Path = f.Name()
	w := &counted{w: f, left: size}
	if err = fill(w); err == nil && w.left != 0 {
		err = fmt.Errorf("%d bytes of the region were not written", w.left)
	}
	if err == nil {
		if g.temp {
			err = f.Chmod(0o400)
		} else {
			err = sealAll(f)
		}
	}
	if err != nil {
		g.Close()
		return nil, err
	}
	return g, nil
}

type counted struct {
	w    io.Writer
	left int
}

func (c *counted) Write(b []byte) (int, error) {
	if len(b) > c.left {
		return 0, fmt.Errorf("more is written than the region holds")
	}
	n, err := c.w.Write(b)
	c.left -= n
	return n, err
}

// Close lets it go, once the other program has read it or is gone. It is as if it were never there then.
func (g *Given) Close() error {
	err := g.file.Close()
	if g.temp {
		os.Remove(g.Path)
	}
	return err
}

// CloseLater is Close for one that the other program may be about to open: by
// the number that it has here, which is not to be another file's by then.
func (g *Given) CloseLater() { time.AfterFunc(lingers, func() { g.Close() }) }

// Read has use read the size bytes that the other program gave at path. They are there until it returns, and
// cannot be written to.
func Read(path string, size int, use func([]byte)) error {
	if !canShare {
		return ErrNoShare
	}
	if size <= 0 || size > MaxRegion {
		return fmt.Errorf("a shared region of %d bytes is not allowed", size)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil {
		return err
	} else if !fi.Mode().IsRegular() || fi.Size() != int64(size) {
		return fmt.Errorf("%s does not hold %d bytes", path, size)
	}
	if isProc(path) && !unchanging(f) {
		return fmt.Errorf("%s is no region of memory that was given", path)
	}
	data, err := mapRead(f, size)
	if err != nil {
		return err
	}
	defer unmap(data)
	use(data)
	return nil
}
