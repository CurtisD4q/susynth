//go:build darwin

package audio

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Live input on macOS, through Core Audio's Audio Queue Services: a queue
// is asked for stereo float32 at 48 kHz from the default input, and hands
// back each buffer it has filled through a callback. The system converts
// from whatever the device records. It is called with purego, as the
// plug-in hosts are; no C is compiled.
//
// This was written from Apple's documentation and has not been run on a
// Mac: susynth-sonicpi is developed on Linux. macOS asks the person to allow the
// microphone the first time, for the terminal susynth-sonicpi runs in.

type asbd struct { // AudioStreamBasicDescription
	sampleRate       float64
	formatID         uint32
	formatFlags      uint32
	bytesPerPacket   uint32
	framesPerPacket  uint32
	bytesPerFrame    uint32
	channelsPerFrame uint32
	bitsPerChannel   uint32
	reserved         uint32
}

type aqBuffer struct { // the start of AudioQueueBuffer
	capacity uint32
	data     uintptr
	size     uint32
}

const (
	aqLPCM        = 0x6c70636d // 'lpcm'
	aqFloatPacked = 1 | 8      // kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked
	aqFrames      = 256        // frames a buffer: 5.3 ms
	aqBuffers     = 4
)

var (
	aqOnce  sync.Once
	aqErr   error
	aqCB    uintptr
	aqMu    sync.Mutex
	aqLive  = map[uintptr]*queueSource{} // by the queue's user data
	aqNext  uintptr
	aqNew   func(format *asbd, cb, user, runLoop, mode uintptr, flags uint32, out *uintptr) int32
	aqAlloc func(q uintptr, bytes uint32, out *uintptr) int32
	aqPut   func(q, buf uintptr, n uint32, desc uintptr) int32
	aqStart func(q, when uintptr) int32
	aqStop  func(q uintptr, now bool) int32
	aqFree  func(q uintptr, now bool) int32
)

func aqLoad() error {
	aqOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			aqErr = err
			return
		}
		purego.RegisterLibFunc(&aqNew, lib, "AudioQueueNewInput")
		purego.RegisterLibFunc(&aqAlloc, lib, "AudioQueueAllocateBuffer")
		purego.RegisterLibFunc(&aqPut, lib, "AudioQueueEnqueueBuffer")
		purego.RegisterLibFunc(&aqStart, lib, "AudioQueueStart")
		purego.RegisterLibFunc(&aqStop, lib, "AudioQueueStop")
		purego.RegisterLibFunc(&aqFree, lib, "AudioQueueDispose")
		// called on the queue's own thread with each filled buffer
		aqCB = purego.NewCallback(func(user, q, buf, when uintptr, packets uint32, desc uintptr) {
			aqMu.Lock()
			s := aqLive[user]
			aqMu.Unlock()
			if s == nil {
				return
			}
			b := (*aqBuffer)(*(*unsafe.Pointer)(unsafe.Pointer(&buf)))
			if n := int(b.size) / 4; n > 0 && b.data != 0 {
				s.q.put(unsafe.Slice((*float32)(*(*unsafe.Pointer)(unsafe.Pointer(&b.data))), n))
			}
			aqPut(q, buf, 0, 0) // back to be filled again
		})
	})
	return aqErr
}

type queueSource struct {
	q    *inQueue
	aq   uintptr
	id   uintptr
	once sync.Once
}

func systemInputName() string { return "coreaudio" }

func systemInputWorks() bool { return aqLoad() == nil }

func openSystemInput() (Source, error) {
	if err := aqLoad(); err != nil {
		return nil, err
	}
	s := &queueSource{q: newInQueue()}
	aqMu.Lock()
	aqNext++
	s.id = aqNext
	aqLive[s.id] = s
	aqMu.Unlock()
	format := asbd{sampleRate: 48000, formatID: aqLPCM, formatFlags: aqFloatPacked, bytesPerPacket: 8,
		framesPerPacket: 1, bytesPerFrame: 8, channelsPerFrame: 2, bitsPerChannel: 32}
	fail := func(what string, status int32) (Source, error) {
		s.Close()
		return nil, fmt.Errorf("Core Audio would not %s (status %d): is a microphone allowed for this terminal in System Settings, Privacy?", what, status)
	}
	if st := aqNew(&format, aqCB, s.id, 0, 0, 0, &s.aq); st != 0 {
		return fail("open the input", st)
	}
	for i := 0; i < aqBuffers; i++ {
		var buf uintptr
		if st := aqAlloc(s.aq, aqFrames*8, &buf); st != 0 {
			return fail("make a buffer", st)
		}
		if st := aqPut(s.aq, buf, 0, 0); st != 0 {
			return fail("queue a buffer", st)
		}
	}
	if st := aqStart(s.aq, 0); st != 0 {
		return fail("start recording", st)
	}
	return s, nil
}

func (s *queueSource) Name() string           { return "coreaudio" }
func (s *queueSource) Latency() time.Duration { return aqFrames * 2 * time.Second / 48000 }

func (s *queueSource) Read(frames []float32) (int, error) { return s.q.read(frames) }

func (s *queueSource) Close() error {
	s.once.Do(func() {
		if s.aq != 0 {
			aqStop(s.aq, true)
			aqFree(s.aq, true)
		}
		aqMu.Lock()
		delete(aqLive, s.id)
		aqMu.Unlock()
		s.q.close()
	})
	return nil
}
