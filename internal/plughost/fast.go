package plughost

import (
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/CurtisD4q/min-sys/shm"
)

// After the two blocks of sound, the shared memory holds three words: the
// number of the last block the helper finished, how it went, and how many
// frames late the plug-in's sound comes out (which a plug-in may find out
// only after it has played a little).
const (
	ackBytes = 64 // room kept after the sound for the words

	ackOK      = 0
	ackRefused = 1
)

// memSize is the shared memory for blocks of up to frames: a block, a
// sidechain block after it, and the answer's words.
func memSize(frames int) int { return 16*frames + ackBytes }

// ackWords are the answer's words in a region for blocks of up to frames,
// or nil where the region has no room for them.
func ackWords(m *shm.Region, frames int) (done, status, late *uint32) {
	if m == nil || len(m.Data) < 16*frames+12 {
		return nil, nil, nil
	}
	at := func(i int) *uint32 { return (*uint32)(unsafe.Pointer(&m.Data[16*frames+4*i])) }
	return at(0), at(1), at(2)
}

// fastField is what a tick line ends with when its answer is to come by
// the shared words: q and the block's number.
func fastField(seq uint32) string { return "\tq" + strconv.FormatUint(uint64(seq), 10) }

// fastSeq is the block's number from a tick line's fields, if it has one.
func fastSeq(f []string) (uint32, bool) {
	if len(f) < 5 || f[0] != "tick" {
		return 0, false
	}
	for _, x := range f[4:] {
		if n, ok := strings.CutPrefix(x, "q"); ok {
			if v, err := strconv.ParseUint(n, 10, 32); err == nil {
				return uint32(v), true
			}
		}
	}
	return 0, false
}

// finish is the helper's side: block seq is done, and went as status.
func finish(done, status *uint32, seq, how uint32) {
	atomic.StoreUint32(status, how)
	atomic.StoreUint32(done, seq)
	wordWake(done)
}

// await is susynth-sonicpi's side: it waits until the helper has finished block
// seq, until the time is up, or until gone says the helper has died. It
// reports whether the block is done, and how it went.
func await(done, status *uint32, seq uint32, until time.Time, gone *atomic.Bool) (finished bool, how uint32) {
	for {
		d := atomic.LoadUint32(done)
		if d == seq {
			return true, atomic.LoadUint32(status)
		}
		left := time.Until(until)
		if left <= 0 || gone.Load() {
			return false, 0
		}
		// in short sleeps, so a helper that dies is noticed
		wordWait(done, d, min(left, 20*time.Millisecond))
	}
}
