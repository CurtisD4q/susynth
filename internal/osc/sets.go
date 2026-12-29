package osc

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sort"
	"syscall"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// linkPort is Ableton Link's: another way to a susynth, and to other programs in time with it.
const linkPort = 20808

// Rules say where what sets send may go.
type Rules struct {
	// On is that OSC may go anywhere at all. A set may be somebody else's, and a program
	// that listens on this computer may do as it is told: so it is off until the person turns it on.
	On bool
	// Allowed is an address that OSC may go to beside this computer: a number, and never a
	// name, so that none is looked up (not valid: none is).
	Allowed netip.Addr
	// Ports are those of this computer that susynth is set to take OSC in on.
	Ports []int
	// MIDI is that there is a MIDI output. What sends to it is another output (midi.Out).
	MIDI bool
	// Say tells the person something about the line of the set that did it.
	Say func(line int, text string)
}

// Sets is an engine.Output that sends the OSC that sets send themselves, each message at its
// moment, and says what does not go, and why. A set may be somebody else's: it reaches this
// computer and the one address the person allows, and nothing of susynth's own.
type Sets struct {
	rules Rules
	in    chan engine.Event
	quit  chan struct{}
	done  chan struct{}

	said  map[string]bool // since the last stop
	off   bool            // that it is off has been said since
	ports map[int]looked
	conns map[bool]*net.UDPConn // to this computer, by whether the address is IPv6
	other *net.UDPConn          // to the allowed address,
	at    netip.AddrPort        // and where that is
}

type looked struct {
	at     time.Time
	marked bool
}

// OpenSets begins to send. No socket is opened until a set sends.
func OpenSets(r Rules) *Sets {
	s := &Sets{rules: r, in: make(chan engine.Event, 4096), quit: make(chan struct{}), done: make(chan struct{}),
		said: map[string]bool{}, ports: map[int]looked{}, conns: map[bool]*net.UDPConn{}}
	go s.loop()
	return s
}

// Emit queues an event without blocking.
func (s *Sets) Emit(ev engine.Event) {
	if ev.Kind != engine.KindSent && ev.Kind != engine.KindPanic {
		return
	}
	select {
	case s.in <- ev:
	default:
	}
}

// Close stops sending. What has not gone does not go.
func (s *Sets) Close() error {
	close(s.quit)
	<-s.done
	return nil
}

func (s *Sets) loop() {
	defer close(s.done)
	defer func() {
		for _, c := range s.conns {
			c.Close()
		}
		if s.other != nil {
			s.other.Close()
		}
	}()
	var queue []engine.Event
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		for len(queue) > 0 && !queue[0].At.After(time.Now()) {
			ev := queue[0].Sent
			queue = queue[1:]
			if why := s.send(ev); why != "" {
				s.say(ev.Line, why)
			}
		}
		wait := time.Hour
		if len(queue) > 0 {
			wait = time.Until(queue[0].At)
		}
		timer.Reset(wait)
		select {
		case <-s.quit:
			return
		case <-timer.C:
		case ev := <-s.in:
			switch {
			case ev.Kind == engine.KindPanic:
				queue = nil
				clear(s.said)
				s.off = false
			case ev.Sent.Kind == lang.EventMIDI:
				if !s.rules.MIDI {
					s.say(0, "the set sends MIDI, and there is no MIDI output: choose one in Settings to hear it")
				}
			case ev.Sent.Kind == lang.EventOSC && len(queue) < cap(s.in):
				i := sort.Search(len(queue), func(i int) bool { return queue[i].At.After(ev.At) })
				queue = slices.Insert(queue, i, ev)
			}
		}
	}
}

// say says a thing once for each line, until the sound stops.
func (s *Sets) say(line int, text string) {
	key := fmt.Sprintf("%d %s", line, text)
	if s.rules.Say == nil || s.said[key] || len(s.said) >= 100 {
		return
	}
	s.said[key] = true
	s.rules.Say(line, text)
}

// defaultPort is where a message goes that does not say.
const defaultPort = "127.0.0.1:4560"

