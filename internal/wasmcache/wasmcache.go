// Package wasmcache is where WebAssembly compiled to this computer's own
// code is kept, so that it is compiled once and not at every start. It is
// only a saving of time: what cannot be kept, or cannot be read again (the
// disk is full, the folder is not the person's to write, a file is cut
// short), is compiled and run without it.
//
// wazero names what it keeps by hashes of its own. So that it is known
// whose each file is, a module's file is compiled into a folder that has
// the file's sha256 as its name (For), with a note in it of the module it
// is from. Whoever uses the folder has a shared lock on it, which ends with
// the process. Tidy takes away a folder that no module needs now and that
// nobody has: never one because it is old.
package wasmcache

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
)

// With is cfg keeping what it compiles in dir; as it was where dir is ""
// or cannot be made.
func With(cfg wazero.RuntimeConfig, dir string) wazero.RuntimeConfig {
	if dir == "" {
		return cfg
	}
	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		var cache wazero.CompilationCache
		if cache, err = wazero.NewCompilationCacheWithDir(dir); err == nil {
			return cfg.WithCompilationCache(cache)
		}
	}
	note(err)
	return cfg
}

// Failed reports whether err, from starting a module, is the cache's and
// not the module's: the module is then to be started again without one.
func Failed(err error) bool {
	if pe := (*fs.PathError)(nil); errors.As(err, &pe) || err != nil && strings.Contains(err.Error(), "compilationcache:") {
		note(err) // a module is given no files: the only ones are the cache's
		return true
	}
	return false
}

var (
	mu    sync.Mutex
	first error
)

// ErrDamaged is Lost's reason where what was kept cannot be read again, and
// could not be taken away either (Mended): it stays so until it is deleted.
var ErrDamaged = errors.New("a file kept there is damaged")

func note(err error) {
	if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
		err = pe.Err // "permission denied", without the name of a file that means nothing to a person
	} else if strings.Contains(err.Error(), "compilationcache:") {
		err = ErrDamaged
	} else if i := strings.LastIndex(err.Error(), ": "); i >= 0 {
		err = errors.New(err.Error()[i+2:]) // wazero gives a folder's PathError as text
	}
	mu.Lock()
	defer mu.Unlock()
	if first == nil {
		first = err
	}
}

// Lost is why something this program compiled could not be kept, or was
// kept and could not be read again: the first such reason since it
// started. nil: there was none.
func Lost() error {
	mu.Lock()
	defer mu.Unlock()
	return first
}
