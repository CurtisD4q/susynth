package ahead

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// MostSent is the most messages of each kind (MIDI, OSC) a set may send in a second,
// all its parts together. The end of a note it sent is not counted, and never left out.
const MostSent = 1000

// sending is what a Player knows of what its set sends.
type sending struct {
	on       map[keyOf]bool  // the MIDI notes that were begun and not ended
	second   int64           // the second of the set that sent is of
	sent     map[string]int  // how many messages of each kind went in it
	sentSaid map[string]bool // what was said of them, since the set was run
}

// keyOf is a MIDI note of a part: two parts may hold one key.
type keyOf struct {
	part         string
	channel, key int
}

// saidOfSent says something of what the set sends, once for each line of the set. p.mu is held.
func (p *Player) saidOfSent(ev lang.Event, kind, text string) {
	key := fmt.Sprintf("%d %s", ev.Line, text)
	if p.sentSaid[key] || len(p.said) >= saidKept {
		return
	}
	if p.sentSaid == nil {
		p.sentSaid = map[string]bool{}
	}
	p.sentSaid[key] = true
	p.said = append(p.said, lang.Event{At: ev.At, Kind: kind, Part: ev.Part, Line: ev.Line, Text: text})
}

// sends looks at a message the set gives, and reports whether it is one. p.mu is held.
func (p *Player) sends(d *due) bool {
	if wrong := d.SentWrong(); wrong != "" {
		p.saidOfSent(d.Event, lang.EventMistake, wrong+". It is not sent")
		return false
	}
	if ch, key, ok := d.NoteOn(); ok {
		if p.on == nil {
			p.on = map[keyOf]bool{}
		}
		p.on[keyOf{d.Part, ch, key}] = true
	} else if ch, key, ok := d.NoteOff(); ok {
		k := keyOf{d.Part, ch, key}
		d.owed = p.on[k]
		delete(p.on, k)
	}
	return true
}

// owe has every note that was begun end, once what has been given is played: what gave
// them will not say so. p.mu is held.
func (p *Player) owe() {
	at := max(p.now(), p.upTo)
	keys := make([]keyOf, 0, len(p.on))
	for k := range p.on {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b keyOf) int {
		return cmp.Or(a.channel-b.channel, a.key-b.key, cmp.Compare(a.part, b.part))
	})
	for _, k := range keys {
		p.queue = append(p.queue, due{owed: true, Event: lang.Event{At: at, Kind: lang.EventMIDI, Part: k.part, Bytes: []int{0x80 | k.channel, k.key, 0}}})
	}
	clear(p.on)
}

// send puts a message whose moment has come in the block, or leaves it out. p.mu is held.
func (p *Player) send(blk *lang.Block, ev due, from float64, frames int) {
	if p.unheard > 0 {
		p.saidOfSent(lang.Event{}, lang.EventSaid, "the MIDI and OSC that the set sends go out only as it is played live, and not from here")
		return
	}
	if !ev.owed {
		if from-ev.At > Late {
			p.counts.LeftOut++
			return
		}
		if now := int64(from); now != p.second || p.sent == nil {
			p.second, p.sent = now, map[string]int{}
		}
		if p.sent[ev.Kind] >= MostSent {
			kind := "MIDI"
			if ev.Kind == lang.EventOSC {
				kind = "OSC"
			}
			p.saidOfSent(lang.Event{At: ev.At}, lang.EventMistake, fmt.Sprintf("the set sends more than %d %s messages in a second, and the rest are left out", MostSent, kind))
			return
		}
		p.sent[ev.Kind]++
	}
	frame := min(frames-1, max(0, int(math.Round((ev.At-from)*p.rate))))
	blk.Sent = append(blk.Sent, lang.Sent{Frame: frame, Event: ev.Event})
}
