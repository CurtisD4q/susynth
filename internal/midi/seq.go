package midi

import (
	"encoding/binary"
	"strings"
)

// The ALSA sequencer hands MIDI over as events, 28 bytes each
// (struct snd_seq_event), already split into messages and marked with the
// port they came from. This is the reading of one, kept apart from the
// device code so it is tested everywhere.

const seqEventSize = 28

// sequencer event types (include/uapi/sound/asequencer.h)
const (
	seqNoteOn     = 6
	seqNoteOff    = 7
	seqKeyPress   = 8
	seqController = 10
	seqPgmChange  = 11
	seqChanPress  = 12
	seqPitchBend  = 13
	seqPortStart  = 63
	seqPortExit   = 64
)

// seqAddr is a sequencer port: a client (a device or a program) and one of
// its ports.
type seqAddr struct{ client, port uint8 }

// seqEvent reads one event. For a MIDI message, m.Kind is set; for a port
// that has appeared or gone, started or exited is set and about is the
// port.
func seqEvent(ev []byte) (from seqAddr, m Message, about seqAddr, started, exited bool) {
	if len(ev) < seqEventSize {
		return
	}
	from = seqAddr{ev[12], ev[13]}
	d := ev[16:28]
	ch := int(d[0]&0x0F) + 1
	switch ev[0] {
	case seqNoteOn:
		m = Message{Kind: "note_on", Channel: ch, Values: []int{int(d[1]), int(d[2])}}
		if d[2] == 0 {
			m.Kind = "note_off"
		}
	case seqNoteOff:
		m = Message{Kind: "note_off", Channel: ch, Values: []int{int(d[1]), int(d[2])}}
	case seqKeyPress:
		m = Message{Kind: "poly_pressure", Channel: ch, Values: []int{int(d[1]), int(d[2])}}
	case seqController:
		m = Message{Kind: "control_change", Channel: ch, Values: []int{int(binary.LittleEndian.Uint32(d[4:])) & 0x7F, int(int32(binary.LittleEndian.Uint32(d[8:]))) & 0x7F}}
	case seqPgmChange:
		m = Message{Kind: "program_change", Channel: ch, Values: []int{int(int32(binary.LittleEndian.Uint32(d[8:]))) & 0x7F}}
	case seqChanPress:
		m = Message{Kind: "channel_pressure", Channel: ch, Values: []int{int(int32(binary.LittleEndian.Uint32(d[8:]))) & 0x7F}}
	case seqPitchBend:
		// the sequencer gives -8192..8191; Sonic Pi's cue is 0..16383
		v := int(int32(binary.LittleEndian.Uint32(d[8:]))) + 8192
		m = Message{Kind: "pitch_bend", Channel: ch, Values: []int{max(0, min(16383, v))}}
	case seqPortStart:
		about, started = seqAddr{d[0], d[1]}, true
	case seqPortExit:
		about, exited = seqAddr{d[0], d[1]}, true
	}
	return
}

// seqPortName is the name a sequencer port's messages are cued under: the
// device's name and the port's, lower case, with anything but letters and
// digits as "_" ("arturia_keystep_32_midi_1"), much as Sonic Pi names them.
func seqPortName(client, port string) string {
	name := client
	if p := strings.TrimSpace(port); p != "" && !strings.EqualFold(p, client) {
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(client)) {
			name = p // "KeyStep 32 MIDI 1" already says whose it is
		} else {
			name = client + " " + p
		}
	}
	var b strings.Builder
	under := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			under = false
		} else if !under && b.Len() > 0 {
			b.WriteByte('_')
			under = true
		}
	}
	return strings.TrimRight(b.String(), "_")
}
