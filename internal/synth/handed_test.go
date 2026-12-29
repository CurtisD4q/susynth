package synth

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// A sample is read as it is in its file, at the file's rate, and again as the file is then; its
// stamp says when it is another.
func TestASampleIsReadAsItsFileIs(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { LoadSamples(filepath.Join(dir, "none")) })
	path := filepath.Join(dir, "mine.wav")
	tone := func(level float64) func(i, c int) float64 {
		return func(i, c int) float64 { return level * float64(1+c) * math.Sin(float64(i)/9) }
	}
	writeWAV(t, path, 22050, 2, 3000, tone(0.25))
	if _, n, err := LoadSamples(dir); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if got := SampleBytes("mine"); got != 3000*8 {
		t.Errorf("it is %d bytes", got)
	}
	writeWAV(t, filepath.Join(dir, "one.wav"), 48000, 1, 3000, tone(0.25))
	if _, n, err := LoadSamples(dir); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if got := SampleBytes("one"); got != 3000*4 { // it has one side
		t.Errorf("one with a side alone is %d bytes", got)
	}
	if got := SampleLengths([]string{"mine", "nosuch"}); math.Abs(got[0]-3000./22050) > 1e-9 || got[1] != 0 {
		t.Errorf("they last %v", got)
	}
	was, ok := SampleStamp("mine")
	rate, left, right, err := ReadSample("mine")
	if !ok || err != nil || rate != 22050 || len(left) != 3000 || len(right) != 3000 {
		t.Fatalf("%v %v: %d frames a second, %d and %d frames", ok, err, rate, len(left), len(right))
	}
	if want := 0.25 * math.Sin(100./9) * 30000 / 32768; math.Abs(float64(left[100])-want) > 1e-3 || math.Abs(float64(right[100])-2*want) > 1e-3 {
		t.Errorf("frame 100 is %v and %v, and is to be %v", left[100], right[100], want)
	}
	if again, _ := SampleStamp("mine"); again != was {
		t.Error("the same file has another stamp")
	}
	writeWAV(t, path, 48000, 1, 1000, tone(0.5))
	if now, _ := SampleStamp("mine"); now == was {
		t.Error("another file has the same stamp")
	}
	if got := SampleLengths([]string{"mine"}); math.Abs(got[0]-1000./48000) > 1e-9 {
		t.Errorf("the file there is now lasts %v", got)
	}
	if rate, left, right, err = ReadSample("mine"); err != nil || rate != 48000 || len(left) != 1000 || right != nil {
		t.Errorf("what is there now is not read: %d, %d frames, %v", rate, len(left), err)
	}
	os.Remove(path)
	if _, ok := SampleStamp("mine"); ok {
		t.Error("a file that is gone has a stamp")
	}
	if _, _, _, err := ReadSample("mine"); err == nil {
		t.Error("a file that is gone is read")
	}
	if _, _, _, err := ReadSample("nosuch"); err == nil {
		t.Error("one that never was is read")
	}
}
