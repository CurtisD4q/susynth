// Package flacenc writes FLAC, the free lossless audio format: what is
// decoded from the file is, to the bit, what was written to it. It is a
// plain encoder of the format's fixed predictors and Rice codes, for
// sound of 24 bits (or fewer) and a few channels; a file is about half
// the size of the same sound as WAV.
package flacenc

import (
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
	"math/bits"
)

// blockSize is how many frames of sound one FLAC frame holds.
const blockSize = 4096

// Encoder writes one FLAC stream. Its header says how long the sound is
// and how to check it, which are known only at the end, so it writes to
// something it can go back in: a file.
type Encoder struct {
	w        io.WriteSeeker
	channels int
	bps      int // bits a sample
	rate     int

	pend               [][]int32 // samples waiting for a full block, by channel
	frame              uint64    // FLAC frames written
	samples            uint64
	minFrame, maxFrame int
	sum                hash.Hash
	raw                []byte
	bw                 bitWriter
	err                error
	comments           []string // NAME=value, for the stream's VORBIS_COMMENT block
}

// NewTagged begins a FLAC stream of sound at rate frames a second, with
// channels (1 to 8) and bits a sample (8 to 24).
// comments are its tags, each NAME=value (TITLE=…, ARTIST=…, ALBUM=…),
// as players read them; nil for none.
func NewTagged(w io.WriteSeeker, rate, channels, bitsPerSample int, comments []string) (*Encoder, error) {
	if channels < 1 || channels > 8 || bitsPerSample < 8 || bitsPerSample > 24 || rate < 1 || rate > 655350 {
		return nil, fmt.Errorf("flac: cannot write %d channels of %d bits at %d Hz", channels, bitsPerSample, rate)
	}
	e := &Encoder{w: w, channels: channels, bps: bitsPerSample, rate: rate, pend: make([][]int32, channels), sum: md5.New(), comments: comments}
	if _, err := w.Write(e.header()); err != nil {
		return nil, err
	}
	return e, nil
}

// header is the stream's marker and its STREAMINFO block.
func (e *Encoder) header() []byte {
	h := make([]byte, 0, 42)
	h = append(h, "fLaC"...)
	last := byte(0x80) // STREAMINFO, 34 bytes: the last metadata block, unless there are tags
	if len(e.comments) > 0 {
		last = 0
	}
	h = append(h, last, 0, 0, 34)
	h = binary.BigEndian.AppendUint16(h, blockSize)
	h = binary.BigEndian.AppendUint16(h, blockSize)
	h = append(h, byte(e.minFrame>>16), byte(e.minFrame>>8), byte(e.minFrame))
	h = append(h, byte(e.maxFrame>>16), byte(e.maxFrame>>8), byte(e.maxFrame))
	// 20 bits of rate, 3 of channels-1, 5 of bits-1, 36 of how many frames
	v := uint64(e.rate)<<44 | uint64(e.channels-1)<<41 | uint64(e.bps-1)<<36 | e.samples&(1<<36-1)
	h = binary.BigEndian.AppendUint64(h, v)
	h = e.sum.Sum(h)
	if len(e.comments) == 0 {
		return h
	}
	// VORBIS_COMMENT (block 4, the last): who made the stream, then each
	// tag, every length 32 bits with the low byte first
	const vendor = "susynth-glicol"
	c := binary.LittleEndian.AppendUint32(nil, uint32(len(vendor)))
	c = append(c, vendor...)
	c = binary.LittleEndian.AppendUint32(c, uint32(len(e.comments)))
	for _, s := range e.comments {
		c = binary.LittleEndian.AppendUint32(c, uint32(len(s)))
		c = append(c, s...)
	}
	h = append(h, 0x84, byte(len(c)>>16), byte(len(c)>>8), byte(len(c)))
	return append(h, c...)
}

// Write takes sound as frames of interleaved samples: frame 0's left,
// frame 0's right, frame 1's left… Each is within the stream's bits.
func (e *Encoder) Write(interleaved []int32) error {
	if e.err != nil {
		return e.err
	}
	if len(interleaved)%e.channels != 0 {
		return errors.New("flac: a part of a frame was written")
	}
	// the check of the whole sound: its samples as little-endian bytes
	width := (e.bps + 7) / 8
	e.raw = e.raw[:0]
	for _, s := range interleaved {
		for b := 0; b < width; b++ {
			e.raw = append(e.raw, byte(s>>(8*b)))
		}
	}
	e.sum.Write(e.raw)
	for i, s := range interleaved {
		c := i % e.channels
		e.pend[c] = append(e.pend[c], s)
	}
	for len(e.pend[0]) >= blockSize {
		if e.err = e.writeFrame(blockSize); e.err != nil {
			return e.err
		}
	}
	return nil
}

