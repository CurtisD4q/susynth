package osc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
)

// Msg is one OSC message: an address and its arguments, each an int32,
// int64, float32, float64, string, []byte, bool or nil.
type Msg struct {
	Addr string
	Args []any
}

var errShort = errors.New("osc: message cut short")

// readStr reads a padded OSC string at b[p:] and returns it and where the
// next field starts.
func readStr(b []byte, p int) (string, int, error) {
	end := p
	for end < len(b) && b[end] != 0 {
		end++
	}
	if end >= len(b) {
		return "", 0, errShort
	}
	s := string(b[p:end])
	next := (end + 4) &^ 3
	if next > len(b) {
		next = len(b)
	}
	return s, next, nil
}

// Parse reads an OSC packet: a message, or a bundle of them (nested
// bundles too). The input is untrusted: a bad packet is an error, never a
// panic.
func Parse(b []byte) ([]Msg, error) { return parse(b, 0) }

func parse(b []byte, depth int) ([]Msg, error) {
	if depth > 8 {
		return nil, errors.New("osc: bundles nested too deep")
	}
	if len(b) >= 8 && string(b[:8]) == "#bundle\x00" {
		if len(b) < 16 {
			return nil, errShort
		}
		var out []Msg
		for p := 16; p < len(b); {
			if p+4 > len(b) {
				return nil, errShort
			}
			n := int(binary.BigEndian.Uint32(b[p:]))
			p += 4
			if n < 0 || n > len(b)-p {
				return nil, errShort
			}
			ms, err := parse(b[p:p+n], depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, ms...)
			p += n
		}
		return out, nil
	}
	addr, p, err := readStr(b, 0)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(addr, "/") {
		return nil, fmt.Errorf("osc: address %q does not start with /", addr)
	}
	m := Msg{Addr: addr}
	if p >= len(b) { // no type tags: an old-style message with no arguments
		return []Msg{m}, nil
	}
	tags, p, err := readStr(b, p)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(tags, ",") {
		return nil, errors.New("osc: no type tags")
	}
	need := func(n int) error {
		if p+n > len(b) {
			return errShort
		}
		return nil
	}
	for _, t := range tags[1:] {
		switch t {
		case 'i':
			if err := need(4); err != nil {
				return nil, err
			}
			m.Args = append(m.Args, int32(binary.BigEndian.Uint32(b[p:])))
			p += 4
		case 'f':
			if err := need(4); err != nil {
				return nil, err
			}
			m.Args = append(m.Args, math.Float32frombits(binary.BigEndian.Uint32(b[p:])))
			p += 4
		case 'h':
			if err := need(8); err != nil {
				return nil, err
			}
			m.Args = append(m.Args, int64(binary.BigEndian.Uint64(b[p:])))
			p += 8
		case 'd':
			if err := need(8); err != nil {
				return nil, err
			}
			m.Args = append(m.Args, math.Float64frombits(binary.BigEndian.Uint64(b[p:])))
			p += 8
		case 's', 'S':
			s, next, err := readStr(b, p)
			if err != nil {
				return nil, err
			}
			m.Args = append(m.Args, s)
			p = next
		case 'b':
			if err := need(4); err != nil {
				return nil, err
			}
			n := int(binary.BigEndian.Uint32(b[p:]))
			p += 4
			if n < 0 || n > len(b)-p {
				return nil, errShort
			}
			m.Args = append(m.Args, append([]byte(nil), b[p:p+n]...))
			p = (p + n + 3) &^ 3
		case 'T':
			m.Args = append(m.Args, true)
		case 'F':
			m.Args = append(m.Args, false)
		case 'N', 'I':
			m.Args = append(m.Args, nil)
		case 't':
			if err := need(8); err != nil {
				return nil, err
			}
			m.Args = append(m.Args, int64(binary.BigEndian.Uint64(b[p:])))
			p += 8
		case 'c', 'r', 'm':
			if err := need(4); err != nil {
				return nil, err
			}
			m.Args = append(m.Args, int32(binary.BigEndian.Uint32(b[p:])))
			p += 4
		default:
			return nil, fmt.Errorf("osc: type %q not known", t)
		}
	}
	return []Msg{m}, nil
}

