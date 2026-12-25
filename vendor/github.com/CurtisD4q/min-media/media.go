// Package media reads sound files: what a file holds (its format and
// length) without decoding it, and the whole sound as float samples. It
// reads WAV, FLAC, AIFF, MP3 and Ogg Vorbis, in pure Go; more formats are
// added as decoders with Use. It is the min-contracts media.Engine a program
// plugs into a module that shows or plays sound.
//
// Files are untrusted: every length is checked, a damaged file is an
// error and never a panic, and nothing larger than MaxBytes is decoded.
package media

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	cm "github.com/CurtisD4q/min-contracts/media"
)

// MaxBytes is the most sound data a decoder reads from one file: 1 GiB.
const MaxBytes = 1 << 30

// ErrTooLong is the error of Decode for a file with more sound in it than
// its decoder's Max.
var ErrTooLong = errors.New("too long")

// over reports whether n samples are more than a decoder's Max.
func over(n int64, max int) bool { return max > 0 && n > int64(max) }

// Engine reads sound files with its decoders.
type Engine struct {
	mu       sync.RWMutex
	decoders []cm.Decoder
}

// New returns an engine with the built-in decoders: WAV, FLAC, AIFF, MP3
// and Ogg Vorbis.
func New() *Engine { return NewMax(0) }

// NewMax is New for a program that holds no more than max samples of a
// file, all channels counted. One with more is ErrTooLong.
func NewMax(max int) *Engine {
	return &Engine{decoders: []cm.Decoder{WAV{Max: max}, FLAC{Max: max}, AIFF{Max: max}, MP3{Max: max}, Ogg{Max: max}}}
}

// open opens a file to be read, and nothing that is not a file.
func open(path string) (*os.File, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: %w: it is not a file", filepath.Base(path), cm.ErrUnsupported)
	}
	return os.Open(path)
}

// Use adds decoders. One whose Name is already there is skipped, never
// replaced; skipped lists their names.
func (e *Engine) Use(ds ...cm.Decoder) (skipped []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	have := map[string]bool{}
	for _, d := range e.decoders {
		have[d.Name()] = true
	}
	for _, d := range ds {
		if d == nil || have[d.Name()] {
			if d != nil {
				skipped = append(skipped, d.Name())
			}
			continue
		}
		have[d.Name()] = true
		e.decoders = append(e.decoders, d)
	}
	return skipped
}

// Decoders lists the decoders in the order they are tried.
func (e *Engine) Decoders() []cm.Decoder {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]cm.Decoder(nil), e.decoders...)
}

// For finds the decoder for a file name by its ending.
func (e *Engine) For(name string) (cm.Decoder, bool) {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return nil, false
	}
	for _, d := range e.Decoders() {
		for _, x := range d.Extensions() {
			if x == ext {
				return d, true
			}
		}
	}
	return nil, false
}

// Extensions lists every file ending the engine reads.
func (e *Engine) Extensions() []string {
	var out []string
	for _, d := range e.Decoders() {
		out = append(out, d.Extensions()...)
	}
	return out
}

// Info reads a file's header.
func (e *Engine) Info(path string) (cm.Info, error) {
	d, ok := e.For(path)
	if !ok {
		return cm.Info{}, fmt.Errorf("%s: %w", filepath.Base(path), cm.ErrUnsupported)
	}
	f, err := open(path)
	if err != nil {
		return cm.Info{}, err
	}
	defer f.Close()
	in, err := d.Info(f)
	if err != nil {
		return cm.Info{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return in, nil
}

// Load decodes a whole file.
func (e *Engine) Load(path string) (cm.Clip, error) {
	d, ok := e.For(path)
	if !ok {
		return cm.Clip{}, fmt.Errorf("%s: %w", filepath.Base(path), cm.ErrUnsupported)
	}
	f, err := open(path)
	if err != nil {
		return cm.Clip{}, err
	}
	defer f.Close()
	c, err := d.Decode(f)
	if err != nil {
		return cm.Clip{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return c, nil
}

// The engine is a contracts media.Engine, and its decoders are Decoders.
var (
	_ cm.Engine  = (*Engine)(nil)
	_ cm.Decoder = WAV{}
	_ cm.Decoder = FLAC{}
	_ cm.Decoder = AIFF{}
	_ cm.Decoder = MP3{}
	_ cm.Decoder = Ogg{}
)
