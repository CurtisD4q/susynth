// Package voicehelp is how susynth has a module's helper sound the notes of its
// language: the synths and samples the language's sets name. Both ends are here.
// The helper's main gives Serve its voices, and susynth's end is a Line, with a
// Player on it for each set that plays. docs/voices.md has the same for one who
// writes a helper without this package.
//
// susynth starts the module's helper once more for this, with the word Arg, so
// that voices that fail stop neither the effects nor the language. The two talk
// in lines over the helper's input and output, whose fields are parted by tabs:
//
//	hello susynth-voices 1       the helper's first line
//	names                        what can it sound?
//	                               -> names NAMES
//	open    ID RATE PATH         a player called ID, at RATE frames a second,
//	                             with the memory at PATH to share
//	                               -> opened ID, or refused ID WORDS
//	notes   ID GIVEN             notes to sound, and how far they are all given
//	restart ID ERA FRAME         forget all of it: ERA begins, at FRAME
//	close   ID                   it is done with
//	sample  ID NAME RATE SIDES FRAMES PATH
//	                             a sample of the person's own, in the memory at
//	                             PATH, by a name (only to one whose NAMES say Own)
//	                               -> took ID, or untaken ID WORDS
//	unsample NAME                it is not played any more
//
// and what the helper says unasked:
//
//	wrong   ID LINE WORDS        a note cannot be sounded, or went wrong; LINE
//	                             is the note's in the set (0: nowhere known)
//	late    ID N                 N notes came too late, and were left out
//	say     WORDS                a line for the person
//
// NAMES is a Names and GIVEN a Given, as JSON. Neither holds a set's text: a
// helper is given names and numbers.
//
// # The sound
//
// It comes back in the memory (Mem): a ring for each part, that the helper fills
// a tenth of a second ahead of what is heard, and susynth's thread only copies
// from. So a helper that is slow, or gone, holds up nothing.
//
// Time is in frames from the start of an era, and an era begins as the player is
// opened (0) and with each restart. Two marks have both in one word: Made, how
// far the helper has made every part's sound, and Read, how far susynth has read
// it. The helper makes no more than what lies before the time all notes are
// given up to, and no more than a tenth of a second past Read.
package voicehelp

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"
	"unsafe"

	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Protocol and Version are what the helper greets with.
const (
	Protocol = "susynth-voices"
	Version  = 1
)

// Arg is what susynth starts a module's helper with to have its voices, as
// langhelp.Arg has its language, and no word its effects.
const Arg = "voices"

const (
	// Slots is how many parts of a set can sound together: each has a slot
	// of the memory, which susynth gives out.
	Slots = 64
	// RingFrames is how many frames of a part's sound a slot holds. A
	// frame's place in it is its number modulo this.
	RingFrames = 1 << 14
	// MostFrames is the most frames that are read at once.
	MostFrames = 4096
	// Chunk is the most frames that are made at once.
	Chunk = 480
	// MostRate is the most frames a second.
	MostRate = 96000
	// Late is how late a note may come, in seconds, against what is made
	// already, and still be started at once.
	Late = 0.05
	// MostNotes is the most notes that wait in a helper for their moment, and
	// MostVoices the most that sound together in a player.
	MostNotes, MostVoices = 16384, 256
)

// MostLine is the longest line either writes.
const MostLine = 16 << 20

// AheadOf is how many frames past what is read are made: a tenth of a second.
func AheadOf(rate int) int64 { return int64(rate) / 10 }

// Names are what a helper can sound: a note's Voice, or the sample it strikes
// (its Drum).
type Names struct {
	Voices  []string `json:"voices,omitempty"`
	Samples []string `json:"samples,omitempty"`
	// Own is that it sounds samples that it is handed too: those of the person who
	// plays (Sampler).
	Own bool `json:"own,omitempty"`
}

// Given are notes to sound, in the order the language gave them. Every note
// before UpTo, in seconds on the player's clock, has been given with them.
type Given struct {
	UpTo  float64 `json:"up_to"`
	Notes []Note  `json:"notes,omitempty"`
}

// Note is something a language has happen, as the language gave it, and the slot
// its part's sound goes in. The event crosses as it is: whatever an Event comes
// to have, a helper is given. A note is sent, and an effect that opens or ends and
// a change (lang.EventEffect and the two after it): these are of every part that
// plays into the effect, or whose note it is, and their Slot is -1. A helper
// passes over a kind it does not know, and a field it does not know, and plays the
// rest: neither is a mistake, nor counted as late. So new ones need no new Version.
type Note struct {
	Slot int `json:"slot"`
	// Own is that its Drum is a sample the helper was handed, and not one of its own by
	// that name.
	Own bool `json:"own,omitempty"`
	lang.Event
}

// MarshalJSON writes the event as it writes itself (lang.Event), with what is beside it.
func (n Note) MarshalJSON() ([]byte, error) {
	ev, err := json.Marshal(n.Event)
	if err != nil {
		return nil, err
	}
	b := append(append(make([]byte, 0, len(ev)+24), `{"slot":`...), strconv.Itoa(n.Slot)...)
	if n.Own {
		b = append(b, `,"own":true`...)
	}
	return append(append(b, ','), ev[1:]...), nil // an event has its time and kind at the least
}