// Close writes what is left and the header's last words. It does not close
// what it wrote to.
func (e *Encoder) Close() error {
	if e.err != nil {
		return e.err
	}
	if n := len(e.pend[0]); n > 0 {
		if e.err = e.writeFrame(n); e.err != nil {
			return e.err
		}
	}
	if _, err := e.w.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := e.w.Write(e.header()); err != nil {
		return err
	}
	_, err := e.w.Seek(0, io.SeekEnd)
	e.err = errors.New("flac: the stream is closed")
	return err
}

// writeFrame writes the first n frames waiting as one FLAC frame.
func (e *Encoder) writeFrame(n int) error {
	b := &e.bw
	b.reset()
	b.put(0xFFF8, 16) // sync, and blocks of one size
	if n == blockSize {
		b.put(0b1100, 4) // 256 << 4 frames
	} else {
		b.put(0b0111, 4) // their number, less one, in 16 bits below
	}
	b.put(0, 4) // the rate is the header's
	b.put(uint64(e.channels-1), 4)
	b.put(uint64(map[int]int{8: 1, 12: 2, 16: 4, 20: 5, 24: 6}[e.bps]), 3) // 0: the header's
	b.put(0, 1)
	b.utf8(e.frame)
	if n != blockSize {
		b.put(uint64(n-1), 16)
	}
	b.put(uint64(crc8(b.buf)), 8)
	for c := 0; c < e.channels; c++ {
		e.subframe(e.pend[c][:n])
		e.pend[c] = e.pend[c][:copy(e.pend[c], e.pend[c][n:])]
	}
	b.align()
	b.put(uint64(crc16(b.buf)), 16)
	if _, err := e.w.Write(b.buf); err != nil {
		return err
	}
	if size := len(b.buf); e.frame == 0 || size < e.minFrame {
		e.minFrame = size
	}
	e.maxFrame = max(e.maxFrame, len(b.buf))
	e.frame++
	e.samples += uint64(n)
	return nil
}

// subframe writes one channel of a frame: as one number when it is all
// the same (silence), as the errors of the fixed predictor that leaves the
// smallest, Rice-coded, or as it is when that would be no smaller.
func (e *Encoder) subframe(s []int32) {
	b := &e.bw
	same := true
	for _, v := range s {
		if v != s[0] {
			same = false
			break
		}
	}
	if same {
		b.put(0b0000000_0, 8) // CONSTANT
		b.put(uint64(uint32(s[0]))&(1<<e.bps-1), e.bps)
		return
	}
	order, res := bestFixed(s)
	k, size := riceParam(res)
	if order >= len(s) || uint64(order*e.bps)+size >= uint64(len(s)*e.bps) {
		b.put(0b0000001_0, 8) // VERBATIM
		for _, v := range s {
			b.put(uint64(uint32(v))&(1<<e.bps-1), e.bps)
		}
		return
	}
	b.put(uint64(0b001000|order)<<1, 8) // FIXED, of this order
	for _, v := range s[:order] {
		b.put(uint64(uint32(v))&(1<<e.bps-1), e.bps)
	}
	if k > 14 {
		b.put(0b01, 2) // Rice codes with 5-bit parameters
		b.put(0, 4)    // one partition
		b.put(uint64(k), 5)
	} else {
		b.put(0b00, 2)
		b.put(0, 4)
		b.put(uint64(k), 4)
	}
	for _, r := range res {
		u := uint64(uint32(r<<1) ^ uint32(r>>31)) // 0, -1, 1, -2… as 0, 1, 2, 3…
		b.unary(u >> k)
		b.put(u&(1<<k-1), k)
	}
}

