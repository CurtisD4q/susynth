//go:build linux && (amd64 || arm64)

package audio

import (
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ALSA's library (libasound, which oto loads for the native output when no
// PulseAudio server answers) prints each error it meets to the process's
// standard error, which is the terminal the screen is drawn on: a sound
// card that is not there wrote a page of "ALSA lib …" lines over the
// screen. quietALSA gives libasound an error handler that keeps the last
// message instead, before oto loads it (a second dlopen of a library is
// the same library, so the handler is the one oto's calls meet).

var (
	quietOnce sync.Once
	alsaMu    sync.Mutex
	alsaLast  string // the last thing libasound said
)

func quietALSA() {
	quietOnce.Do(func() {
		var h uintptr
		for _, name := range []string{"libasound.so.2", "libasound.so"} {
			if lib, err := purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err == nil {
				h = lib
				break
			}
		}
		if h == 0 {
			return // no libasound: oto says so, and nothing prints
		}
		sym, err := purego.Dlsym(h, "snd_lib_error_set_handler")
		if err != nil {
			return
		}
		// void handler(const char *file, int line, const char *function,
		// int err, const char *fmt, ...): the arguments fmt names are not
		// read (each would have to be taken as fmt says, and one misread is
		// a crash), so what is kept is the message with them left out.
		cb := purego.NewCallback(func(file *byte, line int32, function *byte, errno int32, format *byte) {
			msg := strings.Join(strings.Fields(dropConversions(cString(format))), " ")
			if msg == "" {
				return
			}
			alsaMu.Lock()
			alsaLast = msg
			alsaMu.Unlock()
		})
		purego.SyscallN(sym, cb)
	})
}

// alsaSaid is the last thing libasound said, and forgets it.
func alsaSaid() string {
	alsaMu.Lock()
	defer alsaMu.Unlock()
	s := alsaLast
	alsaLast = ""
	return s
}

// cString is a C string as a Go string (nil: "").
func cString(p *byte) string {
	if p == nil {
		return ""
	}
	var b []byte
	for i := uintptr(0); i < 1024; i++ {
		c := *(*byte)(unsafe.Add(unsafe.Pointer(p), i))
		if c == 0 {
			break
		}
		b = append(b, c)
	}
	return string(b)
}
