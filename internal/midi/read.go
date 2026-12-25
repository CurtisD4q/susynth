package midi

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/CurtisD4q/susynth/kit/score"
)

// MaxFile is the largest MIDI file read: far more than a song's.
const MaxFile = 16 << 20

// ReadSMF reads a MIDI file, format 0 or 1, as a song: a part for each
// track and channel with notes on it. The file is from anywhere, so
// everything it says of its own size is checked.
func ReadSMF(b []byte) (score.Song, []string, error) {
	song := score.Song{BPM: 120, Num: 4, Den: 4}
	var said []string
	bad := func(format string, a ...any) (score.Song, []string, error) {
		return song, nil, fmt.Errorf("it is not a MIDI file this can read: "+format, a...)
	}
	if len(b) < 14 || string(b[:4]) != "MThd" || binary.BigEndian.Uint32(b[4:]) < 6 {
		return bad("it does not begin as one")
	}
	format, div := binary.BigEndian.Uint16(b[8:]), binary.BigEndian.Uint16(b[12:])
	if format > 1 {
		return bad("it is of format %d, separate songs in one file", format)
	}
	if div == 0 || div&0x8000 != 0 {
		return bad("it counts time in film frames, not beats")
	}
	head := uint64(binary.BigEndian.Uint32(b[4:])) + 8
	if head > uint64(len(b)) {
		return bad("it is cut short")
	}
	b = b[head:]
	type id struct{ track, ch int }
	parts := map[id]*score.SongPart{}
	var order []id
	names := map[int]string{}
	programs := map[id]int{}
	times, notes := 0, 0
	for track := 0; len(b) >= 8; track++ {
		size := uint64(binary.BigEndian.Uint32(b[4:]))
		kind := string(b[:4])
		b = b[8:]
		cut := size > uint64(len(b))
		if cut {
			size = uint64(len(b)) // what there is of it is read
			said = append(said, "the file is cut short: what there is of it is read")
		}
		body := b[:size]
		b = b[size:]
		if kind != "MTrk" {
			continue
		}
		held := map[[2]int][]int{} // by channel and note: where each note sounding is in its part
		tick, status := uint64(0), byte(0)
		beat := func() float64 { return float64(tick) / float64(div) }
		for len(body) > 0 {
			d, n := readVLQ(body)
			if n == 0 {
				break
			}
			body = body[n:]
			tick += uint64(d)
			if tick > uint64(div)*score.MostBars*8 {
				return bad("it is longer than %d bars", score.MostBars)
			}
			if len(body) == 0 {
				break
			}
			if body[0]&0x80 != 0 {
				status = body[0]
				body = body[1:]
			}
			switch {
			case status == 0xFF:
				if len(body) < 2 {
					body = nil
					break
				}
				typ := body[0]
				l, n := readVLQ(body[1:])
				if n == 0 || uint64(l) > uint64(len(body)-1-n) {
					body = nil
					break
				}
				data := body[1+n : 1+n+int(l)]
				body = body[1+n+int(l):]
				switch {
				case typ == 0x03 && names[track] == "":
					names[track] = string(data)
				case typ == 0x51 && len(data) == 3:
					if us := int(data[0])<<16 | int(data[1])<<8 | int(data[2]); us > 0 {
						bpm := math.Round(60e6/float64(us)*100) / 100
						if bpm >= 20 && bpm <= 400 {
							song.Tempos = append(song.Tempos, score.Tempo{At: beat(), BPM: bpm})
						}
					}
				case typ == 0x58 && len(data) >= 2 && data[1] < 5:
					num, den := int(data[0]), 1<<data[1]
					if times == 0 {
						if err := score.GoodTime(num, den); err != nil {
							return bad("%v", err)
						}
						song.Num, song.Den = num, den
					} else if num != song.Num || den != song.Den {
						times++
					}
					if times == 0 {
						times = 1
					}
				case typ == 0x2F:
					body = nil
				}
				status = 0
			case status == 0xF0 || status == 0xF7:
				l, n := readVLQ(body)
				if n == 0 || uint64(l) > uint64(len(body)-n) {
					body = nil
					break
				}
				body = body[n+int(l):]
				status = 0
			case status >= 0x80 && status < 0xF0:
				need := 2
				if k := status & 0xF0; k == 0xC0 || k == 0xD0 {
					need = 1
				}
				if len(body) < need {
					body = nil
					break
				}
				ch, a := int(status&15), int(body[0]&0x7F)
				v := 0
				if need == 2 {
					v = int(body[1] & 0x7F)
				}
				body = body[need:]
				k := id{track, ch}
				switch status & 0xF0 {
				case 0xC0:
					if _, had := programs[k]; !had {
						programs[k] = a
					}
				case 0x90, 0x80:
					key := [2]int{ch, a}
					if status&0xF0 == 0x80 || v == 0 {
						if on := held[key]; len(on) > 0 {
							n := &parts[k].Notes[on[0]]
							n.Len = beat() - n.At
							held[key] = on[1:]
						}
						continue
					}
					if a == 0 { // note 0: no seq can say it
						continue
					}
					if notes++; notes > score.MostNotes {
						return bad("it has more than %d notes", score.MostNotes)
					}
					if parts[k] == nil {
						if len(parts) >= score.MostParts {
							return bad("it has more than %d parts", score.MostParts)
						}
						parts[k] = &score.SongPart{Program: -1}
						order = append(order, k)
					}
					held[key] = append(held[key], len(parts[k].Notes))
					parts[k].Notes = append(parts[k].Notes, score.Note{At: beat(), Pitch: a, Level: float64(v) / 127, Len: 0.25})
				}
			default:
				return bad("it has something in it that is not MIDI")
			}
		}
	}
	if notes == 0 {
		return song, nil, errors.New("the MIDI file has no notes")
	}
	sort.SliceStable(song.Tempos, func(i, j int) bool { return song.Tempos[i].At < song.Tempos[j].At })
	if len(song.Tempos) > 0 {
		song.BPM = song.Tempos[0].BPM
	}
	if times > 1 {
		said = append(said, fmt.Sprintf("its time signature changes; it is read in %d/%d throughout", song.Num, song.Den))
	}
	taken := map[string]bool{}
	for _, k := range order {
		p := parts[k]
		if g, ok := programs[k]; ok {
			p.Program = g
		} else if g, ok := programs[id{0, k.ch}]; ok {
			p.Program = g
		}
		if k.ch == DrumChannel {
			p.Drum, p.Program = "kit", -1
		}
		p.Name = partName(names[k.track], p, taken)
		sort.SliceStable(p.Notes, func(i, j int) bool { return p.Notes[i].At < p.Notes[j].At })
		song.Parts = append(song.Parts, *p)
	}
	return song, said, nil
}

