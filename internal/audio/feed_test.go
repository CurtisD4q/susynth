package audio

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fakeSource gives a ramp, a block at a time, as fast as it is read.
type fakeSource struct {
	mu   sync.Mutex
	next float32
	stop bool
}

func (f *fakeSource) Name() string           { return "fake" }
func (f *fakeSource) Latency() time.Duration { return 0 }
func (f *fakeSource) Close() error {
	f.mu.Lock()
	f.stop = true
	f.mu.Unlock()
	return nil
}
func (f *fakeSource) Read(p []float32) (int, error) {
	time.Sleep(2 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stop {
		return 0, errors.New("closed")
	}
	n := len(p) &^ 1
	for i := 0; i < n; i += 2 {
		f.next++
		p[i], p[i+1] = f.next, -f.next
	}
	return n, nil
}

func TestFeedGivesInputInOrder(t *testing.T) {
	f := NewFeed(&fakeSource{})
	defer f.Close()
	blk := make([]float32, 960)
	f.Take(blk) // before it has any in hand: silence
	for _, x := range blk {
		if x != 0 {
			t.Fatal("not silent before priming")
		}
	}
	time.Sleep(100 * time.Millisecond)
	f.Take(blk)
	for i := 2; i < len(blk); i += 2 {
		if blk[i] != blk[i-2]+1 || blk[i+1] != -blk[i] {
			t.Fatalf("frame %d: %v after %v", i/2, blk[i], blk[i-2])
		}
	}
	// held back to a bounded amount: it never falls far behind the source
	f.mu.Lock()
	held := len(f.buf)
	f.mu.Unlock()
	if held > FeedMax+feedSlack {
		t.Fatalf("holds %d samples", held)
	}
}

// With a PulseAudio server (CI has none), record what plays into a null
// sink from its monitor, and hear the tone come back.
func TestPulseInputRecords(t *testing.T) {
	if _, err := exec.LookPath("paplay"); err != nil {
		t.Skip("no paplay")
	}
	if !systemInputWorks() {
		t.Skip("no PulseAudio server")
	}
	src, err := OpenInput("pulseaudio")
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	// a 440 Hz tone, half a second
	wav := filepath.Join(t.TempDir(), "tone.wav")
	writeTone(t, wav)
	go exec.Command("paplay", wav).Run()
	buf := make([]float32, 4800)
	var peak float64
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && peak < 0.2 {
		n, err := src.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range buf[:n] {
			peak = math.Max(peak, math.Abs(float64(x)))
		}
	}
	if peak < 0.2 {
		t.Fatalf("heard nothing (peak %v); is the default source the null sink's monitor?", peak)
	}
}

func writeTone(t *testing.T, path string) {
	t.Helper()
	const rate = 48000
	n := 24000
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00data")
	size := n * 2
	b = append(b, byte(size), byte(size>>8), byte(size>>16), 0)
	for i := 0; i < n; i++ {
		v := int16(0.6 * 32767 * math.Sin(2*math.Pi*440*float64(i)/rate))
		b = append(b, byte(v), byte(v>>8))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The feed holds little to begin with, and more once it has run short, so
// the delay it adds settles just above what the engine's blocks need.
func TestFeedHoldsWhatItNeeds(t *testing.T) {
	f := NewFeed(&fakeSource{})
	defer f.Close()
	if l := f.Latency(); l != 10*time.Millisecond {
		t.Fatalf("starts %v behind, want 10ms", l)
	}
	time.Sleep(60 * time.Millisecond)
	big := make([]float32, 2*48*40) // a 40 ms block: more than it holds
	f.Take(big)
	if f.Short() != 1 {
		t.Fatalf("short %d times, want 1", f.Short())
	}
	if l := f.Latency(); l < 40*time.Millisecond || l > 50*time.Millisecond {
		t.Errorf("after a 40 ms block came up short it is %v behind, want a little over 40ms", l)
	}
	time.Sleep(150 * time.Millisecond) // in hand again
	f.Take(make([]float32, 2*48*200))  // nothing satisfies this
	if l := f.Latency(); l != 80*time.Millisecond {
		t.Errorf("it should stop at 80ms behind, not %v", l)
	}
}
