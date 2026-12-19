package main

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/susynth/susynth-glicol/internal/osc"
)

// send puts its words into one OSC message, numbers as numbers, and the
// listener a running susynth-glicol has gets it.
func TestSendReachesTheListener(t *testing.T) {
	l, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	port := l.LocalAddr().(*net.UDPAddr).Port
	l.Close()
	got := make(chan osc.Msg, 1)
	srv, err := osc.Listen(fmt.Sprintf("127.0.0.1:%d", port), func(from string, m osc.Msg) { got <- m })
	if err != nil {
		t.Skip(err)
	}
	defer srv.Close()
	if code := sendOSC([]string{"-port", fmt.Sprint(port), "/midi/note", "64", "0.5", "start"}, 1); code != 0 {
		t.Fatalf("send gave %d", code)
	}
	select {
	case m := <-got:
		if m.Addr != "/midi/note" || len(m.Args) != 3 || osc.Text(m.Args[0]) != "64" || osc.Text(m.Args[1]) != "0.5" || osc.Text(m.Args[2]) != "start" {
			t.Errorf("got %+v", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nothing came")
	}
	for _, bad := range [][]string{nil, {"midi/note"}, {"-port", "x", "/a"}} {
		if sendOSC(bad, port) != 2 {
			t.Errorf("%v was sent", bad)
		}
	}
}
