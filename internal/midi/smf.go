package midi

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"sort"
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/score"
)

// PPQ is ticks per quarter note; one cycle is four beats.
const PPQ = 480

// Note is one note in a MIDI file; times are in beats.
type Note struct {
	Track, Channel, Note, Vel int
	Start, Dur                float64
}

func vlq(v uint32) []byte {
	b := []byte{byte(v & 0x7f)}
	for v >>= 7; v > 0; v >>= 7 {
		b = append([]byte{byte(v&0x7f) | 0x80}, b...)
	}
	return b
}

type msg struct {
	tick  int64
	order int // note-offs sort before note-ons at the same tick
	data  []byte
}

func ticks(beats float64) int64 { return int64(beats*PPQ + 0.5) }

// WriteSMF writes a format-1 file: a tempo track plus one track per susynth-glicol
// track (names come from names, keyed by track number).
func WriteSMF(w io.Writer, bpm float64, num, den int, names map[int]string, notes []Note) error {
	return writeSMF(w, []score.Tempo{{BPM: bpm}}, num, den, names, nil, notes)
}

// WriteSong writes a song as a MIDI file: a track for each part, its drums
// on the drum channel, with its tempos and time signature.
func WriteSong(w io.Writer, s score.Song) error {
	names, programs := map[int]string{}, map[int]int{}
	var notes []Note
	for i, p := range s.Parts {
		id := i + 1
		names[id] = p.Name
		ch := i % 15
		if ch >= DrumChannel {
			ch++
		}
		if p.Drum != "" {
			ch = DrumChannel
		} else if p.Program >= 0 {
			programs[id] = p.Program
		}
		for _, n := range p.Notes {
			long := n.Len
			if long <= 0 {
				long = 0.25
			}
			notes = append(notes, Note{Track: id, Channel: ch, Note: n.Pitch, Vel: velOf(n.Level), Start: n.At, Dur: long})
		}
	}
	tempos := []score.Tempo{{BPM: s.BPM}}
	for _, t := range s.Tempos {
		if last := &tempos[len(tempos)-1]; t.At <= last.At {
			last.BPM = t.BPM
		} else if t.BPM != last.BPM {
			tempos = append(tempos, t)
		}
	}
	return writeSMF(w, tempos, s.Num, s.Den, names, programs, notes)
}

