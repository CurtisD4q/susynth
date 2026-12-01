package midi

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Message is one MIDI message from a device, as Sonic Pi names it:
// note_on, note_off, control_change, program_change, pitch_bend,
// channel_pressure or poly_pressure, with its channel (1-16) and values.
type Message struct {
	Kind    string
	Channel int
	Values  []int
}

// Parser turns a raw MIDI byte stream into messages: it follows running
// status, lets real-time bytes (clock, start, stop) pass through the middle
// of a message, and skips system exclusive and other system messages.
type Parser struct {
	status byte
	data   []byte
	sysex  bool
}

// dataLen is how many data bytes a channel message takes.
func dataLen(status byte) int {
	switch status & 0xF0 {
	case 0xC0, 0xD0:
		return 1
	}
	return 2
}

// Feed reads bytes and calls got for each whole message.
func (p *Parser) Feed(b []byte, got func(Message)) {
	for _, c := range b {
		switch {
		case c >= 0xF8: // real time: may come anywhere, changes nothing
			continue
		case c == 0xF0:
			p.sysex, p.status, p.data = true, 0, p.data[:0]
			continue
		case c == 0xF7:
			p.sysex = false
			continue
		case c >= 0xF0: // other system common messages: skipped, and they end running status
			p.sysex, p.status, p.data = false, 0, p.data[:0]
			continue
		case c >= 0x80:
			p.sysex, p.status, p.data = false, c, p.data[:0]
			continue
		}
		if p.sysex || p.status == 0 {
			continue
		}
		p.data = append(p.data, c)
		if len(p.data) < dataLen(p.status) {
			continue
		}
		got(message(p.status, p.data))
		p.data = p.data[:0] // running status: the next data bytes start another
	}
}

func message(status byte, d []byte) Message {
	m := Message{Channel: int(status&0x0F) + 1}
	switch status & 0xF0 {
	case 0x80:
		m.Kind, m.Values = "note_off", []int{int(d[0]), int(d[1])}
	case 0x90:
		m.Kind, m.Values = "note_on", []int{int(d[0]), int(d[1])}
		if d[1] == 0 { // a note on at velocity 0 is how most keyboards send note off
			m.Kind = "note_off"
		}
	case 0xA0:
		m.Kind, m.Values = "poly_pressure", []int{int(d[0]), int(d[1])}
	case 0xB0:
		m.Kind, m.Values = "control_change", []int{int(d[0]), int(d[1])}
	case 0xC0:
		m.Kind, m.Values = "program_change", []int{int(d[0])}
	case 0xD0:
		m.Kind, m.Values = "channel_pressure", []int{int(d[0])}
	case 0xE0:
		m.Kind, m.Values = "pitch_bend", []int{int(d[0]) | int(d[1])<<7}
	}
	return m
}

// Cue is the cue Ruby gets for this message from port, as Sonic Pi names
// it ("/midi:midic1d0:1/note_on"), and its values typed for Ruby ("i:60").
func (m Message) Cue(port string) (path string, args []string) {
	args = make([]string, len(m.Values))
	for i, v := range m.Values {
		args[i] = "i:" + strconv.Itoa(v)
	}
	return "/midi:" + port + ":" + strconv.Itoa(m.Channel) + "/" + m.Kind, args
}

// PortName is the name a device's messages are cued under: its file name,
// lower case ("midic1d0").
func PortName(path string) string {
	return strings.ToLower(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
}

// In reads MIDI from a device file.
type In struct {
	f    io.ReadCloser
	done chan struct{}
	once sync.Once
}

// OpenIn opens a raw MIDI device (or anything that gives MIDI bytes) and
// calls got for each message, from another goroutine, until Close.
func OpenIn(path string, got func(Message)) (*In, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return readIn(f, got), nil
}

func readIn(f io.ReadCloser, got func(Message)) *In {
	in := &In{f: f, done: make(chan struct{})}
	go func() {
		defer close(in.done)
		var p Parser
		buf := make([]byte, 256)
		for {
			n, err := f.Read(buf)
			p.Feed(buf[:n], got)
			if err != nil {
				return
			}
		}
	}()
	return in
}

// Close stops reading.
func (in *In) Close() error {
	var err error
	in.once.Do(func() {
		err = in.f.Close()
		<-in.done
	})
	return err
}
