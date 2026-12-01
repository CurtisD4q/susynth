package audio

import (
	"sync"
	"time"
)

// Feed keeps live input coming into the engine at the pace it renders. A
// goroutine reads the source as sound arrives; the engine takes one block
// at a time as it renders. The engine renders a little ahead of what is
// heard and in bursts, so the feed holds some input in hand and gives
// silence rather than waiting when it runs short.
//
// How much it holds is the delay it adds, so it holds as little as this
// machine lets it: it starts at FeedTarget and, each time it runs short,
// holds a little more (up to FeedMax), settling just above what the
// engine's bursts need. When the input and output clocks drift apart, it
// drops the oldest input past a margin over what it means to hold.
type Feed struct {
	src Source

	mu     sync.Mutex
	buf    []float32
	target int // stereo samples to have in hand before giving any out
	primed bool
	short  int // blocks it had to fill with silence
	done   chan struct{}
}

const (
	ms = 48000 / 1000 * 2 // a millisecond, in stereo samples

	// FeedTarget is how much input the feed holds to begin with: 10 ms.
	FeedTarget = 10 * ms
	// FeedMax is the most it will come to hold: 80 ms.
	FeedMax = 80 * ms
	// feedStep is how much more it holds after running short, and
	// feedSlack how far past its target the input may pile up before the
	// oldest is dropped.
	feedStep  = 5 * ms
	feedSlack = 20 * ms
)

// NewFeed starts reading src.
func NewFeed(src Source) *Feed {
	f := &Feed{src: src, target: FeedTarget, done: make(chan struct{})}
	go f.read()
	return f
}

func (f *Feed) read() {
	defer close(f.done)
	buf := make([]float32, 480)
	for {
		n, err := f.src.Read(buf)
		if n > 0 {
			f.mu.Lock()
			f.buf = append(f.buf, buf[:n]...)
			if len(f.buf) > f.target+feedSlack {
				over := (len(f.buf) - f.target) &^ 1 // back to what it means to hold
				f.buf = append(f.buf[:0], f.buf[over:]...)
			}
			if len(f.buf) >= f.target {
				f.primed = true
			}
			f.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

// Take fills dst (interleaved stereo) with the next input, or silence
// where there is none yet.
func (f *Feed) Take(dst []float32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	if f.primed {
		n = copy(dst, f.buf) &^ 1
		f.buf = append(f.buf[:0], f.buf[n:]...)
		if n < len(dst) {
			f.short++
			f.primed = false // wait to have some in hand again,
			f.target = min(FeedMax, max(f.target+feedStep, len(dst)+feedStep))
			// and more of it: enough for a block this size
		}
	}
	clear(dst[n:])
}

// Short counts the blocks that had to be padded with silence.
func (f *Feed) Short() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.short
}

// Latency is how far behind the room the input is when the engine gets
// it: what the feed holds, and the source's own delay.
func (f *Feed) Latency() time.Duration {
	f.mu.Lock()
	held := f.target
	f.mu.Unlock()
	return time.Duration(held/2)*time.Second/48000 + f.src.Latency()
}

// Name is the source's name.
func (f *Feed) Name() string { return f.src.Name() }

// Close stops reading and closes the source.
func (f *Feed) Close() error {
	err := f.src.Close()
	<-f.done
	return err
}
