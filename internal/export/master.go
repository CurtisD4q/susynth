package export

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/loudness"
)

// Target is how loud a file is to be: the loudness of the whole of it, in
// LUFS, and the highest its true peak may be, in dB against full scale.
type Target struct {
	LUFS, PeakDB float64
}

// Report is what was written: how loud it is and how high it goes, and,
// when it was mastered to a Target, what that took.
type Report struct {
	LUFS     float64 // the loudness of the whole, loudness.Silence for none
	TruePeak float64 // dB against full scale
	// Mastered: the sound was brought to a target. GainDB is how far it was
	// turned up (or down, below 0), Limited whether its peaks had to be held
	// down to stay under the target's, and Reached whether it is as loud as
	// was asked: sound whose peaks stand far above the rest cannot be made
	// loud without being squashed more than a limiter cleanly does.
	Mastered bool
	GainDB   float64
	Limited  bool
	Reached  bool
	Asked    float64 // the loudness asked for
}

// How near a target is near enough, and how many times the sound is gone
// through to get there.
const (
	lufsSlack = 0.1
	peakSlack = 0.05
	maxTries  = 5
)

// MaxLimitDB is the most a song's highest peak may be pushed into the
// limiter to make the song louder. Up to here a limiter turns peaks down
// cleanly; past it the drums go flat and the sound pumps, so a song that
// would need more is left quieter than was asked, and Report says so.
const MaxLimitDB = 8.0

