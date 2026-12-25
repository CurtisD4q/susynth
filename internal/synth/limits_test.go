package synth

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	cm "github.com/CurtisD4q/min-contracts/media"
)

// An instrument is a file from anywhere: whatever it names and however it
// is made, reading it ends soon, in little memory, with an instrument or
// an error.
func TestReadingAnInstrumentEnds(t *testing.T) {
	old := maxSFZMerge
	defer func() { maxSFZMerge = old }()
	maxSFZMerge = 1 << 20
	many := func(n int, line string) string { return strings.Repeat(line+"\n", n) }
	var names strings.Builder
	for i := range 50000 {
		fmt.Fprintf(&names, "#define $n%d x\n", i)
	}
	for what, x := range map[string]struct {
		files map[string]string
		play  bool
	}{
		"a sample that is a pipe":     {map[string]string{"x.sfz": "<region> sample=pipe.wav\n"}, false},
		"an #include that is a pipe":  {map[string]string{"x.sfz": "#include \"pipe.wav\"\n<region> sample=a.wav\n"}, false},
		"an #include that is no file": {map[string]string{"x.sfz": "#include \"zero.sfz\"\n<region> sample=a.wav\n"}, false},
		"a name that grows a line": {map[string]string{"x.sfz": "#define $a " + strings.Repeat("y", 1<<20) + "\n<region> sample=a.wav key=" +
			strings.Repeat("$a", 1<<20) + "\n"}, false},
		"names in names":        {map[string]string{"x.sfz": "#define $aaaa $aaa$aaa$aaa$aaa$aaa$aaa$aaa$aaa$aaa$aaa$aaa$aaa\n#define $aaa " + strings.Repeat("$aa", 5000) + "\n#define $aa " + strings.Repeat("$a", 5000) + "\n#define $a zzzz\n<region> sample=a.wav key=$aaaa\n"}, false},
		"very many names":       {map[string]string{"x.sfz": names.String() + many(200000, "// k\nkey=$") + "<region> sample=a.wav\n"}, false},
		"it reads itself":       {map[string]string{"x.sfz": many(20, `#include "x.sfz"`) + "<region> sample=a.wav\n"}, false},
		"it reads others":       {map[string]string{"x.sfz": many(30, `#include "b.sfz"`), "b.sfz": many(30, `#include "c.sfz"`), "c.sfz": many(30, `#include "d.sfz"`), "d.sfz": "//\n"}, false},
		"names, one over":       {map[string]string{"x.sfz": numbered(maxSFZDefs+1) + "<region> sample=a.wav\n"}, false},
		"names, all it may":     {map[string]string{"x.sfz": numbered(maxSFZDefs) + "<region> sample=a.wav key=$k7\n"}, true},
		"a name after each use": {map[string]string{"x.sfz": usedInTurn(400000)}, false},
		"opcodes not known":     {map[string]string{"x.sfz": "<global> sample=a.wav" + manyOpcodes(4000) + strings.Repeat("<region>\n", 4900)}, true},
		"many controllers":      {map[string]string{"x.sfz": "<global> sample=a.wav" + manyControllers(1000) + strings.Repeat("<region>\n", 19000)}, false},
		"it reads a big one":    {map[string]string{"x.sfz": many(100, `#include "b.sfz"`), "b.sfz": many(1<<20, "//")}, false},
		"very many opcodes":     {map[string]string{"x.sfz": "<region> sample=a.wav\n" + many(1<<20, "a=")}, true},
		"very many regions":     {map[string]string{"x.sfz": "<group>" + manyOpcodes(20000) + many(1<<20, "<region>")}, false},
		"regions by #include":   {map[string]string{"x.sfz": "<group>sample=a.wav\n" + many(1000, `#include "b.sfz"`), "b.sfz": strings.Repeat("<region>", 8000)}, false},
		"regions, one over":     {map[string]string{"x.sfz": "<group>sample=a.wav\n" + strings.Repeat("<region>", maxSFZRegions+1)}, false},
		"regions, all it may":   {map[string]string{"x.sfz": "<group>sample=a.wav\n" + strings.Repeat("<region>", maxSFZRegions)}, true},
		"a usual one":           {map[string]string{"x.sfz": "#define $S a.wav\n#include \"b.sfz\"\n", "b.sfz": "<region> sample=$S key=60\n"}, true},
		"many reads of a part":  {map[string]string{"x.sfz": many(5000, `#include "b.sfz"`), "b.sfz": "<region> sample=a.wav key=60\n"}, true},
	} {
		t.Run(what, func(t *testing.T) {
			dir := t.TempDir()
			if err := syscall.Mkfifo(filepath.Join(dir, "pipe.wav"), 0o644); err != nil {
				t.Skip(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "a.wav"), wavBytes(48000, 1, 16, 64, func(i int) int32 { return int32(i) }), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("/dev/zero", filepath.Join(dir, "zero.sfz")); err != nil {
				t.Fatal(err)
			}
			for name, text := range x.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			x.files = nil
			runtime.GC()
			var most uint64
			var err error
			done, start := make(chan bool), time.Now()
			go func() {
				defer close(done)
				_, err = readSFZ(filepath.Join(dir, "x.sfz"), "@sfzlimits")
			}()
			for end := false; !end; {
				select {
				case <-done:
					end = true
				case <-time.After(20 * time.Millisecond):
				}
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				most = max(most, m.HeapInuse)
				if time.Since(start) > 3*time.Minute || most > 1<<30 {
					t.Fatalf("after %v it still reads, with %d MB", time.Since(start), most>>20)
				}
			}
			t.Logf("%v, %d MB: %v", time.Since(start).Round(time.Millisecond), most>>20, err)
			if (err == nil) != x.play {
				t.Errorf("it is read with the error %v", err)
			}
		})
	}
}

func numbered(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "#define $k%d 60\n", i)
	}
	return b.String()
}

