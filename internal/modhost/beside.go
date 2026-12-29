package modhost

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/wasmcache"
	"github.com/CurtisD4q/susynth/kit/langhelp"
)

// Copies is where copies of a language come from that its module runs in a
// helper, beside susynth: internal/langhost's Host.
type Copies interface {
	Open(cache string, most time.Duration) (*langhelp.Copy, error)
}

// OpenBeside is Open of a language that the module m runs in its helper. It is
// asked as a reader in the sandbox here is, with the same time to answer in,
// and what it answers is checked the same; it is the helper that shuts it in.
// m has been read and checked.
func OpenBeside(m modules.Module, from Copies, o Options) (*Reader, error) {
	o = o.bounded()
	// kept under the helper's sha256, which is another when anything of the
	// language is
	o.CacheDir = wasmcache.For(o.CacheDir, m.Dir, m.Files[modules.HelperRole(runtime.GOOS, runtime.GOARCH)].SHA256)
	r := &Reader{name: m.Name, wait: o.Answer}
	boot := func() (guest, error) {
		c, err := from.Open(o.CacheDir, o.Start)
		if err != nil {
			return nil, err
		}
		return &beside{from: from, o: o, c: c}, nil
	}
	fail := func(err error) (*Reader, error) {
		return nil, fmt.Errorf("the %s module's language is not loaded: %w", m.Name, err)
	}
	var err error
	began := time.Now()
	if r.guest, err = boot(); err != nil {
		if time.Since(began) >= o.Start {
			err = fmt.Errorf("it was not ready in %v: %w", o.Start, ErrSlow)
		}
		return fail(err)
	}
	if err := r.introduced(m.Manifest, true); err != nil {
		r.guest.shut()
		return fail(err)
	}
	if !o.Once {
		r.boot = boot
	}
	return r, nil
}

// beside is a copy of a language in its module's helper.
type beside struct {
	from Copies
	o    Options

	mu   sync.Mutex // held over nothing that waits
	c    *langhelp.Copy
	over bool
}

func (b *beside) quit() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.over = true
	b.c.Close() // which ends the question it is at
}

func (b *beside) shut() error {
	b.copyNow().Close()
	return nil
}

func (b *beside) copyNow() *langhelp.Copy {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.c
}

// put has c be the copy that is asked, and closes it if this has quit.
func (b *beside) put(c *langhelp.Copy) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.c = c; b.over {
		c.Close()
	}
}

func (b *beside) answer(question []byte, most time.Duration) ([]byte, error) {
	began := time.Now()
	out, err := b.copyNow().Ask(question, most)
	if err == nil || b.o.Once || !errors.Is(err, langhelp.ErrGone) || time.Since(began) >= most {
		return out, err
	}
	// the helper ended, and it was not this question that it took too long
	// over: it may have been another copy's, of a set that plays. This one is
	// asked once more, of a helper started again, before it is taken to be the
	// question's own doing
	c, err := b.from.Open(b.o.CacheDir, b.o.Start)
	if err != nil {
		return nil, err
	}
	b.put(c)
	return c.Ask(question, most)
}
