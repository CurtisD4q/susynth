package engine

import (
	"slices"
	"sync"
	"time"
)

// The render holds the engine's lock while it makes a block. For a set
// that takes most of the processor that is most of the time, and a drawing
// of the screen asks for the lock several times over: a key typed took a
// tenth of a second and more to show. So what is drawn is asked for with
// Glance and GlanceLit, which do not wait for the render: where it has the
// lock, they give what they gave a moment ago. What acts on the answer asks
// Snapshot, which is always of now.

// staleMost is how old what a glance gives may be. A screen that moves is
// drawn again long before that.
const staleMost = 100 * time.Millisecond

// glance is what the screen was last given.
type glance struct {
	mu     sync.Mutex
	view   View
	viewAt time.Time
	lit    []LitLine
	litFor float64 // the window lit is for
	litAt  time.Time
}

// Glance is Snapshot for a drawing: of now, or while a set plays and the
// render has the lock, of up to staleMost ago.
func (e *Engine) Glance() View {
	g := &e.glanced
	g.mu.Lock()
	defer g.mu.Unlock()
	if !e.mu.TryLock() {
		if g.view.Playing && time.Since(g.viewAt) < staleMost {
			v := g.view
			v.Tracks = slices.Clone(v.Tracks) // the list is its taker's own
			return v
		}
		e.mu.Lock()
	}
	g.view, g.viewAt = e.view(), time.Now()
	e.mu.Unlock()
	v := g.view
	v.Tracks = slices.Clone(v.Tracks)
	return v
}

// GlanceLit is LitLines as Glance is Snapshot.
func (e *Engine) GlanceLit(window float64) []LitLine {
	g := &e.glanced
	g.mu.Lock()
	defer g.mu.Unlock()
	if !e.mu.TryLock() {
		if g.litFor == window && time.Since(g.litAt) < staleMost {
			return slices.Clone(g.lit)
		}
		e.mu.Lock()
	}
	g.lit, g.litFor, g.litAt = e.litLines(window), window, time.Now()
	e.mu.Unlock()
	return slices.Clone(g.lit)
}