func usedInTurn(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "#define $k%d 60\nkey=$\n", i)
	}
	return b.String()
}

func manyControllers(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, " hicc%d=127", i)
	}
	return b.String() + "\n"
}

func manyOpcodes(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, " o%c%c%c%c=1", 'a'+i%26, 'a'+i/26%26, 'a'+i/676%26, 'a'+i/17576%26)
	}
	return b.String() + "\n"
}

// quietFLAC is a FLAC file of n frames of silence, 65,534 samples each,
// whose header says it has as many samples as says.
func quietFLAC(n, says int) []byte {
	b := []byte("fLaC\x80\x00\x00\x22\xff\xfe\xff\xfe\x00\x00\x00\x00\x00\x00")
	b = binary.BigEndian.AppendUint64(b, 44100<<44|15<<36|uint64(says))
	b = append(b, make([]byte, 16)...)
	for range n {
		b = append(b, 0xff, 0xf8, 0x70, 0, 0, 0xff, 0xfd, 0, 0, 0, 0, 0, 0)
	}
	return b
}

// A small file can have any length of sound in it. One longer than
// susynth holds is refused while it is read, not after, and whether its
// header says how long it is or not.
func TestALongSoundInASmallFileIsRefused(t *testing.T) {
	if s, err := decodeSound("x.flac", bytes.NewReader(quietFLAC(3, 0))); err != nil || len(s.Data) != 3*65534 {
		t.Fatalf("three frames are not read: %v", err)
	}
	p := filepath.Join(t.TempDir(), "a.flac")
	refused := func(what string, says int) {
		if err := os.WriteFile(p, quietFLAC(200000, says), 0o644); err != nil { // 83 hours in 2.6 MB
			t.Fatal(err)
		}
		var was, is runtime.MemStats
		runtime.ReadMemStats(&was)
		_, err := readAudio(p)
		runtime.ReadMemStats(&is)
		if err == nil {
			t.Errorf("%s: it is read", what)
		}
		if used := (is.TotalAlloc - was.TotalAlloc) >> 20; used > 300 {
			t.Errorf("%s: %d MB were used to find it too long", what, used)
		}
	}
	refused("a header that says so", 200000*65534)
	// one that does not is read up to the most: a small one here, for the
	// test to be quick
	old := maxSound
	defer func() { maxSound = old }()
	maxSound = 4 << 20
	refused("a header that does not know", 0)
	refused("a header that is wrong", 44100)
}

// What a file may have is what can be held of its format: the longest that
// can be held is read, and one a second longer is refused as it is read.
func TestTheMostOfASoundIsWhatCanBeHeld(t *testing.T) {
	for _, f := range []cm.Format{{Rate: 48000, Channels: 1}, {Rate: 48000, Channels: 2}, {Rate: 44100, Channels: 2}, {Rate: 8000, Channels: 1}} {
		most := mostSamples(f)
		frames := most / f.Channels
		held := func(n int) bool {
			return (&Sample{Rate: f.Rate, Data: make([]float32, n)}).prepared() <= maxSampleTotal
		}
		if !held(frames-1) || held(frames+f.Rate) {
			t.Errorf("%d Hz, %d channels: %d frames, which is not what can be held", f.Rate, f.Channels, frames)
		}
	}
	if n := mostSamples(cm.Format{Rate: 192000, Channels: 8}); n != maxSound {
		t.Errorf("a format of many channels may have %d samples", n)
	}
}
