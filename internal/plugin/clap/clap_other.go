//go:build !((linux && (amd64 || arm64)) || darwin)

// Package clap hosts CLAP plug-ins. On this system it is not available
// yet: Open says so.
package clap

import (
	"errors"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// ErrUnsupported says CLAP hosting is not available on this system.
var ErrUnsupported = errors.New("clap: plug-ins are not supported on this system yet")

// Lib would be a loaded .clap file.
type Lib struct{ Path string }

// Instance would be a plug-in.
// Supported says whether CLAP plug-ins can be hosted on this system.
const Supported = false

type Instance struct{ plugin.Instance }

// Value would read a parameter.
func (in *Instance) Value(id uint32) (float64, bool) { return 0, false }

// Open says CLAP is not supported here.
func Open(path string) (*Lib, error) { return nil, ErrUnsupported }

// Plugins lists nothing.
func (l *Lib) Plugins() []plugin.Info { return nil }

// New says CLAP is not supported here.
func (l *Lib) New(id string) (*Instance, error) { return nil, ErrUnsupported }
