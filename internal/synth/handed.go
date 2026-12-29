package synth

import (
	"bytes"
	"errors"
	"fmt"
	"os"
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
		return int64(in.Frames) * 8
	}
	if s := findSample(name, 0); s != nil {
		return s.frames * 8
	}
	return 0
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
