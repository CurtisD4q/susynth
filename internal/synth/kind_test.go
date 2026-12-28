package synth

import (
	"encoding/binary"
	"testing"
)

// A file's kind is told by reading it at its own rate: it is sound at any
// rate that can be loaded, and what is not sound is refused.
func TestSoundKindReadsAFileAtItsOwnRate(t *testing.T) {
	wav := func(rate, frames int) []byte {
		b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00")
		b = binary.LittleEndian.AppendUint32(b, uint32(rate))
		b = binary.LittleEndian.AppendUint32(b, uint32(2*rate))
		b = append(b, 2, 0, 16, 0, 'd', 'a', 't', 'a')
		b = binary.LittleEndian.AppendUint32(b, uint32(2*frames))
		for i := range frames {
			b = binary.LittleEndian.AppendUint16(b, uint16(i*37))
		}
		binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
		return b
	}
	for _, rate := range []int{8000, 44100, 96000} {
		if ext, err := SoundKind(wav(rate, rate/10)); ext != ".wav" || err != nil {
			t.Errorf("%d Hz: %q %v", rate, ext, err)
		}
	}
	if _, err := SoundKind(wav(500, 50)); err == nil {
		t.Error("a rate that cannot be loaded is taken")
	}
	if _, err := SoundKind([]byte("fLaC and then no sound")); err == nil {
		t.Error("what is no sound is taken")
	}
}
