package osc

import (
	"net"
	"reflect"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	m := Message("/trigger/kick", int32(3), float32(0.5), "hello", true, false, nil)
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
	good := Bundle(time.Now(), Message("/a/b", int32(1), "hello there", float32(2)))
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

func TestText(t *testing.T) {
	for v, want := range map[any]string{int32(3): "3", float32(0.5): "0.5", 0.25: "0.25", "a\tword": "a word", true: "true", nil: ""} {
		if Text(v) != want {
			t.Errorf("%v: %q", v, Text(v))
		}
	}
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
