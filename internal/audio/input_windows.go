//go:build windows

package audio

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Live input on Windows, through the wave-in device (winmm): the default
// recording device is opened for 16-bit stereo at 48 kHz, which Windows
// converts to from whatever the device records, and a handful of short
// buffers go round: each is read when Windows marks it done, and handed
// straight back. No callback is used; a goroutine looks every millisecond
// or so.
//
// This was written from Microsoft's documentation and has not been run on
// Windows: susynth-sonicpi is developed on Linux.

type waveFormat struct { // WAVEFORMATEX
	tag           uint16
	channels      uint16
	rate          uint32
	bytesPerSec   uint32
	blockAlign    uint16
	bitsPerSample uint16
	size          uint16
}

type waveHdr struct { // WAVEHDR
	data     uintptr
	length   uint32
	recorded uint32
	user     uintptr
	flags    uint32
	loops    uint32
	next     uintptr
	reserved uintptr
}

const (
	waveMapper  = 0xFFFFFFFF
	whdrDone    = 1
	waveFrames  = 256 // frames a buffer: 5.3 ms
	waveBuffers = 6
)

var (
	winmm          = windows.NewLazySystemDLL("winmm.dll")
	waveInOpen     = winmm.NewProc("waveInOpen")
	waveInPrepare  = winmm.NewProc("waveInPrepareHeader")
	waveInAdd      = winmm.NewProc("waveInAddBuffer")
	waveInStart    = winmm.NewProc("waveInStart")
	waveInReset    = winmm.NewProc("waveInReset")
	waveInClose    = winmm.NewProc("waveInClose")
	waveInDevCount = winmm.NewProc("waveInGetNumDevs")
)

type waveSource struct {
	q    *inQueue
	h    uintptr
	hdrs [waveBuffers]waveHdr
	bufs [waveBuffers][]int16
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

func systemInputName() string { return "wavein" }

func systemInputWorks() bool {
	if winmm.Load() != nil {
		return false
	}
	n, _, _ := waveInDevCount.Call()
	return n > 0
}

func openSystemInput() (Source, error) {
	if err := winmm.Load(); err != nil {
		return nil, err
	}
	s := &waveSource{q: newInQueue(), stop: make(chan struct{}), done: make(chan struct{})}
	format := waveFormat{tag: 1, channels: 2, rate: 48000, bytesPerSec: 48000 * 4, blockAlign: 4, bitsPerSample: 16}
	if r, _, _ := waveInOpen.Call(uintptr(unsafe.Pointer(&s.h)), waveMapper, uintptr(unsafe.Pointer(&format)), 0, 0, 0); r != 0 {
		return nil, fmt.Errorf("Windows would not open a recording device (error %d): is one plugged in and allowed in Settings, Privacy, Microphone?", r)
	}
	for i := range s.hdrs {
		s.bufs[i] = make([]int16, waveFrames*2)
		s.hdrs[i] = waveHdr{data: uintptr(unsafe.Pointer(&s.bufs[i][0])), length: waveFrames * 4}
		waveInPrepare.Call(s.h, uintptr(unsafe.Pointer(&s.hdrs[i])), unsafe.Sizeof(s.hdrs[i]))
		waveInAdd.Call(s.h, uintptr(unsafe.Pointer(&s.hdrs[i])), unsafe.Sizeof(s.hdrs[i]))
	}
	if r, _, _ := waveInStart.Call(s.h); r != 0 {
		waveInClose.Call(s.h)
		return nil, fmt.Errorf("Windows would not start recording (error %d)", r)
	}
	go s.loop()
	return s, nil
}

// loop hands on each buffer Windows has filled, in the order they were
// queued, and queues it again.
func (s *waveSource) loop() {
	defer close(s.done)
	out := make([]float32, waveFrames*2)
	next := 0
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		h := &s.hdrs[next]
		if h.flags&whdrDone == 0 {
			time.Sleep(time.Millisecond)
			continue
		}
		n := int(h.recorded) / 2
		for i := 0; i < n && i < len(out); i++ {
			out[i] = float32(s.bufs[next][i]) / 32768
		}
		s.q.put(out[:n&^1])
		h.flags &^= whdrDone
		h.recorded = 0
		waveInAdd.Call(s.h, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
		next = (next + 1) % waveBuffers
	}
}

func (s *waveSource) Name() string           { return "wavein" }
func (s *waveSource) Latency() time.Duration { return waveFrames * 2 * time.Second / 48000 }

func (s *waveSource) Read(frames []float32) (int, error) { return s.q.read(frames) }

func (s *waveSource) Close() error {
	s.once.Do(func() {
		close(s.stop)
		<-s.done
		waveInReset.Call(s.h)
		waveInClose.Call(s.h)
		s.q.close()
	})
	return nil
}
