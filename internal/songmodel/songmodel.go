// Package songmodel reads what a set says of its song in comments, the
// same in every language: how loud it is exported and what it is called
// here, and, as they move in from internal/glicol, its sections, its mix,
// its plug-ins and its takes. It knows nothing of Glicol, nor of any
// language a set is written in.
//
// # What a language brings
//
// Its comments, each without its mark (lang.Reader's Read gives them, and
// score.Comments takes the mark off a set's lines), and the mark itself
// where a mistake is to be said as the person wrote it. internal/score
// reads the comments that say what is played (chords, patterns, a
// drummer) the same way.
package songmodel

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

// A set says how loud it is to be when it is exported, in a comment:
//
//	master -14 lufs
//	master -9 lufs peak -0.5
//
// The number is the loudness of the whole song in LUFS, as streaming
// services measure it (they play music at about -14; a louder master is
// about -9, and television is -23). "peak" is the highest the sound may
// go between its samples, in dB under full scale: -1 when it is not said.
// It says nothing of the sound as it plays live: a song's loudness is
// known only when all of it has been played.
var masterLine = regexp.MustCompile(`^master\s+(-?[0-9]+(?:\.[0-9]+)?)(?:\s*lufs)?(?:\s+peak\s+(-?[0-9]+(?:\.[0-9]+)?))?$`)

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

// IsMaster reports whether a comment is a master line, whether or not
// what it asks for can be.
func IsMaster(text string) bool { return masterLine.MatchString(text) }

// ReadMaster reads a master line; why says what is wrong with one that
// asks for what cannot be, as mark and the comment and what a loudness or
// a peak may be.
func ReadMaster(l score.Line, mark string) (m Mastering, why string) {
	m = Mastering{Peak: DefaultPeakDB, Line: l.No}
	f := masterLine.FindStringSubmatch(l.Text)
	if f == nil {
		return m, fmt.Sprintf("%s %s: not a loudness to export at", mark, l.Text)
	}
	m.LUFS, _ = strconv.ParseFloat(f[1], 64)
	if f[2] != "" {
		m.Peak, _ = strconv.ParseFloat(f[2], 64)
	}
	switch {
	case m.LUFS < MinLUFS || m.LUFS > MaxLUFS:
		return m, fmt.Sprintf("%s %s: a loudness is from %d to %d LUFS (music is streamed at about -14)", mark, l.Text, MinLUFS, MaxLUFS)
	case m.Peak < MinPeakDB || m.Peak > MaxPeakDB:
		return m, fmt.Sprintf("%s %s: a peak is from %d to %d dB against full scale", mark, l.Text, MinPeakDB, MaxPeakDB)
	}
	return m, ""
}

// Master is how loud the comments ask the song to be exported: the last
// master line that can be done, as the last tempo is the tempo, or nil.
// Each that cannot is a mistake. Lines that are no master line are passed
// over.
func Master(lines []score.Line, mark string) (m *Mastering, wrong []lang.Mistake) {
	for _, l := range lines {
		if !IsMaster(l.Text) {
			continue
		}
		got, why := ReadMaster(l, mark)
		if why != "" {
			wrong = append(wrong, lang.Mistake{Line: l.No, Text: why})
			continue
		}
		m = &got
	}
	return m, wrong
}

// What a set is called and whose it is, for the files it is exported to:
//
//	title Night Drive
//	artist Curtis
//	album Demos
var tagLine = regexp.MustCompile(`^(title|artist|album)\s*:?\s+(\S.*?)\s*$`)

// IsTag reports whether a comment says a title, an artist or an album.
func IsTag(text string) bool { return tagLine.MatchString(text) }

// Tags are the title, artist and album the comments say, "" for each
// they do not. The first line of each is the one.
func Tags(lines []score.Line) (title, artist, album string) {
	for _, l := range lines {
		f := tagLine.FindStringSubmatch(l.Text)
		if f == nil {
			continue
		}
		switch f[1] {
		case "title":
			if title == "" {
				title = f[2]
			}
		case "artist":
			if artist == "" {
				artist = f[2]
			}
		case "album":
			if album == "" {
				album = f[2]
			}
		}
	}
	return title, artist, album
}

// Fields: what each line's pattern finds in a comment, for a reader that
// takes a line apart itself: the whole of it, then its parts in the order
// they are written, "" for one left out; nil for a comment that is no
// such line. internal/glicol keeps them with each comment it reads.

// MasterFields are a master line's loudness and its peak.
func MasterFields(text string) []string { return masterLine.FindStringSubmatch(text) }

// TagFields are a tag line's word (title, artist, album) and what it says.
func TagFields(text string) []string { return tagLine.FindStringSubmatch(text) }

// GainFields are a gain line's part, its number and its unit.
func GainFields(text string) []string { return gainLine.FindStringSubmatch(text) }

// LevelFields are a level line's part and its number.
func LevelFields(text string) []string { return levelLine.FindStringSubmatch(text) }
