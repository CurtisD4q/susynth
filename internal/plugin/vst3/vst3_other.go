//go:build !(linux && (amd64 || arm64))

// Package vst3 hosts VST3 plug-ins. On this system it cannot yet: it is
// written for 64-bit Linux so far.
package vst3

import (
	"errors"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// Supported says whether VST3 plug-ins can be hosted on this system.
const Supported = false

// ErrUnsupported means VST3 hosting is not available on this system.
var ErrUnsupported = errors.New("vst3: not supported on this system yet")

// Lib is one loaded .vst3.
type Lib struct{}

// Instance is one running plug-in.
type Instance struct{ plugin.Instance }

// Open says VST3 is not supported here.
func Open(path string) (*Lib, error) { return nil, ErrUnsupported }

// Plugins lists nothing.
func (l *Lib) Plugins() []plugin.Info { return nil }

// New says VST3 is not supported here.
func (l *Lib) New(id string) (*Instance, error) { return nil, ErrUnsupported }

// Close does nothing.
func (l *Lib) Close() error { return nil }