// WriteTagged renders sound into the file at path, in the format its ending
// asks for. render is called once, and gives its sound to the function it
// is handed, block by block.
//
// With a target the sound is mastered to it. A song's loudness is known
// only when all of it has been heard, so the render is kept in a file
// beside path until it is, then turned up or down to the target's
// loudness with its peaks held under the target's by the master's
// limiter, and written. The file says what it is (tags), where its format
// can.
//
// ctx is done when the render is stopped. It is watched at every block, of
// the render and of the mastering after it, which for a long song takes as
// long again: stopped, nothing is left beside path, what was at path stays,
// and the error is ErrStopped.
func WriteTagged(ctx context.Context, path string, target *Target, tags Tags, render func(write func([]float32) error) error) (Report, error) {
	w, err := CreateTagged(path, tags)
	if err != nil {
		return Report{}, err
	}
	watch := func(w Writer) {
		if w, ok := w.(interface{ watch(context.Context) }); ok {
			w.watch(ctx)
		}
	}
	watch(w)
	// going is write while the render is not stopped
	going := func(write func([]float32) error) func([]float32) error {
		return func(s []float32) error {
			if ctx.Err() != nil {
				return ErrStopped
			}
			return write(s)
		}
	}
	fail := func(err error) (Report, error) { // what was at path stays
		w.Discard()
		return Report{}, err
	}
	if target == nil {
		m := loudness.New(true)
		if err := render(going(func(s []float32) error { m.Write(s); return w.Write(s) })); err != nil {
			return fail(err)
		}
		if ctx.Err() != nil {
			return fail(ErrStopped)
		}
		if err := w.Close(); err != nil {
			return Report{}, err
		}
		return Report{LUFS: m.Integrated(), TruePeak: m.TruePeak()}, nil
	}

	// the render, kept as it is
	tmp, err := os.CreateTemp(filepath.Dir(path), fmt.Sprintf(".master-%d-*.f32", os.Getpid()))
	if err != nil {
		return fail(err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	first := loudness.New(true)
	kept := bufio.NewWriterSize(tmp, 1<<16)
	var raw []byte
	err = render(going(func(s []float32) error {
		first.Write(s)
		raw = raw[:0]
		for _, v := range s {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
		}
		_, err := kept.Write(raw)
		return err
	}))
	if err == nil {
		err = kept.Flush()
	}
	if err != nil {
		return fail(err)
	}

	// pass goes through the kept render at a gain, under a ceiling, and
	// gives what comes out to sink
	pass := func(gainDB, ceiling float64, sink func([]float32) error) (rep Report, err error) {
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return rep, err
		}
		in := bufio.NewReaderSize(tmp, 1<<16)
		lim := engine.NewLimiter(ceiling)
		m := loudness.New(true)
		gain := float32(loudness.Gain(gainDB))
		late := 2 * engine.Latency() // the limiter's first samples are its delay: left out
		buf := make([]byte, 8*4800)
		block := make([]float32, 0, 2*4800)
		out := func(block []float32) error {
			if ctx.Err() != nil {
				return ErrStopped
			}
			for _, v := range block {
				if math.Abs(float64(v)) > ceiling {
					rep.Limited = true
					break
				}
			}
			lim.Process(block)
			if late > 0 {
				n := min(late, len(block))
				block, late = block[n:], late-n
			}
			m.Write(block)
			if sink != nil && len(block) > 0 {
				return sink(block)
			}
			return nil
		}
		for {
			n, rerr := io.ReadFull(in, buf)
			block = block[:0]
			for i := 0; i+3 < n; i += 4 {
				block = append(block, gain*math.Float32frombits(binary.LittleEndian.Uint32(buf[i:])))
			}
			if err := out(block); err != nil {
				return rep, err
			}
			if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
				break
			}
			if rerr != nil {
				return rep, rerr
			}
		}
		if err := out(make([]float32, 2*engine.Latency())); err != nil { // what the limiter still holds
			return rep, err
		}
		rep.LUFS, rep.TruePeak, rep.GainDB, rep.Mastered = m.Integrated(), m.TruePeak(), gainDB, true
		return rep, nil
	}

	gainDB, ceiling := 0.0, loudness.Gain(target.PeakDB)
	most := target.PeakDB - first.TruePeak() + MaxLimitDB // the gain that pushes the peak that far in
	if l := first.Integrated(); l > loudness.Silence {
		gainDB = min(target.LUFS-l, most)
		// nearer each time: louder where the limiter took loudness away, and
		// a lower ceiling where the sound between the samples went over it
		for try := 0; try < maxTries; try++ {
			rep, err := pass(gainDB, ceiling, nil)
			if err != nil {
				return fail(err)
			}
			over := rep.TruePeak - target.PeakDB
			if over <= peakSlack && math.Abs(rep.LUFS-target.LUFS) <= lufsSlack {
				break
			}
			if over > 0 {
				ceiling *= loudness.Gain(-over - peakSlack)
			}
			if gainDB == most && rep.LUFS < target.LUFS {
				break // as loud as it cleanly goes
			}
			gainDB = min(gainDB+target.LUFS-rep.LUFS, most)
		}
	}
	rep, err := pass(gainDB, ceiling, w.Write)
	if err == nil && rep.TruePeak > target.PeakDB+peakSlack {
		// still over, after all that: the peak is what must hold
		w.Discard()
		if w, err = CreateTagged(path, tags); err != nil {
			return Report{}, err
		}
		watch(w)
		ceiling *= loudness.Gain(target.PeakDB - rep.TruePeak - peakSlack)
		rep, err = pass(gainDB, ceiling, w.Write)
	}
	if err == nil && ctx.Err() != nil {
		err = ErrStopped
	}
	if err != nil {
		return fail(err)
	}
	if err := w.Close(); err != nil {
		return Report{}, err
	}
	rep.Reached = math.Abs(rep.LUFS-target.LUFS) <= 0.5
	rep.Asked = target.LUFS
	return rep, nil
}

// String says a report in a few words: "-14.0 LUFS, true peak -1.0 dBTP
// (mastered: turned up 3.2 dB, peaks limited)".
func (r Report) String() string {
	if r.LUFS <= loudness.Silence {
		return "silence"
	}
	s := fmt.Sprintf("%.1f LUFS, true peak %.1f dBTP", r.LUFS, r.TruePeak)
	if !r.Mastered {
		return s
	}
	way := "up"
	if r.GainDB < 0 {
		way = "down"
	}
	s += fmt.Sprintf(" (mastered: turned %s %.1f dB", way, math.Abs(r.GainDB))
	if r.Limited {
		s += ", peaks limited"
	}
	s += ")"
	if !r.Reached {
		s += fmt.Sprintf(" · quieter than the %g LUFS asked for: its peaks stand so far above the rest that more would squash them (over %g dB of limiting). Turn the quiet parts up, or the loud hits down, and it will go louder", r.Asked, MaxLimitDB)
	}
	return s
}
