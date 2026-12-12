// Package sfztest writes a small SFZ instrument for tests: a few sine
// tones as WAV files and an SFZ file that maps them, using the parts of
// the format susynth-sonicpi's player reads.
package sfztest

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
)

// Regions is how many samples the instrument maps, and Skipped how many
// more it lists that the player leaves out (a missing file, a release
// sample, a generator).
const (
	Regions = 7
	Skipped = 3
)

const instrument = `// a small instrument for susynth-sonicpi's tests
<control> default_path=./
#define $REL 0.25
<global> ampeg_release=$REL
<group> lokey=0 hikey=63 pitch_keycenter=a3
<region> sample=a3.wav
<group> lokey=64 hikey=83 pitch_keycenter=69
<region> sample=a4.wav hivel=90
<region> sample=a4_loud.wav lovel=91 volume=-6
<group> key=c6 loop_mode=one_shot seq_length=2
<region> sample=rr1.wav seq_position=1
<region> sample=rr2.wav seq_position=2
#define $WHERE more
#include "$WHERE/extra.sfz"
<group> key=d6
<region> sample=a4.wav loop_mode=loop_continuous loop_start=4800 loop_end=9599   // 100 periods of 440 Hz
<region> sample=missing.wav key=e6
<region> sample=a4.wav key=f6 trigger=release
<region> sample=*sine key=g6
`

const extra = `// read in by test.sfz, with a name it defines
<region> sample=a3.wav key=c7 tune=50
`

// Write makes the instrument in dir and returns its SFZ file.
func Write(dir string) (string, error) {
	tones := []struct {
		name string
		hz   float64
		secs float64
		amp  float64
	}{{"a3.wav", 220, 0.5, 0.5}, {"a4.wav", 440, 0.5, 0.5}, {"a4_loud.wav", 440, 0.5, 0.9}, {"rr1.wav", 330, 0.2, 0.5}, {"rr2.wav", 660, 0.2, 0.5}}
	for _, t := range tones {
		if err := os.WriteFile(filepath.Join(dir, t.name), wav(t.hz, t.secs, t.amp), 0o644); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "more"), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "more", "extra.sfz"), []byte(extra), 0o644); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "test.sfz")
	return path, os.WriteFile(path, []byte(instrument), 0o644)
}

// wav is a mono 16-bit sine at 48 kHz.
func wav(hz, secs, amp float64) []byte {
	const rate = 48000
	n := int(secs * rate)
	b := make([]byte, 44, 44+2*n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], rate)
	binary.LittleEndian.PutUint32(b[28:], rate*2)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*n))
	for i := 0; i < n; i++ {
		v := int16(math.Round(32767 * amp * math.Sin(2*math.Pi*hz*float64(i)/rate)))
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	return b
}