// to is where a message goes, or why it does not.
func (s *Sets) to(port string) (at netip.AddrPort, why string) {
	if port == "" {
		port = defaultPort
	}
	host, p, err := net.SplitHostPort(port)
	if err != nil {
		return at, fmt.Sprintf("%.80q is no place to send OSC to: it is not sent", port)
	}
	if host == "localhost" { // not looked up: nothing is
		host = "127.0.0.1"
	}
	a, err := netip.ParseAddr(host)
	if err == nil {
		at, err = netip.ParseAddrPort(net.JoinHostPort(a.Unmap().String(), p))
	}
	allowed := s.rules.Allowed.Unmap()
	switch {
	case err != nil && a.IsValid(), err == nil && at.Port() == 0:
		return at, fmt.Sprintf("%.20q is no port to send OSC to: it is not sent", p)
	case err != nil:
		return at, fmt.Sprintf("OSC to %.80q is not sent: a set sends to this computer, or to an address that you allow in Settings (OSC from sets), given as a number", host)
	case at.Port() == linkPort:
		return at, fmt.Sprintf("OSC to port %d is not sent: that is Link's, which keeps programs in time", linkPort)
	case at.Addr() == allowed && !allowed.IsLoopback():
		return at, ""
	case !at.Addr().IsLoopback():
		return at, fmt.Sprintf("OSC to %s is not sent: a set sends to this computer alone, unless you allow the address in Settings (OSC from sets)", at.Addr())
	case slices.Contains(s.rules.Ports, int(at.Port())) || s.marked(int(at.Port())):
		return at, fmt.Sprintf("OSC to port %d is not sent: susynth takes OSC in there, and a set does not move its controls", at.Port())
	}
	return at, ""
}

// marked is whether a susynth here listens on a port, as it was a moment ago.
func (s *Sets) marked(port int) bool {
	l, ok := s.ports[port]
	if !ok || time.Since(l.at) > 250*time.Millisecond {
		if len(s.ports) > 256 {
			clear(s.ports)
		}
		l = looked{time.Now(), marked(port)}
		s.ports[port] = l
	}
	return l.marked
}

// send sends a message, and gives why it did not go.
func (s *Sets) send(ev lang.Event) (why string) {
	if wrong := ev.SentWrong(); wrong != "" {
		return wrong + ". It is not sent"
	}
	if !s.rules.On {
		if s.off {
			return ""
		}
		s.off = true // once, whatever lines there are
		return "the set sends OSC, which is off: turn on OSC from sets in Settings to have it go to programs on this computer"
	}
	at, why := s.to(ev.Port)
	if why != "" {
		return why
	}
	c, err := s.conn(at)
	if err == nil && at.Addr().IsLoopback() {
		_, err = c.WriteToUDPAddrPort(encode(ev), at)
	} else if err == nil {
		_, err = c.Write(encode(ev))
	}
	if err == nil || errors.Is(err, syscall.ECONNREFUSED) { // that nothing listened to the last is no fault of the set's
		return ""
	}
	return fmt.Sprintf("OSC to %s did not go: %v", at.Addr(), err)
}

// conn is the socket to send to an address by. The one to this computer hears nothing
// from outside it, and the other nothing but from where it sends.
func (s *Sets) conn(at netip.AddrPort) (*net.UDPConn, error) {
	if at.Addr().IsLoopback() {
		six := at.Addr().Is6()
		if s.conns[six] == nil {
			network, own := "udp4", net.IPv4(127, 0, 0, 1)
			if six {
				network, own = "udp6", net.IPv6loopback
			}
			c, err := net.ListenUDP(network, &net.UDPAddr{IP: own})
			if err != nil {
				return nil, err
			}
			s.conns[six] = c
		}
		return s.conns[six], nil
	}
	if s.other != nil && s.at != at {
		s.other.Close()
		s.other = nil
	}
	if s.other == nil {
		c, err := net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(at))
		if err != nil {
			return nil, err
		}
		s.other, s.at = c, at
	}
	return s.other, nil
}

// encode is a message as OSC has it. It was looked at before (SentWrong).
func encode(ev lang.Event) []byte {
	args := make([]any, len(ev.Values))
	for i, v := range ev.Values {
		switch {
		case v.Type == lang.ValueInt:
			args[i] = int32(v.Number)
		case v.Type == lang.ValueTrue, v.Type == lang.ValueFalse:
			args[i] = v.Type == lang.ValueTrue
		case v.Type == lang.ValueText || v.Text != "":
			args[i] = v.Text
		default:
			args[i] = float32(v.Number)
		}
	}
	return Message(ev.Text, args...)
}
