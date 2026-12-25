package modhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/wasmcache"
)

// Coming is a module's reader on its way: its file is read and compiled
// while the module is still being checked, which takes as long as reading
// every file of it. Nothing of the file is run before Open is given a
// module that has been checked, and only where that names this file by its
// sha256.
type Coming struct {
	dir  string
	done chan struct{} // closed when what is below is set
	wasm []byte
	sum  string
	c    *compiled // nil: there is no such file, or it is not one to load
	drop sync.Once
}

// Soon begins on the reader of the module in dir. What is wrong with it is
// not said here: Open then loads it as if Soon had not been asked, and
// says it. Every Coming is given to Open, or dropped.
func Soon(dir string, o Options) *Coming {
	s := &Coming{dir: dir, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		var m modules.Manifest
		b, ok := plainFile(filepath.Join(dir, modules.ManifestFile), modules.MaxManifest)
		if !ok || json.Unmarshal(b, &m) != nil {
			return
		}
		f := m.Files["reader"]
		if f.SHA256 == "" || f.Name != filepath.Base(f.Name) {
			return
		}
		if s.wasm, ok = plainFile(filepath.Join(dir, f.Name), modules.MaxFile); !ok {
			return
		}
		sum := sha256.Sum256(s.wasm)
		if s.sum = hex.EncodeToString(sum[:]); s.sum == f.SHA256 {
			o.CacheDir = wasmcache.For(o.CacheDir, dir, s.sum)
			s.c = compile(context.Background(), s.wasm, o.bounded())
		}
	}()
	return s
}

// plainFile is a file whole, where it is a plain one and no larger than
// most.
func plainFile(path string, most int64) ([]byte, bool) {
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() > most {
		return nil, false
	}
	b, err := os.ReadFile(path)
	return b, err == nil && int64(len(b)) <= most
}

// take gives what was compiled, once, where it is the file that a module
// which has been checked names.
func (s *Coming) take(dir, role, sum string) (c *compiled, wasm []byte, ok bool) {
	if s == nil || role != "reader" || dir != s.dir || sum == "" {
		return nil, nil, false
	}
	<-s.done
	if s.c == nil || s.c.err != nil || s.sum != sum {
		return nil, nil, false
	}
	s.drop.Do(func() { c, wasm, ok = s.c, s.wasm, true })
	return c, wasm, ok
}

// Drop ends it, where Open has not taken it. It does not wait.
func (s *Coming) Drop() {
	s.drop.Do(func() {
		go func() {
			if <-s.done; s.c != nil {
				s.c.close()
			}
		}()
	})
}
