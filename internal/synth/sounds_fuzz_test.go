package synth

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// FuzzSoundFiles: a sound file is untrusted (a download, a pack, a folder
// of someone else's samples). However damaged it is, reading it is an
// error or a sample, never a panic or a hang, in every kind that loads.
func FuzzSoundFiles(f *testing.F) {
	f.Add(wavBytes(48000, 2, 16, 64, func(i int) int32 { return int32(i * 100) }))
	f.Add(wavBytes(44100, 1, 24, 32, func(i int) int32 { return -int32(i) }))
	for _, name := range []string{"tone.mp3", "tone.ogg", "tone16.aiff"} {
		if b, err := os.ReadFile(filepath.Join("testdata", name)); err == nil {
			f.Add(b)
		}
	}
	f.Add([]byte("fLaC\x00\x00\x00\x22"))
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, ext := range []string{".wav", ".flac", ".mp3", ".ogg", ".aiff"} {
			s, err := decodeSound("x"+ext, bytes.NewReader(b), PlayRate)
			if err == nil && s == nil {
				t.Fatalf("%s: no error and no sample", ext)
			}
		}
		_, _ = SoundKind(b)
	})
}
