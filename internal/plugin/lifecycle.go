package plugin

import (
	"fmt"
	"sync"
)

// State is where a plug-in is in its life.
type State string

const (
	Found      State = "found"      // scanned, not loaded
	Loaded     State = "loaded"     // made, not yet running
	Active     State = "active"     // ready to make sound
	Playing    State = "playing"    // making sound
	Bypassed   State = "bypassed"   // loaded, but sound passes by it
	Crashed    State = "crashed"    // its helper ended unexpectedly
	Recovering State = "recovering" // being loaded again and put back as it was
	Closed     State = "closed"     // finished with
)

// moves are the allowed changes of state.
var moves = map[State][]State{
	Found:      {Loaded, Crashed, Closed},
	Loaded:     {Active, Crashed, Closed},
	Active:     {Playing, Bypassed, Loaded, Crashed, Closed},
	Playing:    {Active, Bypassed, Crashed, Closed},
	Bypassed:   {Active, Playing, Crashed, Closed},
	Crashed:    {Recovering, Closed},
	Recovering: {Active, Crashed, Closed},
	Closed:     {},
}

// CanMove says whether a plug-in may go from one state to another.
func CanMove(from, to State) bool {
	for _, s := range moves[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Sounding says whether a plug-in in this state makes its own sound. In
// every other state its notes go to a stand-in (see Chain).
func (s State) Sounding() bool { return s == Playing || s == Active }

// Lifecycle keeps one plug-in's state and refuses moves that are not
// allowed. Watchers hear every move, in order.
type Lifecycle struct {
	mu      sync.Mutex
	state   State
	watch   []func(from, to State)
	history []State
}

// NewLifecycle starts a lifecycle in Found.
func NewLifecycle() *Lifecycle { return &Lifecycle{state: Found, history: []State{Found}} }

// State is where it is now.
func (l *Lifecycle) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state
}

// Watch calls f after every move.
func (l *Lifecycle) Watch(f func(from, to State)) {
	l.mu.Lock()
	l.watch = append(l.watch, f)
	l.mu.Unlock()
}

// To moves to a new state, or says why it may not.
func (l *Lifecycle) To(next State) error {
	l.mu.Lock()
	from := l.state
	if !CanMove(from, next) {
		l.mu.Unlock()
		return fmt.Errorf("a plug-in cannot go from %s to %s", from, next)
	}
	l.state = next
	l.history = append(l.history, next)
	if len(l.history) > 64 {
		l.history = l.history[len(l.history)-64:]
	}
	watch := append([]func(from, to State){}, l.watch...)
	l.mu.Unlock()
	for _, f := range watch {
		f(from, next)
	}
	return nil
}

// History is the last states it went through, oldest first.
func (l *Lifecycle) History() []State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]State(nil), l.history...)
}
