package lang

import (
	"fmt"
	"math"
	"strings"
)

// What a set may send (EventMIDI, EventOSC).
const (
	MostSentText   = 1024 // bytes, of an address, a text or a Port
	MostSentValues = 64   // arguments of an OSC message
)

// Sends reports whether the event is a message that goes out of the program.
func (e Event) Sends() bool { return e.Kind == EventMIDI || e.Kind == EventOSC }

// NoteOff reports whether the event is a MIDI message that ends a note, of the key and
// on the channel (from 0) that it gives. NoteOn is one that begins one.
func (e Event) NoteOff() (channel, key int, ok bool) {
	if e.Kind != EventMIDI || len(e.Bytes) != 3 {
		return 0, 0, false
	}
	s := e.Bytes[0] & 0xF0
	return e.Bytes[0] & 15, e.Bytes[1], s == 0x80 || s == 0x90 && e.Bytes[2] == 0
}

// NoteOn is NoteOff for a message that begins a note.
func (e Event) NoteOn() (channel, key int, ok bool) {
	if e.Kind != EventMIDI || len(e.Bytes) != 3 {
		return 0, 0, false
	}
	return e.Bytes[0] & 15, e.Bytes[1], e.Bytes[0]&0xF0 == 0x90 && e.Bytes[2] > 0
}

// SentWrong says why an event is no message that can be sent, whoever it is to ("": it is one).
func (e Event) SentWrong() string {
	if len(e.Port) > MostSentText {
		return "where it is to go is too long"
	}
	if e.Kind == EventMIDI {
		return midiWrong(e.Bytes)
	}
	switch {
	case !strings.HasPrefix(e.Text, "/"):
		return "an OSC address starts with /, like /trigger/kick"
	case len(e.Text) > MostSentText:
		return fmt.Sprintf("an OSC address is %d bytes at the most", MostSentText)
	case strings.ContainsRune(e.Text, 0):
		return "an OSC address has no character 0 in it"
	case len(e.Values) > MostSentValues:
		return fmt.Sprintf("an OSC message has %d values at the most", MostSentValues)
	}
	for _, v := range e.Values {
		switch v.Type {
		case "", ValueText:
			if len(v.Text) > MostSentText {
				return fmt.Sprintf("a text in an OSC message is %d bytes at the most", MostSentText)
			}
			if strings.ContainsRune(v.Text, 0) {
				return "a text in an OSC message has no character 0 in it"
			}
			if math.IsNaN(v.Number) || math.IsInf(v.Number, 0) {
				return "a value in an OSC message is no number"
			}
		case ValueInt:
			if v.Number != math.Trunc(v.Number) || v.Number < math.MinInt32 || v.Number > math.MaxInt32 {
				return "a whole number in an OSC message is one of 32 bits"
			}
		case ValueTrue, ValueFalse:
		default:
			return "a value in an OSC message is of no type there is"
		}
	}
	return ""
}

// midiWrong is SentWrong for the bytes of a MIDI message: one whole message to a channel, or
// one of the four that keep time.
func midiWrong(b []int) string {
	if len(b) == 0 {
		return "a MIDI message with nothing in it"
	}
	want := 0
	switch s := b[0]; {
	case s == 0xF0:
		return "system exclusive MIDI (sysex) is not sent: it can change what an instrument has stored"
	case s == 0xF8, s == 0xFA, s == 0xFB, s == 0xFC: // clock, start, continue, stop
		want = 1
	case s >= 0xC0 && s <= 0xDF:
		want = 2
	case s >= 0x80 && s <= 0xEF:
		want = 3
	default:
		return fmt.Sprintf("a MIDI message does not start with %d here", s)
	}
	if len(b) != want {
		return fmt.Sprintf("a MIDI message that starts with %d has %d bytes, and this has %d", b[0], want, len(b))
	}
	for _, x := range b[1:] {
		if x < 0 || x > 127 {
			return fmt.Sprintf("%d is no value of MIDI's: those are 0 to 127", x)
		}
	}
	return ""
}
