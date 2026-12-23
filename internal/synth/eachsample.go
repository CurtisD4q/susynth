package synth

import (
	"os"
	"strconv"
)

// Recorded is a sample a set can play, by the name it plays it by.
type Recorded struct {
	Name string // sp \Name
	Own  bool   // one of Glicol's, which every copy of the program has
	Is   string // what file it is and as of when; "" for Own
	s    *Sample
}

// Recordings are Glicol's own samples and every file of the samples folder.
func Recordings() []Recorded {
	var out []Recorded
	for _, n := range BuiltinSamples() {
		out = append(out, Recorded{Name: n, Own: true})
	}
	for _, b := range Banks() {
		for i, s := range b.Samples {
			if s.path == "" {
				continue // made here: a chain's own sound, not a file
			}
			r := Recorded{Name: b.Name, s: s}
			if len(b.Samples) > 1 {
				r.Name += "_" + strconv.Itoa(i)
			}
			if st, err := os.Stat(s.path); err == nil {
				r.Is = s.path + "|" + strconv.FormatInt(st.Size(), 10) + "|" + strconv.FormatInt(st.ModTime().UnixNano(), 10)
			}
			out = append(out, r)
		}
	}
	return out
}

// Read is its sound, both sides as one, and its rate; nil where the file
// cannot be read.
func (r Recorded) Read() ([]float32, int) {
	s := r.s
	if r.Own {
		var err error
		if s, err = decodeBuiltin(r.Name); err != nil {
			return nil, 0
		}
	} else if s == nil || s.ensure() != nil {
		return nil, 0
	}
	loaded.Lock() // it can be let go for another at any time
	l, right, rate := s.Data, s.Right, s.Rate
	loaded.Unlock()
	if right == nil {
		return l, rate
	}
	out := make([]float32, len(l))
	for i := range out {
		out[i] = (l[i] + right[i]) / 2
	}
	return out, rate
}