// Typed encodes code's arguments ("i:3", "f:0.5", "s:text", "T:", "F:",
// "N:") as an OSC message for addr.
func Typed(addr string, args []string) []byte {
	b := str(nil, addr)
	tags := ","
	var payload []byte
	for _, a := range args {
		t, v, _ := strings.Cut(a, ":")
		switch t {
		case "i":
			var n int64
			fmt.Sscan(v, &n)
			tags += "i"
			payload = binary.BigEndian.AppendUint32(payload, uint32(int32(n)))
		case "f":
			var f float64
			fmt.Sscan(v, &f)
			tags += "f"
			payload = binary.BigEndian.AppendUint32(payload, math.Float32bits(float32(f)))
		case "T", "F", "N":
			tags += t
		default:
			tags += "s"
			payload = str(payload, v)
		}
	}
	return append(str(b, tags), payload...)
}

// Code is how Ruby takes an incoming argument: "i:3", "f:0.5", "s:text".
func Code(a any) string {
	switch v := a.(type) {
	case int32:
		return fmt.Sprintf("i:%d", v)
	case int64:
		return fmt.Sprintf("i:%d", v)
	case float32:
		return fmt.Sprintf("f:%g", v)
	case float64:
		return fmt.Sprintf("f:%g", v)
	case string:
		return "s:" + strings.NewReplacer("\t", " ", "\n", " ").Replace(v)
	case bool:
		if v {
			return "T:"
		}
		return "F:"
	case nil:
		return "N:"
	case []byte:
		return fmt.Sprintf("s:(%d bytes)", len(v))
	}
	return "N:"
}

// Sender is the output that sends the OSC messages code makes, each at the
// moment the music reaches it, to the host and port it names.
type Sender struct {
	mu    sync.Mutex
	conns map[string]net.Conn
	in    chan engine.Event
	done  chan struct{}
}

// NewSender starts a sender.
func NewSender() *Sender {
	s := &Sender{conns: map[string]net.Conn{}, in: make(chan engine.Event, 4096), done: make(chan struct{})}
	go s.loop()
	return s
}

func (s *Sender) loop() {
	defer close(s.done)
	for ev := range s.in {
		if d := time.Until(ev.At); d > 0 {
			time.Sleep(d) // events arrive in time order, each a little ahead
		}
		s.send(ev.To, ev.Data)
	}
}

func (s *Sender) send(to string, data []byte) {
	s.mu.Lock()
	c := s.conns[to]
	if c == nil {
		var err error
		if c, err = net.Dial("udp", to); err != nil {
			s.mu.Unlock()
			return
		}
		s.conns[to] = c
	}
	s.mu.Unlock()
	c.Write(data)
}

// Emit queues an OSC event without blocking; other events are ignored.
func (s *Sender) Emit(ev engine.Event) {
	if ev.Kind != engine.KindOSC {
		return
	}
	select {
	case s.in <- ev:
	default:
	}
}

// Close stops sending.
func (s *Sender) Close() error {
	close(s.in)
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		c.Close()
	}
	return nil
}

// Server listens for OSC on UDP and hands each message on.
type Server struct {
	conn *net.UDPConn
	done chan struct{}
}

// Listen starts listening on addr ("127.0.0.1:4560"). Each message comes
// to got with the sender's address ("127.0.0.1:53000"), from another
// goroutine.
func Listen(addr string, got func(from string, m Msg)) (*Server, error) {
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	c, err := net.ListenUDP("udp", ua)
	if err != nil {
		return nil, err
	}
	s := &Server{conn: c, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		buf := make([]byte, 65536)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			ms, err := Parse(buf[:n])
			if err != nil {
				continue
			}
			for _, m := range ms {
				got(from.String(), m)
			}
		}
	}()
	return s, nil
}

// Addr is where the server listens.
func (s *Server) Addr() string { return s.conn.LocalAddr().String() }

// Close stops listening.
func (s *Server) Close() error {
	err := s.conn.Close()
	<-s.done
	return err
}
