package voicehelp

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Samples that are not the helper's own: those of the person who plays, whose files susynth finds and reads.
// A helper that can sound them says so (Names.Own), and is then handed each before a note
// strikes it, in memory that nobody can write to. It opens no file of the person's.

// Sound is a recording, as it is in its file: at its own rate, Right nil where it is mono.
type Sound struct {
	Rate        int
	Left, Right []float32
}

// Sampler is Voices that sound a recording they are handed. A Source whose Voices are so
// says it in its Names (Own).
type Sampler interface {
	// Sample is Start for a note that strikes s, whatever sample of the helper's own has
	// the name of its Drum. s is not to be changed: other notes sound it too.
	Sample(ev lang.Event, s *Sound) (Voice, error)
}

const (
	// MostSample is the most bytes of one recording, of 4 a sample.
	MostSample = beside.MaxRegion
	// MostSamples is how many a helper is handed at once, and MostHeld how many bytes
	// they are together.
	MostSamples, MostHeld = 1024, 256 << 20
)

// ErrNoSound is of a recording that has not a frame.
var ErrNoSound = errors.New("there is no sound in it")

// Size is how many bytes it is as it crosses.
func (s *Sound) Size() int { return 4 * (len(s.Left) + len(s.Right)) }

func (s *Sound) check() error {
	switch {
	case s.Rate < 1000 || s.Rate > 384000:
		return fmt.Errorf("it has %d frames a second", s.Rate)
	case len(s.Left) == 0:
		return ErrNoSound
	case s.Right != nil && len(s.Right) != len(s.Left):
		return errors.New("its sides are not as long as each other")
	case s.Size() > MostSample:
		return fmt.Errorf("it is more than %d MB of sound", MostSample>>20)
	}
	return nil
}

func bytesOf(x []float32) []byte {
	if len(x) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&x[0])), 4*len(x))
}

// ---- susynth's end

// handed is a recording on its way to the helper.
type handed struct {
	mem  *beside.Given
	done func(error)
}

// Hand gives the helper a recording by a name, in the place of the one it had by it, if it had one. It waits
// for the copying, and not for the helper: done is called once, when that has it or will not.
func (l *Line) Hand(name string, s *Sound, done func(error)) error {
	if !l.names.Own {
		return errors.New("the voices take no samples")
	}
	if name == "" || name != Words(name) {
		return errors.New("a sample whose name is not a word")
	}
	if err := s.check(); err != nil {
		return err
	}
	mem, err := beside.Give("susynth-sample", s.Size(), func(w io.Writer) error {
		if _, err := w.Write(bytesOf(s.Left)); err != nil {
			return err
		}
		_, err := w.Write(bytesOf(s.Right))
		return err
	})
	if err != nil {
		return err
	}
	sides := 1
	if s.Right != nil {
		sides = 2
	}
	l.mu.Lock()
	if l.why != nil {
		defer l.mu.Unlock()
		mem.Close()
		return l.why
	}
	if l.last == math.MaxUint32 { // the next helper counts from 1 again
		l.mu.Unlock()
		mem.Close()
		l.End(errNumbers)
		return ErrGone
	}
	l.last++
	id := strconv.FormatUint(l.last, 10)
	if l.handed == nil {
		l.handed = map[string]handed{}
	}
	l.handed[id] = handed{mem, done}
	l.mu.Unlock()
	l.send("sample", id, name, strconv.Itoa(s.Rate), strconv.Itoa(sides), strconv.Itoa(len(s.Left)), mem.Path)
	return nil
}

// LetGo has the helper forget the recording it was handed by a name.
func (l *Line) LetGo(name string) { l.send("unsample", name) }

// heardOf takes what the helper says of a recording: that it has it, or why not.
func (l *Line) heardOf(id string, why error) error {
	l.mu.Lock()
	h, ok := l.handed[id]
	delete(l.handed, id)
	l.mu.Unlock()
	if !ok {
		return errors.New("it wrote a line that is of nothing")
	}
	h.mem.Close() // it has been read, or is not going to be
	h.done(why)
	return nil
}

// ---- the helper's end

// shelf is what a helper has been handed. A note that sounds one keeps it, whatever comes in its place.
type shelf struct {
	mu   sync.Mutex
	have map[string]*Sound
	size int
}

func (s *shelf) get(name string) *Sound {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.have[name]
}

// put has x by a name, or nothing (nil).
func (s *shelf) put(name string, x *Sound) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	was, n, size := s.have[name], len(s.have), s.size
	if was != nil {
		n, size = n-1, size-was.Size()
	}
	if x == nil {
		delete(s.have, name)
		s.size = size
		return nil
	}
	if n >= MostSamples || size+x.Size() > MostHeld {
		return fmt.Errorf("there is no room for it: samples may be %d together, and %d MB", MostSamples, MostHeld>>20)
	}
	if s.have == nil {
		s.have = map[string]*Sound{}
	}
	s.have[name], s.size = x, size+x.Size()
	return nil
}

// takes does what the lines of recordings say, in their order, beside whoever reads the lines:
// to copy a long one takes a moment.
func (s *shelf) takes(lines <-chan []string, say func(...string)) {
	for f := range lines {
		if f[0] == "unsample" {
			s.put(f[1], nil)
			continue
		}
		x, err := received(f)
		if err == nil {
			err = s.put(f[2], x)
		}
		if err != nil {
			say("untaken", f[1], Words(err.Error()))
			continue
		}
		say("took", f[1])
	}
}

// sampleLine parts a line of a recording into its fields; nil where it is none.
func sampleLine(line string) []string {
	f := strings.Split(line, "\t")
	if f[0] == "sample" && len(f) == 7 && f[2] != "" || f[0] == "unsample" && len(f) == 2 {
		return f
	}
	return nil
}

func received(f []string) (*Sound, error) {
	rate, err1 := strconv.Atoi(f[3])
	sides, err2 := strconv.Atoi(f[4])
	frames, err3 := strconv.Atoi(f[5])
	if errors.Join(err1, err2, err3) != nil || sides < 1 || sides > 2 || frames < 1 || frames > MostSample/4/sides {
		return nil, errors.New("it is not of a size that a sample has")
	}
	x := &Sound{Rate: rate}
	err := beside.Read(f[6], 4*sides*frames, func(b []byte) {
		all := slices.Clone(beside.Float32s(b))
		for i, v := range all {
			if !(v < loudest && v > -loudest) {
				all[i] = 0 // no sound at all, as a file can have it
			}
		}
		x.Left = all[:frames:frames]
		if sides == 2 {
			x.Right = all[frames:]
		}
	})
	if err != nil {
		return nil, err
	}
	return x, x.check()
}
