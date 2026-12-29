package engine

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// slowDisk is a file on a disk that takes its time over each write.
type slowDisk struct {
	*os.File
	takes func()
}

func (d slowDisk) Write(b []byte) (int, error) { d.takes(); return d.File.Write(b) }
func (d slowDisk) WriteAt(b []byte, at int64) (int, error) {
	d.takes()
	return d.File.WriteAt(b, at)
}

// onASlowDisk has the files of the test written so, once they are begun.
func onASlowDisk(t *testing.T, takes func()) {
	t.Helper()
	was := createWav
	t.Cleanup(func() { createWav = was })
	createWav = func(path string) (wavFile, error) {
		f, err := os.Create(path)
		begun := false
		return slowDisk{f, func() {
			if begun {
				takes()
			}
			begun = true // the first is the header, as it is made
		}}, err
	}
}

// aSmallStore has a recording's store hold so many seconds.
func aSmallStore(t *testing.T, seconds int) {
	was := storeSeconds
	t.Cleanup(func() { storeSeconds = was })
	storeSeconds = seconds
}

// play renders as an output does, a block each hundredth of a second, and gives the longest that one took.
func play(e *Engine, blocks int, each func(out []float32)) (longest time.Duration) {
	buf := make([]float32, 960)
	next := time.Now()
	for range blocks {
		began := time.Now()
		out := e.renderInto(buf)
		longest = max(longest, time.Since(began))
		if each != nil {
			each(out)
		}
		next = next.Add(10 * time.Millisecond)
		time.Sleep(time.Until(next))
	}
	return longest
}

// A disk that takes half a second for each write is not heard: no block waits for it. All of the sound is in the
// file, though the recording is stopped with much of it still to be written.
func TestASlowDiskIsNotHeard(t *testing.T) {
	onASlowDisk(t, func() { time.Sleep(500 * time.Millisecond) })
	longest := time.Hour
	for range 5 { // a computer with others at work holds a block up by itself, now and then
		path := filepath.Join(t.TempDir(), "take.wav")
		e := New()
		if err := e.StartRecording(path); err != nil {
			t.Fatal(err)
		}
		longest = min(longest, play(e, 300, nil))
		began := time.Now()
		d := e.EndRecording()
		if took := time.Since(began); took > 100*time.Millisecond {
			t.Errorf("stopping waits %v", took)
		}
		if d.Within(0) || e.Snapshot().Recording {
			t.Error("it is done at once, or goes on")
		}
		if long, err := d.Result(); err != nil || long != 3*time.Second || len(d.Gaps()) != 0 {
			t.Errorf("%v of 3 s, %v", long, err)
		}
		if n := heldFrames(t, path); n != 3*SampleRate {
			t.Errorf("%d frames of three seconds", n)
		}
		if longest < 5*time.Millisecond {
			return
		}
	}
	t.Errorf("a block took %v", longest)
}

// The file is, to the byte, what it was as each block was written by the thread that made it.
func TestARecordingHasTheSameBytes(t *testing.T) {
	aSmallStore(t, 2) // which goes round
	dir := t.TempDir()
	was, now := filepath.Join(dir, "was.wav"), filepath.Join(dir, "now.wav")
	w, err := NewWavWriter(was, SampleRate)
	if err != nil {
		t.Fatal(err)
	}
	wn, err := NewWavWriter(now, SampleRate)
	if err != nil {
		t.Fatal(err)
	}
	r := newTape(wn)
	at := 0
	for i := range 700 {
		block := make([]float32, 2*(1+i*7%960))
		for k := range block {
			block[k] = float32(math.Sin(float64(at)*0.013) * 0.7)
			at++
		}
		if err := w.Write(block); err != nil {
			t.Fatal(err)
		}
		for r.in.Load()-r.out.Load() > r.room/2 {
			time.Sleep(time.Millisecond) // it is made faster here than it is heard
		}
		r.put(block)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r.end()
	if _, err := (&Ending{r}).Result(); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(was)
	b, _ := os.ReadFile(now)
	if len(a) < 1<<20 || !bytes.Equal(a, b) {
		t.Errorf("%d bytes, and %d as it was", len(b), len(a))
	}
}

// A disk that stands for longer than the store lasts leaves a gap in the recording, which is silent, as
// long as what is missing, and told of once. What comes after it is in its place.
func TestAStoreThatIsFull(t *testing.T) {
	aSmallStore(t, 1)
	var disk sync.Mutex
	onASlowDisk(t, func() { disk.Lock(); disk.Unlock() }) //nolint:staticcheck // it waits for the disk
	path := filepath.Join(t.TempDir(), "take.wav")
	w, err := NewWavWriter(path, SampleRate)
	if err != nil {
		t.Fatal(err)
	}
	r := newTape(w)
	frame := 0
	put := func(blocks int) { // each frame says which it is
		for range blocks {
			b := make([]float32, 960)
			for i := range 480 {
				b[2*i], b[2*i+1] = float32(frame+1)/(1<<20), 0.5
				frame++
			}
			r.put(b)
		}
	}
	written := func() {
		for end := time.Now().Add(10 * time.Second); r.out.Load() != r.in.Load(); time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the store is not written")
			}
		}
	}
	put(100)
	written()
	disk.Lock()
	put(250) // two and a half seconds, of which one has room
	disk.Unlock()
	written()
	put(50)
	r.end()
	d := &Ending{r}
	if long, err := d.Result(); err != nil || long != 4*time.Second {
		t.Errorf("%v of 4 s: %v", long, err)
	}
	gaps := d.Gaps()
	if len(gaps) != 1 || gaps[0].Frames < 480*140 || gaps[0].Frames > 480*151 || gaps[0].At < 2*SampleRate-480 || len(d.Gaps()) != 0 {
		t.Fatalf("the gaps: %+v", gaps)
	}
	b, _ := os.ReadFile(path)
	if heldFrames(t, path) != frame {
		t.Fatalf("%d frames of %d", heldFrames(t, path), frame)
	}
	for i := range frame {
		at := wavHeader + i*wavBytesPerFrame
		left := float64(int32(binary.LittleEndian.Uint32(append([]byte{0}, b[at:at+3]...)))) / (1 << 31)
		want := float64(i+1) / (1 << 20)
		if g := gaps[0]; int64(i) >= g.At && int64(i) < g.At+g.Frames {
			want = 0
		}
		if math.Abs(left-want) > 1e-6 {
			t.Fatalf("frame %d is %v, want %v", i, left, want)
		}
	}
}