// readVLQ reads a number of MIDI's variable length, and how many bytes it
// took: 0 for none.
func readVLQ(b []byte) (v uint32, n int) {
	for n < len(b) && n < 4 {
		v = v<<7 | uint32(b[n]&0x7F)
		n++
		if b[n-1]&0x80 == 0 {
			return v, n
		}
	}
	return 0, 0
}

// families are what General MIDI's instruments are called in eights.
var families = [16]string{"piano", "bells", "organ", "guitar", "bass", "strings", "choir", "brass", "sax", "flute", "lead", "pad", "fx", "sitar", "perc", "fx"}

// notNames are words a part cannot be called: they mean something in the
// lines of a set.
var notNames = map[string]bool{"all": true, "section": true, "pattern": true, "chords": true, "drummer": true, "move": true, "set": true, "bus": true, "midi": true, "master": true, "song": true, "part": true, "score": true, "bpm": true, "time": true, "in": true, "swing": true, "humanise": true, "humanize": true, "link": true, "record": true, "fit": true, "lfo": true, "title": true, "artist": true, "album": true}

// partName is a name for a part, from its track's: small letters, digits
// and _, not one taken.
func partName(track string, p *score.SongPart, taken map[string]bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(track) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
		if b.Len() >= 20 {
			break
		}
	}
	n := strings.Trim(b.String(), "_")
	if n == "" || n[0] < 'a' || notNames[n] {
		n = "part"
		if p.Drum != "" {
			n = "drums"
		} else if p.Program >= 0 {
			n = families[p.Program/8]
		}
	}
	base := n
	for k := 2; taken[n]; k++ {
		n = fmt.Sprintf("%s%d", strings.TrimRight(base, "0123456789"), k)
	}
	taken[n] = true
	return n
}
