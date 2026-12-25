// Package wasmcache is where WebAssembly compiled to this computer's own
// code is kept, so that it is compiled once and not at every start. It is
// only a saving of time: what cannot be kept, or cannot be read again (the
// disk is full, the folder is not the person's to write, a file is cut
// short), is compiled and run without it.
package wasmcache

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/tetratelabs/wazero"
)

// With is cfg keeping what it compiles in dir; as it was where dir is ""
// or cannot be made.
func With(cfg wazero.RuntimeConfig, dir string) wazero.RuntimeConfig {
	if dir == "" {
		return cfg
	}
	cache, err := wazero.NewCompilationCacheWithDir(dir)
	if err != nil {
		return cfg
	}
	return cfg.WithCompilationCache(cache)
}

// Failed reports whether err, from starting a module, is the cache's and
// not the module's: the module is then to be started again without one.
func Failed(err error) bool {
	if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
		return true // a module is given no files: the only ones are the cache's
	}
	return err != nil && strings.Contains(err.Error(), "compilationcache:")
}
