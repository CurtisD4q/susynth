package midi

import (
	"fmt"
	"testing"
	"unsafe"
)

// ev builds a sequencer event as the kernel lays it out.
func ev(typ byte, from seqAddr, data ...byte) []byte {
	b := make([]byte, seqEventSize)
	b[0], b[12], b[13] = typ, from.client, from.port
	copy(b[16:], data)
	return b
}

func le32(v int32) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)} }

func TestSeqEvents(t *testing.T) {
	kb := seqAddr{24, 0}
	ctl := func(ch byte, param, value int32) []byte {
		return append(append([]byte{ch, 0, 0, 0}, le32(param)...), le32(value)...)
	}
	for _, c := range []struct {
		ev   []byte
		want string
	}{
		{ev(seqNoteOn, kb, 0, 60, 100), "note_on ch1 [60 100]"},
		{ev(seqNoteOn, kb, 2, 60, 0), "note_off ch3 [60 0]"},
		{ev(seqNoteOff, kb, 9, 36, 64), "note_off ch10 [36 64]"},
		{ev(seqKeyPress, kb, 0, 61, 33), "poly_pressure ch1 [61 33]"},
		{ev(seqController, kb, ctl(0, 74, 127)...), "control_change ch1 [74 127]"},
		{ev(seqPgmChange, kb, ctl(15, 0, 5)...), "program_change ch16 [5]"},
		{ev(seqChanPress, kb, ctl(0, 0, 90)...), "channel_pressure ch1 [90]"},
		{ev(seqPitchBend, kb, ctl(0, 0, 0)...), "pitch_bend ch1 [8192]"},
		{ev(seqPitchBend, kb, ctl(0, 0, -8192)...), "pitch_bend ch1 [0]"},
		{ev(seqPitchBend, kb, ctl(0, 0, 8191)...), "pitch_bend ch1 [16383]"},
		{ev(36, kb), " ch0 []"}, // a clock tick: not a message for code
	} {
		from, m, _, started, exited := seqEvent(c.ev)
		if got := fmt.Sprintf("%s ch%d %v", m.Kind, m.Channel, m.Values); got != c.want || from != kb || started || exited {
			t.Errorf("got %q from %v, want %q", got, from, c.want)
		}
	}
	if _, m, about, started, _ := seqEvent(ev(seqPortStart, seqAddr{0, 1}, 28, 2)); !started || about != (seqAddr{28, 2}) || m.Kind != "" {
		t.Errorf("a port appearing: %v %v", about, started)
	}
	if _, _, about, _, exited := seqEvent(ev(seqPortExit, seqAddr{0, 1}, 28, 2)); !exited || about != (seqAddr{28, 2}) {
		t.Errorf("a port going: %v %v", about, exited)
	}
	if _, m, _, _, _ := seqEvent([]byte{seqNoteOn, 0, 0}); m.Kind != "" {
		t.Error("a short read was taken for a message")
	}
}

func TestSeqPortNames(t *testing.T) {
	for _, c := range [][3]string{
		{"Arturia KeyStep 32", "Arturia KeyStep 32 MIDI 1", "arturia_keystep_32_midi_1"},
		{"nanoKONTROL2", "nanoKONTROL2 nanoKONTROL2 _ CTRL", "nanokontrol2_nanokontrol2_ctrl"},
		{"Midi Through", "Midi Through Port-0", "midi_through_port_0"},
		{"VMPK Output", "out", "vmpk_output_out"},
		{"Synth", "Synth", "synth"},
	} {
		if got := seqPortName(c[0], c[1]); got != c[2] {
			t.Errorf("%q %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// The structs handed to the kernel must be the sizes it expects, or the
// ioctl numbers (which carry the size) name nothing.
func TestSeqStructSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("sizes are checked for 64-bit systems")
	}
	checkSeqSizes(t)
}
