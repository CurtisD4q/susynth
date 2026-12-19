package glicol

import (
	"fmt"
	"regexp"
	"strconv"
)

// A set says how loud it is to be when it is exported, in a comment:
//
//	// master -14 lufs
//	// master -9 lufs peak -0.5
//
// The number is the loudness of the whole song in LUFS, as streaming
// services measure it (they play music at about -14; a louder master is
// about -9, and television is -23). "peak" is the highest the sound may
// go between its samples, in dB under full scale: -1 when it is not said.
// It says nothing of the sound as it plays live: a song's loudness is
// known only when all of it has been played.
// What a set is called and whose it is, for the files it is exported to:
//
//	// title Night Drive
//	// artist Curtis
//	// album Demos
var tagLine = regexp.MustCompile(`^\s*//\s*(title|artist|album)\s*:?\s+(\S.*?)\s*$`)

// TagsOf are the set's title, artist and album, "" for each it does not
// say. The first line of each is the one.
func TagsOf(code string) (title, artist, album string) {
	for _, c := range Parse(code).Said(KindTag) {
		switch c.m[1] {
		case "title":
			if title == "" {
				title = c.m[2]
			}
		case "artist":
			if artist == "" {
				artist = c.m[2]
			}
		case "album":
			if album == "" {
				album = c.m[2]
			}
		}
	}
	return title, artist, album
}

var masterLine = regexp.MustCompile(`^\s*//\s*master\s+(-?[0-9]+(?:\.[0-9]+)?)(?:\s*lufs)?(?:\s+peak\s+(-?[0-9]+(?:\.[0-9]+)?))?\s*$`)

// Mastering is how loud a set asks to be.
type Mastering struct {
	LUFS float64 // the loudness of the whole song
	Peak float64 // the highest its true peak may be, in dB against full scale
	Line int
}

// The loudest and quietest a set may ask to be, and the peaks it may ask
// for.
const (
	MinLUFS, MaxLUFS     = -40, -5
	MinPeakDB, MaxPeakDB = -9, 0
	DefaultPeakDB        = -1
)

const howMaster = "a loudness to export at reads // master -14 lufs (from -40 to -5), with peak -1 after it for the highest the sound may go (from -9 to 0)"

// readMaster reads a master comment; why says what is wrong with one that
// asks for what cannot be.
func readMaster(c Comment) (m Mastering, why string) {
	m = Mastering{Peak: DefaultPeakDB, Line: c.Line}
	m.LUFS, _ = strconv.ParseFloat(c.m[1], 64)
	if c.m[2] != "" {
		m.Peak, _ = strconv.ParseFloat(c.m[2], 64)
	}
	switch {
	case m.LUFS < MinLUFS || m.LUFS > MaxLUFS:
		return m, fmt.Sprintf("// %s: a loudness is from %d to %d LUFS (music is streamed at about -14)", c.Text, MinLUFS, MaxLUFS)
	case m.Peak < MinPeakDB || m.Peak > MaxPeakDB:
		return m, fmt.Sprintf("// %s: a peak is from %d to %d dB against full scale", c.Text, MinPeakDB, MaxPeakDB)
	}
	return m, ""
}

// readMaster takes the last master comment that can be done, as the last
// // bpm is the tempo.
func (s *Set) readMaster() {
	for _, c := range s.Said(KindMaster) {
		if m, why := readMaster(c); why == "" {
			s.Master = &m
		}
	}
}

func (s *Set) masterMistakes() []Mistake {
	var out []Mistake
	for _, c := range s.Said(KindMaster) {
		if _, why := readMaster(c); why != "" {
			out = append(out, Mistake{c.Line, why})
		}
	}
	return out
}

// MasterOf is how loud code asks to be exported, if it says.
func MasterOf(code string) *Mastering {
	if m := Parse(code).Master; m != nil {
		c := *m
		return &c
	}
	return nil
}