// The memory: a page of marks, then the slots' rings, one after another, each
// frame two float32 values (left, right) in the machine's byte order.
const (
	headSize = 4096
	// MemSize is the bytes of memory a player shares with the helper.
	MemSize = headSize + Slots*RingFrames*8

	madeAt  = 0  // uint64: Mark of how far all is made; the helper's
	readAt  = 8  // uint64: Mark of how far it is read; susynth's
	tickAt  = 16 // uint32: counts the helper's changes of Made; slept on by susynth
	turnAt  = 20 // uint32: counts susynth's changes of Read; slept on by the helper
	untilAt = 64 // Slots times uint64: the frame a slot's sound ends at, as far as it is made
)

// Mark is an era and a frame of it in one word: the era in the top 24 bits, the
// frame in the others.
type Mark uint64

const eraMask = 1<<24 - 1

// MarkOf is the mark of a frame in an era.
func MarkOf(era uint32, frame int64) Mark {
	return Mark(uint64(era&eraMask)<<40 | uint64(max(0, frame))&(1<<40-1))
}

// Era and Frame are a mark's two halves.
func (m Mark) Era() uint32  { return uint32(m >> 40) }
func (m Mark) Frame() int64 { return int64(m & (1<<40 - 1)) }

// Mem is a player's memory as both ends see it.
type Mem struct {
	made, read *uint64
	tick, turn *uint32
	until      []uint64
	rings      []float32
}

// MemOf lays a player's memory out over a region of MemSize bytes.
func MemOf(r *beside.Region) (Mem, error) {
	if r == nil || len(r.Data) < MemSize {
		return Mem{}, fmt.Errorf("a player's memory is %d bytes", MemSize)
	}
	p := unsafe.Pointer(&r.Data[0])
	return Mem{
		made: (*uint64)(unsafe.Add(p, madeAt)), read: (*uint64)(unsafe.Add(p, readAt)),
		tick: (*uint32)(unsafe.Add(p, tickAt)), turn: (*uint32)(unsafe.Add(p, turnAt)),
		until: unsafe.Slice((*uint64)(unsafe.Add(p, untilAt)), Slots),
		rings: beside.Float32s(r.Data[headSize:MemSize]),
	}, nil
}

func (m Mem) madeTo() Mark { return Mark(atomic.LoadUint64(m.made)) }
func (m Mem) readTo() Mark { return Mark(atomic.LoadUint64(m.read)) }

// setMade says that all is made up to a mark, and wakes susynth.
func (m Mem) setMade(to Mark) {
	atomic.StoreUint64(m.made, uint64(to))
	atomic.AddUint32(m.tick, 1)
	beside.Wake(m.tick)
}

// setRead says that all is read up to a mark, and wakes the helper.
func (m Mem) setRead(to Mark) {
	atomic.StoreUint64(m.read, uint64(to))
	atomic.AddUint32(m.turn, 1)
	beside.Wake(m.turn)
}

func (m Mem) setUntil(slot int, frame int64) { atomic.StoreUint64(&m.until[slot], uint64(frame)) }
func (m Mem) untilOf(slot int) int64         { return int64(atomic.LoadUint64(&m.until[slot])) }

// ring is a slot's part of the memory.
func (m Mem) ring(slot int) []float32 {
	return m.rings[slot*2*RingFrames : (slot+1)*2*RingFrames]
}

// write puts the sound of the frames from one on into a slot's ring.
func (m Mem) write(slot int, from int64, x []float32) {
	r := m.ring(slot)
	n := copy(r[2*(from%RingFrames):], x)
	copy(r, x[n:])
}

// take copies the sound of the frames from one on out of a slot's ring. What is
// not a number, or is far past any sound, is silence: the memory is the
// helper's to write.
func (m Mem) take(slot int, from int64, x []float32) {
	r := m.ring(slot)
	n := copy(x, r[2*(from%RingFrames):])
	copy(x[n:], r)
	for i, v := range x {
		if !(v < loudest && v > -loudest) {
			x[i] = 0
		}
	}
}

// loudest is far past any sound: full scale is 1.
const loudest = 1 << 16

// mostWords is the most letters of what the helper says that are kept.
const mostWords = 400

// Words is text as one line of plain words, cut where it is too long: what a
// helper says is shown to a person, and is not to be more than that.
func Words(text string) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }), " ")
	if r := []rune(text); len(r) > mostWords {
		text = string(r[:mostWords]) + "…"
	}
	return text
}

func hello() string { return fmt.Sprintf("hello %s %d", Protocol, Version) }

// frameOf is the frame a time is at.
func frameOf(at float64, rate int) int64 {
	f := math.Round(at * float64(rate))
	if !(f > 0) {
		return 0
	}
	return int64(min(f, 1<<40-1))
}

var errRate = errors.New("a rate that no player has")
