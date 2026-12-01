package plugin

import (
	"errors"
	"fmt"
)

// Loader is one way of loading a plug-in: in the helper program, or, later,
// any other. Each in a Chain either loads it or says why not.
type Loader interface {
	Name() string
	Load(info Info) (Instance, error)
}

// Chain tries loaders in turn (the Chain of Responsibility) until one
// loads the plug-in. When none can, Load returns the built-in synth that
// stands in for it, so a set keeps playing.
type Chain []Loader

// Result is what Chain.Load gives: an instance, or a stand-in and the
// reasons each loader gave.
type Result struct {
	Instance Instance
	// StandIn is the built-in synth to play instead, when Instance is nil.
	// An effect has none: sound passes by it.
	StandIn string
	Err     error
}

// Load tries each loader in order.
func (c Chain) Load(info Info) Result {
	var errs []error
	for _, l := range c {
		in, err := l.Load(info)
		if err == nil && in != nil {
			return Result{Instance: in}
		}
		if err == nil {
			err = errors.New("gave nothing")
		}
		errs = append(errs, fmt.Errorf("%s: %w", l.Name(), err))
	}
	if len(errs) == 0 {
		errs = append(errs, ErrNoFormat)
	}
	return Result{StandIn: StandIn(info), Err: errors.Join(errs...)}
}

// StandIn is the built-in synth that plays in place of a plug-in that will
// not load: a plain, playable sound for an instrument, nothing for an
// effect.
func StandIn(info Info) string {
	if info.Kind == Instrument {
		return "prophet"
	}
	return ""
}
