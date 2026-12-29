package engine

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/synth"
)

// smallDisk is a file on a disk with room for so many bytes more. As a
// full disk does, it takes the part of a write that fits.
type smallDisk struct {
	*os.File
	room int
}

func (d *smallDisk) Write(b []byte) (int, error) {
	if len(b) <= d.room {
		d.room -= len(b)
		return d.File.Write(b)
	}
	n, err := d.File.Write(b[:d.room])
	d.room = 0
	if err == nil {
		err = &os.PathError{Op: "write", Path: d.Name(), Err: syscall.ENOSPC}
	}
	return n, err
}

// onASmallDisk has the files of the test written on a disk with room for
// room bytes.
func onASmallDisk(t *testing.T, room int) {
	t.Helper()
	was := createWav
	t.Cleanup(func() { createWav = was })
	createWav = func(path string) (wavFile, error) {
		f, err := os.Create(path)
		return &smallDisk{File: f, room: room}, err
	}
}

// heldFrames checks that the file's header claims what the file holds, to
// the byte, and gives how many frames that is.
func heldFrames(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < wavHeader {
		t.Fatalf("a file of %d bytes, less than its header", len(b))
	}
	riff, data := int(binary.LittleEndian.Uint32(b[4:])), int(binary.LittleEndian.Uint32(b[40:]))
	if held := len(b) - wavHeader; data != held || riff != 36+held || held%wavBytesPerFrame != 0 {
		t.Fatalf("the header claims %d bytes of sound (RIFF %d) and the file holds %d", data, riff, held)
	}
	s, err := synth.ParseWAV(b)
	if err != nil {
		t.Fatal(err)
	}
	return len(s.Data)
}

// A recording that cannot start leaves no file: each try used to leave an
// empty one.
func TestARecordingThatCannotStartLeavesNoFile(t *testing.T) {
	for _, room := range []int{0, 20} {
		onASmallDisk(t, room)
		dir := t.TempDir()
		e := New()
		if err := e.StartRecording(filepath.Join(dir, "take.wav")); err == nil {
			t.Fatalf("room for %d bytes: it said it was recording", room)
		}
		if e.Snapshot().Recording {
			t.Errorf("room for %d bytes: the engine thinks it is recording", room)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("room for %d bytes: it left %s", room, left[0].Name())
		}
	}
}

// A recording cut off by a full disk is a whole file up to there: its
// header used to count what was still waiting to be written.
func TestARecordingCutOffSaysWhatItHolds(t *testing.T) {
	const room = 200_003 // ends inside a frame
	onASmallDisk(t, room)
	path := filepath.Join(t.TempDir(), "take.wav")
	e := New()
	if err := e.StartRecording(path); err != nil {
		t.Fatal(err)
	}
	e.Play()
	for range 200 {
		e.Render(480)
	}
	for end := time.Now().Add(10 * time.Second); e.RecordingFailed() == nil; time.Sleep(time.Millisecond) { // it is written beside the sound
		if time.Now().After(end) {
			t.Fatal("the disk filled and nothing said so")
		}
	}
	if e.Snapshot().Recording {
		t.Error("the engine thinks it is recording")
	}
	if got, want := heldFrames(t, path), (room-wavHeader)/wavBytesPerFrame; got != want {
		t.Errorf("%d frames kept of the %d that fitted", got, want)
	}
}

// The same when the end does not fit as the recording is stopped by hand.
func TestARecordingWhoseEndDoesNotFit(t *testing.T) {
	const room = 1000
	onASmallDisk(t, room)
	path := filepath.Join(t.TempDir(), "take.wav")
	e := New()
	if err := e.StartRecording(path); err != nil {
		t.Fatal(err)
	}
	e.Render(480) // held, not written yet
	d, err := e.StopRecording()
	if err == nil {
		t.Fatal("the end did not fit and it said all was saved")
	}
	frames := heldFrames(t, path)
	if want := (room - wavHeader) / wavBytesPerFrame; frames != want {
		t.Errorf("%d frames kept of the %d that fitted", frames, want)
	}
	if got := int(d.Seconds()*SampleRate + 0.5); got != frames {
		t.Errorf("it says %d frames were kept, and the file holds %d", got, frames)
	}
}

// With room for the header and no sound, there is no file to keep.
func TestARecordingOfNothingIsNotKept(t *testing.T) {
	onASmallDisk(t, wavHeader+3)
	dir := t.TempDir()
	e := New()
	if err := e.StartRecording(filepath.Join(dir, "take.wav")); err != nil {
		t.Fatal(err)
	}
	e.Render(480)
	if _, err := e.StopRecording(); err == nil {
		t.Fatal("no sound fitted and it said it was saved")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("it left %s", left[0].Name())
	}
}

// A recording longer than a WAV's header can count says "to the end of the
// file". The count went round and began again: other programs found 51
// minutes in one of five hours.
func TestAVeryLongRecordingIsNotSaidToBeShort(t *testing.T) {
	const most = (1<<32 - 1 - 36) / wavBytesPerFrame // the most frames that can be counted
	for frames, want := range map[int64][2]uint32{
		0:                     {36, 0},
		SampleRate * 3600:     {36 + SampleRate*3600*wavBytesPerFrame, SampleRate * 3600 * wavBytesPerFrame},
		most:                  {36 + most*wavBytesPerFrame, most * wavBytesPerFrame},
		most + 1:              {1<<32 - 1, 1<<32 - 1},
		SampleRate * 3600 * 5: {1<<32 - 1, 1<<32 - 1},
	} {
		h := (&WavWriter{sr: SampleRate, frames: frames}).header()
		if got := [2]uint32{binary.LittleEndian.Uint32(h[4:]), binary.LittleEndian.Uint32(h[40:])}; got != want {
			t.Errorf("%d frames: the header says %v, want %v", frames, got, want)
		}
	}
}

// A recording that is cut off, as the computer goes out, has a header that says what the file holds, to within a second.
func TestARecordingThatIsCutOffIsWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	w, err := NewWavWriter(path, 48000)
	if err != nil {
		t.Fatal(err)
	}
	for range 250 { // two and a half seconds
		if err := w.Write(make([]float32, 960)); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(path) // and never closed
	if err != nil {
		t.Fatal(err)
	}
	if said := int(binary.LittleEndian.Uint32(b[40:])); said != 2*48000*wavBytesPerFrame || said > len(b)-wavHeader {
		t.Errorf("the header says %d bytes, of %d", said, len(b)-wavHeader)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if n := heldFrames(t, path); n != 120000 {
		t.Errorf("%d frames", n)
	}
}