// bestFixed finds the fixed predictor (of order 0 to 4: the sample itself,
// its difference from the one before, the difference of differences…)
// whose errors are smallest in sum, and gives those errors.
func bestFixed(s []int32) (order int, res []int32) {
	var sum [5]uint64
	for i := 4; i < len(s); i++ {
		a, b1, c, d, x := int64(s[i-4]), int64(s[i-3]), int64(s[i-2]), int64(s[i-1]), int64(s[i])
		sum[0] += abs(x)
		sum[1] += abs(x - d)
		sum[2] += abs(x - 2*d + c)
		sum[3] += abs(x - 3*d + 3*c - b1)
		sum[4] += abs(x - 4*d + 6*c - 4*b1 + a)
	}
	for o := 1; o <= 4; o++ {
		if sum[o] < sum[order] {
			order = o
		}
	}
	if order > len(s) {
		order = 0
	}
	res = make([]int32, 0, len(s)-order)
	for i := order; i < len(s); i++ {
		x := int64(s[i])
		switch order {
		case 1:
			x -= int64(s[i-1])
		case 2:
			x -= 2*int64(s[i-1]) - int64(s[i-2])
		case 3:
			x -= 3*int64(s[i-1]) - 3*int64(s[i-2]) + int64(s[i-3])
		case 4:
			x -= 4*int64(s[i-1]) - 6*int64(s[i-2]) + 4*int64(s[i-3]) - int64(s[i-4])
		}
		res = append(res, int32(x))
	}
	return order, res
}

func abs(x int64) uint64 {
	if x < 0 {
		return uint64(-x)
	}
	return uint64(x)
}

// riceParam is the Rice parameter that codes res in the fewest bits, and
// how many bits that is, the residual's own header included.
func riceParam(res []int32) (k int, size uint64) {
	var sum uint64
	for _, r := range res {
		sum += uint64(uint32(r<<1) ^ uint32(r>>31))
	}
	// near the mean's size in bits; the ones either side are tried too
	guess := 0
	if len(res) > 0 && sum > uint64(len(res)) {
		guess = bits.Len64(sum/uint64(len(res))) - 1
	}
	best := ^uint64(0)
	for try := max(0, guess-1); try <= min(30, guess+1); try++ {
		n := uint64(len(res)) * uint64(try+1)
		for _, r := range res {
			n += uint64(uint32(r<<1)^uint32(r>>31)) >> try
		}
		if n < best {
			best, k = n, try
		}
	}
	return k, best + 11
}

// bitWriter gathers bits, the highest first.
type bitWriter struct {
	buf  []byte
	free int // bits of the last byte not yet used
}

func (b *bitWriter) reset() { b.buf, b.free = b.buf[:0], 0 }

// put writes the low n bits of v.
func (b *bitWriter) put(v uint64, n int) {
	for n > 0 {
		if b.free == 0 {
			b.buf = append(b.buf, 0)
			b.free = 8
		}
		take := min(n, b.free)
		b.buf[len(b.buf)-1] |= byte(v>>(n-take)&(1<<take-1)) << (b.free - take)
		b.free -= take
		n -= take
	}
}

// unary writes q as that many zeros and a one.
func (b *bitWriter) unary(q uint64) {
	for ; q >= 32; q -= 32 {
		b.put(0, 32)
	}
	b.put(1, int(q)+1)
}

func (b *bitWriter) align() { b.free = 0 }

// utf8 writes a number as FLAC numbers its frames: as UTF-8 would, up to
// 36 bits.
func (b *bitWriter) utf8(v uint64) {
	if v < 0x80 {
		b.put(v, 8)
		return
	}
	n := 2 // bytes
	for ; n < 7 && v >= 1<<(5*n+1); n++ {
	}
	lead := byte(0xFF) << (8 - n)
	b.put(uint64(lead)|v>>(6*(n-1)), 8)
	for i := n - 2; i >= 0; i-- {
		b.put(0x80|v>>(6*i)&0x3F, 8)
	}
}

func crc8(p []byte) byte {
	var c byte
	for _, x := range p {
		c ^= x
		for i := 0; i < 8; i++ {
			if c&0x80 != 0 {
				c = c<<1 ^ 0x07
			} else {
				c <<= 1
			}
		}
	}
	return c
}

func crc16(p []byte) uint16 {
	var c uint16
	for _, x := range p {
		c ^= uint16(x) << 8
		for i := 0; i < 8; i++ {
			if c&0x8000 != 0 {
				c = c<<1 ^ 0x8005
			} else {
				c <<= 1
			}
		}
	}
	return c
}