// A disk that never answers again holds nothing up: not the sound, not the stopping, not a new recording, of which
// there may be so many and no more.
func TestADiskThatNeverAnswers(t *testing.T) {
	aSmallStore(t, 1)
	back := make(chan struct{})
	onASlowDisk(t, func() { <-back })
	dir := t.TempDir()
	e := New()
	var ends []*Ending
	for i := range MostEnding {
		if _, err := e.StartNewRecording(filepath.Join(dir, "take.wav")); err != nil {
			t.Fatalf("recording %d: %v", i, err)
		}
		if long := play(e, 130, nil); long > 100*time.Millisecond {
			t.Errorf("a block took %v", long)
		}
		if v := e.Snapshot(); !v.Recording || v.RecTime != 1300*time.Millisecond {
			t.Errorf("it is shown as %v, %v long", v.Recording, v.RecTime)
		}
		began := time.Now()
		d := e.EndRecording()
		if d.Wait(20*time.Millisecond) || time.Since(began) > 2*time.Second || d.Left() == 0 {
			t.Errorf("it is waited for %v, with %v left", time.Since(began), d.Left())
		}
		ends = append(ends, d)
	}
	if _, err := e.StartNewRecording(filepath.Join(dir, "more.wav")); err == nil {
		t.Error("there is no end to the recordings that wait")
	}
	if _, err := os.Stat(filepath.Join(dir, "more.wav")); err == nil {
		t.Error("one that is refused leaves a file")
	}
	close(back) // it was only asleep
	for _, d := range ends {
		if long, err := d.Result(); err != nil || long != 1300*time.Millisecond {
			t.Errorf("%v, %v", long, err)
		}
	}
	if n := len(e.Endings()); n != 0 {
		t.Errorf("%d are waited for yet", n)
	}
	if _, err := e.StartNewRecording(filepath.Join(dir, "more.wav")); err != nil {
		t.Error(err)
	}
	e.StopRecording()
}

// A folder that is taken away, or a disk that fails, ends the recording and says why, as the sound goes on.
func TestADiskThatFailsLater(t *testing.T) {
	fail := false
	var mu sync.Mutex
	was := createWav
	t.Cleanup(func() { createWav = was })
	createWav = func(path string) (wavFile, error) {
		f, err := os.Create(path)
		return failsLater{f, func() bool { mu.Lock(); defer mu.Unlock(); return fail }}, err
	}
	e := New()
	if err := e.StartRecording(filepath.Join(t.TempDir(), "take.wav")); err != nil {
		t.Fatal(err)
	}
	play(e, 5, nil)
	mu.Lock()
	fail = true
	mu.Unlock()
	var err error
	for range 500 {
		play(e, 1, nil)
		if err = e.RecordingFailed(); err != nil {
			break
		}
	}
	if err == nil || e.RecordingFailed() != nil || e.Snapshot().Recording || e.EndRecording() != nil {
		t.Errorf("it is said once, and over: %v", err)
	}
}

type failsLater struct {
	*os.File
	is func() bool
}

func (f failsLater) Write(b []byte) (int, error) {
	if f.is() {
		return 0, &os.PathError{Op: "write", Path: f.Name(), Err: syscall.EIO}
	}
	return f.File.Write(b)
}

// Taking a block for the recording asks for no memory.
func TestRecordingAsksForNoMemory(t *testing.T) {
	aSmallStore(t, 20)
	w, err := NewWavWriter(filepath.Join(t.TempDir(), "take.wav"), SampleRate)
	if err != nil {
		t.Fatal(err)
	}
	r := newTape(w)
	block := make([]float32, 960)
	if n := testing.AllocsPerRun(1000, func() { r.put(block) }); n > 1 { // what its writer asks for is counted too
		t.Errorf("%v each time", n)
	}
	r.end()
	<-r.done
}
