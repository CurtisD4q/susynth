package osc

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Where a set may send: this computer, by its numbers or as localhost, and one address the person allows; no name, and
// no port that susynth is moved by.
func TestWhereASetMaySend(t *testing.T) {
	t.Setenv("SUSYNTH_CACHE", t.TempDir())
	mine, err := Listen("127.0.0.1:0", func(string, Msg) {}) // another susynth's would be as this
	if err != nil {
		t.Fatal(err)
	}
	port := mine.conn.LocalAddr().(*net.UDPAddr).Port
	s := &Sets{rules: Rules{Allowed: netip.MustParseAddr("192.0.2.7"), Ports: []int{8000}}, ports: map[int]looked{}}
	for to, want := range map[string]string{
		"": "127.0.0.1:4560", "localhost:9000": "127.0.0.1:9000", "127.0.0.1:9000": "127.0.0.1:9000", "127.1.2.3:9": "127.1.2.3:9",
		"[::1]:9000": "[::1]:9000", "[::ffff:127.0.0.1]:9000": "127.0.0.1:9000", "192.0.2.7:9000": "192.0.2.7:9000", "192.0.2.7:8000": "192.0.2.7:8000",
	} {
		if at, why := s.to(to); why != "" || at.String() != want {
			t.Errorf("%q goes to %v (%s), want %s", to, at, why, want)
		}
	}
	for _, to := range []string{"192.0.2.8:9000", "0.0.0.0:9000", "[::]:9000", "255.255.255.255:9000", "example.com:9000", "LOCALHOST.example:9", "127.1:9000",
		"0x7f000001:9000", "localhost", "localhost:", "localhost:0", "localhost:70000", "localhost:http", "127.0.0.1:20808", "192.0.2.7:20808",
		"127.0.0.1:8000", "[::1]:8000", "[::ffff:127.0.0.1]:8000", "127.0.0.2:8000", fmt.Sprintf("localhost:%d", port)} {
		if at, why := s.to(to); why == "" {
			t.Errorf("%q goes to %v", to, at)
		}
	}
	mine.Close()
	clear(s.ports)
	if _, why := s.to(fmt.Sprintf("localhost:%d", port)); why != "" {
		t.Errorf("nobody listens there now: %s", why)
	}
}

func TestWhatASetSendsArrives(t *testing.T) {
	t.Setenv("SUSYNTH_CACHE", t.TempDir())
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	here := c.LocalAddr().String()
	var mu sync.Mutex
	var said []string
	s := OpenSets(Rules{On: true, Say: func(line int, text string) {
		mu.Lock()
		said = append(said, fmt.Sprint(line, " ", text))
		mu.Unlock()
	}})
	defer s.Close()
	now := time.Now()
	emit := func(ms int, ev lang.Event) {
		s.Emit(engine.Event{Kind: engine.KindSent, At: now.Add(time.Duration(ms) * time.Millisecond), Sent: ev})
	}
	osc := func(text string, v ...lang.Value) lang.Event {
		return lang.Event{Kind: lang.EventOSC, Line: 4, Port: here, Text: text, Values: v}
	}
	emit(80, osc("/second"))
	emit(40, osc("/first", lang.Value{Number: 0.5}, lang.Value{Type: lang.ValueInt, Number: 3}, lang.Value{Text: "é"}, lang.Value{Type: lang.ValueText}, lang.Value{Type: lang.ValueTrue}, lang.Value{Type: lang.ValueFalse}))
	away := osc("/away")
	away.Port = "192.0.2.1:9000"
	for range 5 {
		emit(0, away)
		emit(0, lang.Event{Kind: lang.EventMIDI, Bytes: []int{0xF8}})
	}
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	var got []string
	b := make([]byte, 2000)
	for range 2 {
		n, err := c.Read(b)
		if err != nil {
			t.Fatal(err)
		}
		if d := time.Since(now); d < 40*time.Millisecond {
			t.Errorf("one comes %v after, before its moment", d)
		}
		ms, err := Parse(b[:n])
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s %#v", ms[0].Addr, ms[0].Args))
	}
	if want := []string{`/first []interface {}{0.5, 3, "é", "", true, false}`, `/second []interface {}(nil)`}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(said) != 2 || !strings.HasPrefix(said[0], "4 OSC to 192.0.2.1 is not sent") || !strings.Contains(said[1], "there is no MIDI output") {
		t.Errorf("said %q", said)
	}
}

// Until the person turns it on nothing goes out, this computer or not, and that is said once, at the first line that
// would have sent.
func TestOSCIsOffToBeginWith(t *testing.T) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var said []string
	s := OpenSets(Rules{Say: func(line int, text string) { said = append(said, fmt.Sprint(line, " ", text)) }})
	for i := range 5 {
		s.Emit(engine.Event{Kind: engine.KindSent, At: time.Now(), Sent: lang.Event{Kind: lang.EventOSC, Line: 4 + i, Port: c.LocalAddr().String(), Text: "/a"}})
	}
	c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if n, err := c.Read(make([]byte, 100)); err == nil {
		t.Errorf("%d bytes come", n)
	}
	s.Close()
	if len(said) != 1 || !strings.HasPrefix(said[0], "4 the set sends OSC, which is off") {
		t.Errorf("said %q", said)
	}
}
