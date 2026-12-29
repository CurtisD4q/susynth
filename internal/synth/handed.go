package synth

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sync"
)

// A sample as it is in its file, for voices that are not this program's to play (internal/voicehost). None of
// it is kept here.

// SampleStamp is another text when the file of a sample is another one, or has changed; ok is
// false where there is no sample of that name, or its file is gone.
func SampleStamp(name string) (stamp string, ok bool) {
	if IsBuiltinSample(name) {
		return "a module's", true
	}
	s := findSample(name, 0)
	if s == nil || s.path == "" {
		return "", false
	}
	fi, err := os.Stat(s.path)
	if err != nil {
		return "", false
	}
	return fmt.Sprintf("%s\n%d\n%d", s.path, fi.Size(), fi.ModTime().UnixNano()), true
}

// SampleBytes is how much a sample is as float32 values, at the most: as it was when its folder was
// read, and with two sides, which a file's header says and is not kept.
func SampleBytes(name string) int64 {
	if in, ok := builtinInfo()[name]; ok {
		return in.Frames * 8
	}
	if s := findSample(name, 0); s != nil {
		return s.frames * 8
	}
	return 0
}

// lengths are what files said of themselves, by the sample's path.
var lengths struct {
	sync.Mutex
	of map[string]length
}

type length struct {
	stamp   string
	seconds float64
}

// mostLooked is how many samples are looked at for whether their files have changed; where there are more, each
// is as long as when its folder was read.
const mostLooked = 2000

// SampleLengths are how many seconds samples last at their own speed, as their files are now: a file that
// has changed since it was last looked at has its header read again. 0 is one whose file does not say.
func SampleLengths(names []string) map[string]float64 {
	out := make(map[string]float64, len(names))
	for _, n := range names {
		out[n] = 0
		if s := findSample(n, 0); !IsBuiltinSample(n) && s != nil && s.path != "" {
			if out[n] = s.Seconds(); len(names) <= mostLooked {
				out[n] = fileSeconds(n, s.path)
			}
		} else if x, ok := SampleSeconds(n); ok {
			out[n] = x
		}
	}
	return out
}

func fileSeconds(name, path string) float64 {
	stamp, ok := SampleStamp(name)
	if !ok {
		return 0
	}
	lengths.Lock()
	defer lengths.Unlock()
	if at := lengths.of[path]; at.stamp == stamp {
		return at.seconds
	}
	at := length{stamp: stamp}
	if rate, frames, err := audioHeader(path); err == nil && rate > 0 {
		at.seconds = float64(frames) / float64(rate)
	}
	if lengths.of == nil {
		lengths.of = map[string]length{}
	}
	lengths.of[path] = at
	return at.seconds
}

// ReadSample reads a sample's file, whatever is in memory of it: what it is now. It is at
// the file's own rate, and right is nil where it is mono.
func ReadSample(name string) (rate int, left, right []float32, err error) {
	var s *Sample
	if IsBuiltinSample(name) {
		builtin.Lock()
		set := builtin.from[name]
		builtin.Unlock()
		b, err := set.FLAC(name)
		if err != nil {
			return 0, nil, nil, err
		}
		if s, err = decodeSound(".flac", bytes.NewReader(b), 0); err != nil {
			return 0, nil, nil, err
		}
		return s.Rate, s.Data, s.Right, nil
	}
	at := findSample(name, 0)
	if at == nil || at.path == "" {
		return 0, nil, nil, errors.New("there is no such sample")
	}
	f, err := openRegular(at.path)
	if err != nil {
		return 0, nil, nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil {
		return 0, nil, nil, err
	} else if fi.Size() > maxSampleFile {
		return 0, nil, nil, errTooBig
	}
	if s, err = decodeSound(at.path, f, 0); err != nil {
		return 0, nil, nil, err
	}
	return s.Rate, s.Data, s.Right, nil
}
