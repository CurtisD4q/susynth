package flacenc

import (
	"bytes"
	"crypto/md5"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/CurtisD4q/min-media/flac"
)

// file is something to write and go back in, in memory.
type file struct {
	b   []byte
	pos int
}

func (f *file) Write(p []byte) (int, error) {
	if n := f.pos + len(p); n > len(f.b) {
		f.b = append(f.b, make([]byte, n-len(f.b))...)
	}
	copy(f.b[f.pos:], p)
	f.pos += len(p)
	return len(p), nil
}

func (f *file) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		f.pos = int(off)
	case io.SeekEnd:
		f.pos = len(f.b) + int(off)
	}
	return int64(f.pos), nil
}

func encode(t *testing.T, rate, channels, bps int, sound []int32, chunk int) []byte {
	t.Helper()
	f := &file{}
	e, err := NewTagged(f, rate, channels, bps, nil)
	if err != nil {
		t.Fatal(err)
	}
	for len(sound) > 0 {
		n := min(chunk*channels, len(sound))
		if err := e.Write(sound[:n]); err != nil {
			t.Fatal(err)
		}
		sound = sound[n:]
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	return f.b
}

// sounds are kinds of sound a set makes, and ones that try the format.
func sounds(bps int) map[string][]int32 {
	full := float64(int32(1)<<(bps-1)) - 1
	rnd := rand.New(rand.NewPCG(1, 2))
	out := map[string][]int32{}
	var tone, noise, loud, quiet, steps []int32
	for i := 0; i < 3*blockSize+777; i++ {
		tone = append(tone, int32(0.5*full*math.Sin(float64(i)*0.05)), int32(0.3*full*math.Sin(float64(i)*0.031+1)))
		noise = append(noise, int32((rnd.Float64()*2-1)*full), int32((rnd.Float64()*2-1)*full))
		loud = append(loud, int32(full)*int32(1-2*(i/50%2)), -int32(full)-1)
		quiet = append(quiet, int32(i%3-1), 0)
		steps = append(steps, int32(i%1000)*7, int32(i))
	}
	out["tones"], out["noise"], out["full scale"], out["nearly silent"], out["ramps"] = tone, noise, loud, quiet, steps
	out["silence"] = make([]int32, 2*blockSize+10)
	out["a few frames"] = []int32{1, -1, 2, -2, 3, -3}
	out["one block exactly"] = tone[:2*blockSize]
	out["nothing"] = nil
	return out
}

// What is decoded from the file is what was written, to the bit, however
// it was written in.
func TestWhatIsWrittenIsWhatIsRead(t *testing.T) {
	for _, bps := range []int{16, 24} {
		for name, sound := range sounds(bps) {
			for _, chunk := range []int{480, 100000} {
				b := encode(t, 48000, 2, bps, sound, chunk)
				st, err := flac.Decode(b)
				if err != nil {
					t.Fatalf("%s, %d bits: %v", name, bps, err)
				}
				if st.Rate != 48000 || st.Channels != 2 || st.Bits != bps || len(st.Samples[0]) != len(sound)/2 {
					t.Fatalf("%s, %d bits: read as %d Hz, %d channels, %d bits, %d frames of %d", name, bps, st.Rate, st.Channels, st.Bits, len(st.Samples[0]), len(sound)/2)
				}
				for i, v := range sound {
					if got := st.Samples[i%2][i/2]; got != v {
						t.Fatalf("%s, %d bits: sample %d is %d, and %d was written", name, bps, i, got, v)
					}
				}
				in, _ := flac.ReadInfo(b)
				if in.Frames != int64(len(sound)/2) {
					t.Errorf("%s: the header says %d frames", name, in.Frames)
				}
			}
		}
	}
	// one channel, and a file smaller than the sound
	var mono []int32
	for i, v := range sounds(16)["tones"][:18000] {
		if i%2 == 0 {
			mono = append(mono, v)
		}
	}
	b := encode(t, 44100, 1, 16, mono, 1000)
	st, err := flac.Decode(b)
	if err != nil || st.Channels != 1 || len(st.Samples[0]) != len(mono) {
		t.Fatalf("mono: %v", err)
	}
	for i, v := range mono {
		if st.Samples[0][i] != v {
			t.Fatalf("mono: sample %d", i)
		}
	}
	if len(b) > len(mono)*2/2 {
		t.Errorf("a tone of %d bytes took %d as FLAC", len(mono)*2, len(b))
	}
	if b := encode(t, 48000, 2, 24, sounds(24)["silence"], 480); len(b) > 200 {
		t.Errorf("silence took %d bytes", len(b))
	}
}

// The header's check is the MD5 of the sound, as every FLAC reader expects
// to find it.
func TestTheHeaderHasTheSoundsMD5(t *testing.T) {
	sound := sounds(24)["tones"]
	b := encode(t, 48000, 2, 24, sound, 480)
	var raw []byte
	for _, s := range sound {
		raw = append(raw, byte(s), byte(s>>8), byte(s>>16))
	}
	want := md5.Sum(raw)
	if !bytes.Equal(b[26:42], want[:]) {
		t.Errorf("the header has %x, the sound's is %x", b[26:42], want)
	}
}

func TestWhatCannotBeWritten(t *testing.T) {
	for _, c := range [][3]int{{48000, 0, 16}, {48000, 9, 16}, {48000, 2, 32}, {48000, 2, 4}, {0, 2, 16}} {
		if _, err := NewTagged(&file{}, c[0], c[1], c[2], nil); err == nil {
			t.Errorf("%v was begun", c)
		}
	}
	e, _ := NewTagged(&file{}, 48000, 2, 16, nil)
	if e.Write([]int32{1, 2, 3}) == nil {
		t.Error("half a frame was written")
	}
	e.Close()
	if e.Write([]int32{1, 2}) == nil || e.Close() == nil {
		t.Error("written to after it was closed")
	}
}

// Another program's reader takes the file for the sound it is: ffmpeg,
// where it is installed, which checks every frame's sums and the MD5.
func TestFFmpegReadsIt(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	for name, sound := range sounds(24) {
		if len(sound) == 0 {
			continue
		}
		in := filepath.Join(t.TempDir(), "x.flac")
		os.WriteFile(in, encode(t, 48000, 2, 24, sound, 480), 0o644)
		out, err := exec.Command(ffmpeg, "-v", "error", "-xerror", "-i", in, "-f", "s24le", "-").Output()
		if err != nil {
			t.Fatalf("%s: ffmpeg refuses it: %v", name, err)
		}
		if len(out) != len(sound)*3 {
			t.Fatalf("%s: ffmpeg read %d bytes of %d", name, len(out), len(sound)*3)
		}
		for i, v := range sound {
			if got := int32(out[3*i]) | int32(out[3*i+1])<<8 | int32(int8(out[3*i+2]))<<16; got != v {
				t.Fatalf("%s: ffmpeg read sample %d as %d, and %d was written", name, i, got, v)
			}
		}
	}
}
