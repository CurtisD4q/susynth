package live

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// longFLAC is a small file with a long sound in it: frames of 65,535
// samples, all alike.
func longFLAC(frames int) []byte {
	b := []byte("fLaC\x80\x00\x00\x22\xff\xff\xff\xff\x00\x00\x00\x00\x00\x00")
	b = binary.BigEndian.AppendUint64(b, 384000<<44|15<<36)
	b = append(b, make([]byte, 16)...)
	for range frames {
		b = append(b, 0xff, 0xf8, 0x70, 0, 0, 0xff, 0xfe, 0, 0, 0x10, 0, 0, 0)
	}
	return b
}

// Sounds that take long to read are not waited for: the run ends, what
// plays plays on, and an "again" note says when to run the code again. The
// same code run meanwhile waits for the same reading.
func TestLongSoundsAreReadBesideThePlaying(t *testing.T) {
	dir := ownFolders(t)
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "long.flac"), longFLAC(100), 0o644); err != nil {
		t.Fatal(err)
	}
	synth.LoadSamples(dir)
	was := soundsWait
	t.Cleanup(func() { soundsWait = was })
	soundsWait = time.Millisecond
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run("o: saw 110 >> mul 0.2", 0)
	play(s, 0.2)
	s.Notes()
	code := "o: seq 60 >> sp \\long >> mul 0.5"
	s.Run(code, 0)
	id := s.Run(code, 0) // pressed twice
	var got []Note
	for range 800 {
		if got = append(got, s.Notes()...); strings.Contains(kinds(got), "again") {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if last := got[len(got)-1]; last.Kind != "again" || last.RunID != id || strings.Count(kinds(got), "reading the sounds") != 2 {
		t.Fatalf("one again note, for the last run, was expected:\n%s", kinds(got))
	}
	if peak(play(s, 0.1)) < 0.05 {
		t.Error("what played did not play on")
	}
	soundsWait = time.Minute
	s.Run(code, 0)
	play(s, 0.1)
	if ns := kinds(s.Notes()); !strings.Contains(ns, "ran") {
		t.Errorf("run again, it is not taken in:\n%s", ns)
	}
}

// That a set's sounds are being read is said before it is said that they are there, however
// quickly that is: else the person is left with "it plays when they are read" of a set that plays.
func TestReadingIsSaidBeforeItIsDone(t *testing.T) {
	dir := ownFolders(t)
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "long.flac"), longFLAC(1), 0o644); err != nil {
		t.Fatal(err)
	}
	synth.LoadSamples(dir)
	was := soundsWait
	t.Cleanup(func() { soundsWait = was })
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	code, waited := "o: seq 60 >> sp \\long >> mul 0.5", 0
	for turn := range 1500 {
		soundsWait = time.Duration(turn%50) * 10 * time.Microsecond // about as long as reading it takes
		_, _, ready := s.soundsFor(turn+1, code, nil)
		if ready {
			s.Notes()
			continue
		}
		waited++
		var got []Note
		for end := time.Now().Add(20 * time.Second); !strings.Contains(kinds(got), "again") && time.Now().Before(end); time.Sleep(20 * time.Microsecond) {
			got = append(got, s.Notes()...)
		}
		if len(got) != 2 || !strings.Contains(got[0].Text, "reading the sounds") || got[1].Kind != "again" {
			t.Fatalf("turn %d: it is said\n%s", turn, kinds(got))
		}
	}
	if waited < 20 {
		t.Errorf("only %d of the runs did not wait for their sounds", waited)
	}
}

// Sounds that no engine could hold together are refused in words, and no
// more of them are read than show it.
func TestSoundsTooLongTogether(t *testing.T) {
	was := maxTogether
	t.Cleanup(func() { maxTogether = was })
	maxTogether = 1000
	_, notes, _ := render(t, "a: seq 60 >> sp \\test_kick\nb: seq 60 >> sp \\test_snare_0\nc: seq 60 >> sp \\test_string", 0.2)
	if len(notes) != 1 || notes[0].Kind != "err" || !strings.Contains(notes[0].Text, "too long to play together") {
		t.Errorf("said:\n%s", kinds(notes))
	}
}

// Sounds asked for and then not wanted, because the code was run again with
// others before their turn came, are not read: only those being read when
// the others were asked for, and the last. And sounds read for a run that
// does not come, as the playing was stopped, are not kept.
func TestSoundsNoLongerWantedAreNotRead(t *testing.T) {
	dir := ownFolders(t)
	os.MkdirAll(dir, 0o755)
	// the first takes longer to read than it takes to ask for the others
	for name, frames := range map[string]int{"long": 400, "longer": 100, "longest": 100} {
		if err := os.WriteFile(filepath.Join(dir, name+".flac"), longFLAC(frames), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	synth.LoadSamples(dir)
	was := soundsWait
	t.Cleanup(func() { soundsWait = was })
	soundsWait = time.Millisecond
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run("o: saw 110 >> mul 0.2", 0)
	play(s, 0.2)
	s.Notes()
	before := s.reads.Load()
	s.Run("o: seq 60 >> sp \\long >> mul 0.5", 0)
	s.Run("o: seq 60 >> sp \\longer >> mul 0.5", 0)
	id := s.Run("o: seq 60 >> sp \\longest >> mul 0.5", 0)
	var got []Note
	for range 1600 {
		if got = append(got, s.Notes()...); strings.Contains(kinds(got), "again") {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if last := got[len(got)-1]; last.Kind != "again" || last.RunID != id || strings.Count(kinds(got), "again") != 1 {
		t.Fatalf("one again note, for the last run, was expected:\n%s", kinds(got))
	}
	if n := s.reads.Load() - before; n != 2 {
		t.Errorf("sounds were read %d times: twice was expected, the first and the last", n)
	}
	s.Stop(true)
	s.mu.Lock()
	kept := s.reading
	s.mu.Unlock()
	if kept != nil {
		t.Error("stopped, the sounds that were read are kept")
	}
}
