package midi

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func parse(b ...byte) string {
	var p Parser
	var out []string
	p.Feed(b, func(m Message) { out = append(out, fmt.Sprintf("%s %d %v", m.Kind, m.Channel, m.Values)) })
	return strings.Join(out, " | ")
}

func TestParser(t *testing.T) {
	cases := []struct {
		in   []byte
		want string
	}{
		{[]byte{0x90, 60, 100, 0x80, 60, 0}, "note_on 1 [60 100] | note_off 1 [60 0]"},
		{[]byte{0x93, 60, 100, 62, 90, 64, 0}, "note_on 4 [60 100] | note_on 4 [62 90] | note_off 4 [64 0]"}, // running status
		{[]byte{0xB0, 7, 0xF8, 127}, "control_change 1 [7 127]"},                                             // clock in the middle
		{[]byte{0xF0, 0x7E, 1, 2, 0xF7, 0xC5, 3}, "program_change 6 [3]"},                                    // sysex skipped
		{[]byte{0xE0, 0, 64}, "pitch_bend 1 [8192]"},
		{[]byte{0xD1, 50, 0xAF, 60, 20}, "channel_pressure 2 [50] | poly_pressure 16 [60 20]"},
		{[]byte{60, 100, 0xF2, 1, 2, 3, 4}, ""}, // data before any status, song position: nothing
	}
	for _, c := range cases {
		if got := parse(c.in...); got != c.want {
			t.Errorf("% x: %q, want %q", c.in, got, c.want)
		}
	}
	// split across reads
	var p Parser
	var got []Message
	for _, b := range []byte{0x90, 60, 100} {
		p.Feed([]byte{b}, func(m Message) { got = append(got, m) })
	}
	if len(got) != 1 || got[0].Values[1] != 100 {
		t.Fatal(got)
	}
}

func TestReadIn(t *testing.T) {
	r, w := io.Pipe()
	got := make(chan Message, 4)
	in := readIn(r, func(m Message) { got <- m })
	w.Write([]byte{0xB2, 21, 64})
	select {
	case m := <-got:
		if m.Kind != "control_change" || m.Channel != 3 || m.Values[0] != 21 {
			t.Fatal(m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nothing read")
	}
	w.Close()
	in.Close()
	if PortName("/dev/snd/midiC1D0") != "midic1d0" {
		t.Fatal(PortName("/dev/snd/midiC1D0"))
	}
}
