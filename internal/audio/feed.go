package audio

import "sync"

// Feed keeps live input coming into the engine at the pace it renders. A
// goroutine reads the source as sound arrives; the engine takes one block
// at a time as it renders. The engine renders a little ahead of what is
// heard and in bursts, so the feed holds some input in hand (Target) and
// gives silence rather than waiting when it runs short. When the input
// and output clocks drift apart, it drops or repeats nothing audible: it
// lets the amount in hand drift between Target and twice that, and drops
// the oldest input past it.
type Feed struct {
	src Source

	mu     sync.Mutex
	buf    []float32
	primed bool
	short  int // blocks it had to fill with silence
	done   chan struct{}
}

// FeedTarget is how much input the feed holds before it starts giving it
// out, in stereo samples: 30 ms.
const FeedTarget = 48000 * 30 / 1000 * 2

// NewFeed starts reading src.
func NewFeed(src Source) *Feed {
	f := &Feed{src: src, done: make(chan struct{})}
	go f.read()
	return f
}

func (f *Feed) read() {
	defer close(f.done)
	buf := make([]float32, 960)
	for {
		n, err := f.src.Read(buf)
		if n > 0 {
			f.mu.Lock()
			f.buf = append(f.buf, buf[:n]...)
			if over := len(f.buf) - 2*FeedTarget - 4800; over > 0 {
				over += over & 1
				f.buf = append(f.buf[:0], f.buf[over:]...)
			}
			if len(f.buf) >= FeedTarget {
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
			f.primed = false // wait to have some in hand again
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

// Name is the source's name.
func (f *Feed) Name() string { return f.src.Name() }

// Close stops reading and closes the source.
func (f *Feed) Close() error {
	err := f.src.Close()
	<-f.done
	return err
}
