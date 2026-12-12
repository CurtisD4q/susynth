//go:build linux

package midi

import (
	"fmt"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The ALSA sequencer (/dev/snd/seq) is how Linux programs share MIDI
// devices: every keyboard, controller and MIDI program is a client with
// ports. susynth-sonicpi joins as a client with one input port and subscribes it
// to every port that can be read, so all devices play in at once, and to
// the system's announcements, so one plugged in later joins too. It is
// spoken to with ioctls, as alsa-lib does; no C is needed.

type seqClientInfo struct { // struct snd_seq_client_info, 188 bytes
	client int32
	typ    int32
	name   [64]byte
	_      [116]byte // filters, counts and reserved
}

type seqPortInfo struct { // struct snd_seq_port_info, 168 bytes on 64-bit
	addr       seqAddr
	name       [64]byte
	_          [2]byte
	capability uint32
	typ        uint32
	_          [20]byte // channels, voices, use counts
	_          uintptr  // kernel
	_          uint32   // flags
	_          [60]byte // time queue and reserved
}

type seqSubscribe struct { // struct snd_seq_port_subscribe, 80 bytes
	sender, dest seqAddr
	_            [76]byte
}

const (
	iocWrite = 1
	iocRead  = 2

	seqCapRead     = 1 << 0
	seqCapWrite    = 1 << 1
	seqCapSubsRead = 1 << 5
	seqCapSubsWr   = 1 << 6
	seqCapNoExport = 1 << 7

	seqTypeMIDI = 1 << 1
	seqTypeApp  = 1 << 20
)

func seqIoc(dir, nr, size uintptr) uintptr { return dir<<30 | size<<16 | 'S'<<8 | nr }

type seqIn struct {
	f    *os.File
	me   seqAddr
	got  func(port string, m Message)
	mu   sync.Mutex
	name map[seqAddr]string
	done chan struct{}
	once sync.Once
}

func (s *seqIn) ioctl(req uintptr, arg unsafe.Pointer) error {
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, s.f.Fd(), req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

// openSeq joins the sequencer and listens to every readable port.
func openSeq(got func(port string, m Message)) (*seqIn, error) {
	f, err := os.OpenFile("/dev/snd/seq", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	s := &seqIn{f: f, got: got, name: map[seqAddr]string{}, done: make(chan struct{})}
	fail := func(what string, err error) (*seqIn, error) {
		f.Close()
		return nil, fmt.Errorf("the ALSA sequencer: %s: %w", what, err)
	}
	var id int32
	if err := s.ioctl(seqIoc(iocRead, 0x01, 4), unsafe.Pointer(&id)); err != nil {
		return fail("joining", err)
	}
	ci := seqClientInfo{client: id, typ: 1}
	copy(ci.name[:], "susynth-sonicpi")
	if err := s.ioctl(seqIoc(iocWrite, 0x11, unsafe.Sizeof(ci)), unsafe.Pointer(&ci)); err != nil {
		return fail("naming", err)
	}
	pi := seqPortInfo{addr: seqAddr{client: uint8(id)}, capability: seqCapWrite | seqCapSubsWr, typ: seqTypeMIDI | seqTypeApp}
	copy(pi.name[:], "in")
	if err := s.ioctl(seqIoc(iocRead|iocWrite, 0x20, unsafe.Sizeof(pi)), unsafe.Pointer(&pi)); err != nil {
		return fail("making a port", err)
	}
	s.me = pi.addr
	s.subscribe(seqAddr{0, 1}) // System Announce: ports that come and go
	// every port there is now
	c := seqClientInfo{client: -1}
	for s.ioctl(seqIoc(iocRead|iocWrite, 0x51, unsafe.Sizeof(c)), unsafe.Pointer(&c)) == nil {
		if c.client == 0 || c.client == id {
			continue
		}
		p := seqPortInfo{addr: seqAddr{uint8(c.client), 255}}
		for s.ioctl(seqIoc(iocRead|iocWrite, 0x52, unsafe.Sizeof(p)), unsafe.Pointer(&p)) == nil {
			s.join(p, cString(c.name[:]))
		}
	}
	go s.read()
	return s, nil
}

func cString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func (s *seqIn) subscribe(from seqAddr) error {
	sub := seqSubscribe{sender: from, dest: s.me}
	return s.ioctl(seqIoc(iocWrite, 0x30, unsafe.Sizeof(sub)), unsafe.Pointer(&sub))
}

// join listens to a port, if it is one that can be read.
func (s *seqIn) join(p seqPortInfo, client string) {
	if p.capability&seqCapRead == 0 || p.capability&seqCapSubsRead == 0 || p.capability&seqCapNoExport != 0 {
		return
	}
	if s.subscribe(p.addr) != nil {
		return
	}
	s.mu.Lock()
	s.name[p.addr] = seqPortName(client, cString(p.name[:]))
	s.mu.Unlock()
}

// appeared looks up a port that has just been announced and joins it.
func (s *seqIn) appeared(a seqAddr) {
	if a.client == s.me.client || a.client == 0 {
		return
	}
	c := seqClientInfo{client: int32(a.client)}
	if s.ioctl(seqIoc(iocRead|iocWrite, 0x10, unsafe.Sizeof(c)), unsafe.Pointer(&c)) != nil {
		return
	}
	p := seqPortInfo{addr: a}
	if s.ioctl(seqIoc(iocRead|iocWrite, 0x22, unsafe.Sizeof(p)), unsafe.Pointer(&p)) != nil {
		return
	}
	s.join(p, cString(c.name[:]))
}

func (s *seqIn) read() {
	defer close(s.done)
	buf := make([]byte, seqEventSize*64)
	for {
		n, err := s.f.Read(buf)
		for i := 0; i+seqEventSize <= n; i += seqEventSize {
			from, m, about, started, exited := seqEvent(buf[i : i+seqEventSize])
			switch {
			case started:
				s.appeared(about)
			case exited:
				s.mu.Lock()
				delete(s.name, about)
				s.mu.Unlock()
			case m.Kind != "":
				s.mu.Lock()
				port := s.name[from]
				s.mu.Unlock()
				if port != "" {
					s.got(port, m)
				}
			}
		}
		if err != nil {
			return
		}
	}
}

// Ports are the devices being listened to.
func (s *seqIn) Ports() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.name))
	for _, n := range s.name {
		out = append(out, n)
	}
	return out
}

func (s *seqIn) Close() error {
	var err error
	s.once.Do(func() {
		err = s.f.Close()
		<-s.done
	})
	return err
}
