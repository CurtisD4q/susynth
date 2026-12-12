package osc

import (
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
)

func TestParse(t *testing.T) {
	m := Typed("/trigger/kick", []string{"i:3", "f:0.5", "s:hello", "T:", "F:", "N:"})
	got, err := Parse(m)
	if err != nil {
		t.Fatal(err)
	}
	want := []Msg{{Addr: "/trigger/kick", Args: []any{int32(3), float32(0.5), "hello", true, false, nil}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%#v", got)
	}
	// a bundle holding a message and a bundle
	b := Bundle(time.Now(), Message("/a", int32(1)), Bundle(time.Now(), Message("/b", "x")))
	got, err = Parse(b)
	if err != nil || len(got) != 2 || got[0].Addr != "/a" || got[1].Args[0] != "x" {
		t.Fatalf("%#v %v", got, err)
	}
	// no type tags at all is an old-style message with no arguments
	if got, err := Parse(str(nil, "/ping")); err != nil || len(got) != 1 || got[0].Args != nil {
		t.Fatal(got, err)
	}
}

func TestParseDamaged(t *testing.T) {
	good := Bundle(time.Now(), Typed("/a/b", []string{"i:1", "s:hello there", "f:2"}))
	for n := 0; n < len(good); n++ {
		Parse(good[:n]) // must not panic
	}
	c := append([]byte(nil), good...)
	for i := 0; i < len(c); i += 3 {
		c[i] ^= 0xa5
		Parse(c)
	}
	for _, bad := range [][]byte{nil, []byte("nope\x00\x00\x00\x00"), []byte("#bundle\x00"), str(str(nil, "/a"), ",z")} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestCode(t *testing.T) {
	for v, want := range map[any]string{int32(3): "i:3", float32(0.5): "f:0.5", "a\tb": "s:a b", true: "T:", nil: "N:"} {
		if Code(v) != want {
			t.Errorf("%v: %q", v, Code(v))
		}
	}
}

func TestSenderSendsOnTime(t *testing.T) {
	ln, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Skip("no UDP here:", err)
	}
	defer ln.Close()
	s := NewSender()
	at := time.Now().Add(150 * time.Millisecond)
	s.Emit(engine.Event{Kind: engine.KindNote, At: at}) // not OSC: ignored
	s.Emit(engine.Event{Kind: engine.KindOSC, At: at, To: ln.LocalAddr().String(), Data: Message("/x", int32(5))})
	ln.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 512)
	n, _, err := ln.ReadFromUDP(buf)
	arrived := time.Now()
	if err != nil {
		t.Fatal(err)
	}
	if early := at.Sub(arrived); early > 5*time.Millisecond {
		t.Errorf("sent %s early", early)
	}
	ms, err := Parse(buf[:n])
	if err != nil || ms[0].Addr != "/x" || ms[0].Args[0] != int32(5) {
		t.Fatal(ms, err)
	}
	s.Close()
}

func TestListen(t *testing.T) {
	got := make(chan Msg, 1)
	srv, err := Listen("127.0.0.1:0", func(from string, m Msg) { got <- m })
	if err != nil {
		t.Skip("no UDP here:", err)
	}
	defer srv.Close()
	c, err := net.Dial("udp", srv.Addr())
	if err != nil {
		t.Fatal(err)
	}
	c.Write([]byte("garbage"))
	c.Write(Message("/trigger", float32(1)))
	select {
	case m := <-got:
		if m.Addr != "/trigger" {
			t.Fatal(m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nothing arrived")
	}
}