func writeSMF(w io.Writer, tempos []score.Tempo, num, den int, names map[int]string, programs map[int]int, notes []Note) error {
	bpm := tempos[0].BPM
	if bpm < 20 || bpm > 400 {
		return errors.New("bpm out of range")
	}
	byTrack := map[int][]Note{}
	for _, n := range notes {
		byTrack[n.Track] = append(byTrack[n.Track], n)
	}
	ids := make([]int, 0, len(byTrack))
	for id := range byTrack {
		ids = append(ids, id)
	}
	sort.Ints(ids)

	var out bytes.Buffer
	out.WriteString("MThd")
	binary.Write(&out, binary.BigEndian, uint32(6))
	binary.Write(&out, binary.BigEndian, uint16(1))
	binary.Write(&out, binary.BigEndian, uint16(1+len(ids)))
	binary.Write(&out, binary.BigEndian, uint16(PPQ))

	chunk := func(body []byte) {
		out.WriteString("MTrk")
		binary.Write(&out, binary.BigEndian, uint32(len(body)))
		out.Write(body)
	}
	meta := func(typ byte, data []byte) []byte {
		return append(append([]byte{0xFF, typ}, vlq(uint32(len(data)))...), data...)
	}

	// tempo track
	var t0 bytes.Buffer
	power := byte(0)
	for d := den; d > 1; d /= 2 {
		power++
	}
	at := int64(0)
	for i, t := range tempos {
		us := uint32(60e6/t.BPM + 0.5)
		t0.Write(vlq(uint32(ticks(t.At) - at)))
		t0.Write(meta(0x51, []byte{byte(us >> 16), byte(us >> 8), byte(us)}))
		at = ticks(t.At)
		if i == 0 {
			t0.Write([]byte{0})
			t0.Write(meta(0x58, []byte{byte(num), power, 24, 8}))
		}
	}
	t0.Write([]byte{0})
	t0.Write(meta(0x2F, nil))
	chunk(t0.Bytes())

	for _, id := range ids {
		var msgs []msg
		for _, n := range byTrack[id] {
			s := ticks(n.Start)
			e := s + ticks(n.Dur)
			if e <= s {
				e = s + 1
			}
			ch := byte(n.Channel & 15)
			msgs = append(msgs,
				msg{s, 1, []byte{0x90 | ch, byte(n.Note), byte(n.Vel)}},
				msg{e, 0, []byte{0x80 | ch, byte(n.Note), 0}})
		}
		sort.SliceStable(msgs, func(i, j int) bool {
			if msgs[i].tick != msgs[j].tick {
				return msgs[i].tick < msgs[j].tick
			}
			return msgs[i].order < msgs[j].order
		})
		var tb bytes.Buffer
		name := names[id]
		if name == "" {
			name = "track " + itoa(id)
		}
		tb.Write([]byte{0})
		tb.Write(meta(0x03, []byte(name)))
		if g, ok := programs[id]; ok {
			tb.Write([]byte{0, 0xC0 | byte(byTrack[id][0].Channel&15), byte(g)})
		}
		var last int64
		for _, m := range msgs {
			tb.Write(vlq(uint32(m.tick - last)))
			tb.Write(m.data)
			last = m.tick
		}
		tb.Write([]byte{0})
		tb.Write(meta(0x2F, nil))
		chunk(tb.Bytes())
	}
	_, err := w.Write(out.Bytes())
	return err
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// FromPlayed turns the notes Glicol's chains played into MIDI notes: one
// MIDI track per chain, in order (chains not in order follow, as they
// first play). Drums (bd, sn, hh, and samples whose names say which drum
// they are) go to the drum channel; a sample that is no drum is counted in
// skipped. A note lasts as long as its synth sounds, up to a bar, and no
// longer than until the chain's next note from the same voice.
func FromPlayed(played []engine.Played, bpm float64, order []string) (notes []Note, names map[int]string, skipped int) {
	names = map[int]string{}
	ids := map[string]int{}
	for _, c := range order {
		if _, ok := ids[c]; !ok {
			ids[c] = len(ids) + 1
		}
	}
	beat := func(at int64) float64 { return float64(at) / engine.SampleRate * bpm / 60 }
	type key struct{ chain, voice string }
	last := map[key][]int{} // the notes that started together last, by chain and voice
	for _, p := range played {
		id, ok := ids[p.Chain]
		if !ok {
			id = len(ids) + 1
			ids[p.Chain] = id
		}
		names[id] = p.Chain
		start := beat(p.At)
		if d := engine.DrumOf(p.Voice); d != "" {
			n, ok := drumNote(d)
			if !ok {
				skipped++
				continue
			}
			notes = append(notes, Note{Track: id, Channel: DrumChannel, Note: n, Vel: velOf(p.Level), Start: start, Dur: 0.25})
			continue
		}
		ch := (id - 1) % 16
		if ch == DrumChannel {
			ch = 15
		}
		dur := 4.0
		if p.Length > 0 {
			dur = min(dur, p.Length*bpm/60)
		}
		k := key{p.Chain, p.Voice}
		var now []int
		for _, i := range last[k] {
			if notes[i].Start < start {
				notes[i].Dur = min(notes[i].Dur, start-notes[i].Start)
			} else {
				now = append(now, i) // a chord: notes that start together
			}
		}
		last[k] = append(now, len(notes))
		n := int(p.Note + 0.5)
		if n < 0 || n > 127 {
			skipped++
			continue
		}
		notes = append(notes, Note{Track: id, Channel: ch, Note: n, Vel: velOf(p.Level), Start: start, Dur: max(dur, 1.0/32)})
	}
	return notes, names, skipped
}

// DrumNote is the General MIDI drum that voice (Glicol's bd, or a sample
// that is one by its name) plays.
func DrumNote(voice string) (int, bool) {
	if d := engine.DrumOf(voice); d != "" {
		return drumNote(d)
	}
	return 0, false
}

// drumNote is the General MIDI drum a drum or sample name means: bd, sn
// and hh, and samples named for a drum (Glicol's 808bd, 808sd, kick1,
// snare2, closedhh…).
func drumNote(name string) (int, bool) {
	name = strings.ToLower(name)
	if n, ok := gmDrums[name]; ok {
		return n, true
	}
	// the words of a name, its digits left out: 808bd is bd, snare2 snare
	words := strings.FieldsFunc(name, func(r rune) bool { return r < 'a' || r > 'z' })
	for _, w := range words {
		if n, ok := gmDrums[w]; ok {
			return n, true
		}
	}
	return 0, false
}

// velOf is the MIDI velocity of a note played at level (above 0, up to 1):
// 100, as every note was before a set could say, for one whose set does
// not (0).
func velOf(level float64) int {
	if level <= 0 {
		return 100
	}
	return max(1, min(127, int(level*127+0.5)))
}
