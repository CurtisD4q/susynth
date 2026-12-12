// Package link keeps susynth-sonicpi in time with other music programs on the
// network: it speaks the Link protocol, the one Ableton Live, Bitwig, many
// phone apps and Sonic Pi use to share a tempo and a beat.
//
// This is an independent implementation, written for susynth-sonicpi in Go from the
// protocol as it appears on the wire; it contains no code from Ableton's
// Link library. "Ableton" and "Link" are Ableton AG's trademarks.
//
// How the protocol works, briefly. Every program (a peer) says who it is a
// few times a second, by multicast on each network it is on, and with that
// the timeline of the session it is in: a tempo, and which beat fell at
// which moment. Moments are in "ghost time", a clock the whole session
// shares; each peer works out how its own clock differs from it by trading
// timed pings with a peer already in the session. When two sessions meet,
// the younger one joins the older. A tempo change is a new timeline that
// starts at the beat the old one had reached, so nobody jumps.
package link

import (
	"encoding/binary"
	"errors"
	"math"
	"net/netip"
)

// The two kinds of packet and what starts each.
const (
	discoveryMagic = "_asdp_v\x01"
	measureMagic   = "_link_v\x01"

	msgAlive    = 1
	msgResponse = 2
	msgByeBye   = 3

	msgPing = 1
	msgPong = 2

	maxPacket = 512
)

// The keys of the entries a packet carries: each is four letters, then the
// entry's length, then its value, all big-endian.
const (
	keyTimeline   = 0x746d6c6e // 'tmln'
	keySession    = 0x73657373 // 'sess'
	keyStartStop  = 0x73747374 // 'stst'
	keyEndpoint4  = 0x6d657034 // 'mep4'
	keyHostTime   = 0x5f5f6874 // '__ht'
	keyGhostTime  = 0x5f5f6774 // '__gt'
	keyPrevGhost  = 0x5f706774 // '_pgt'
	discoveryHead = len(discoveryMagic) + 1 + 1 + 2 + 8
	measureHead   = len(measureMagic) + 1
)

// ID names a peer, and a session (which is named after the peer that
// started it).
type ID [8]byte

func (a ID) less(b ID) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// timeline says how beats and time go together: tempo, and one beat pinned
// to one moment of ghost time.
type timeline struct {
	microsPerBeat int64
	beatOrigin    int64 // millionths of a beat
	timeOrigin    int64 // microseconds of ghost time
}

func tempoMicros(bpm float64) int64 { return int64(math.Round(60e6 / bpm)) }

func (t timeline) bpm() float64 { return 60e6 / float64(t.microsPerBeat) }

// beats is the beat (in whole beats) at a moment of ghost time.
func (t timeline) beats(ghost int64) float64 {
	return float64(t.beatOrigin)/1e6 + float64(ghost-t.timeOrigin)/float64(t.microsPerBeat)
}

// ghost is the moment a beat falls.
func (t timeline) ghost(beats float64) int64 {
	return t.timeOrigin + int64(math.Round((beats-float64(t.beatOrigin)/1e6)*float64(t.microsPerBeat)))
}

// startStop is the session's transport: playing or not, since which beat,
// decided at which moment of ghost time.
type startStop struct {
	playing bool
	beats   int64 // millionths of a beat
	at      int64 // ghost time; the newest wins
}

// peerState is what a peer says about itself in a discovery packet.
type peerState struct {
	node     ID
	session  ID
	timeline timeline
	ss       startStop
	endpoint netip.AddrPort // where it answers pings; invalid when it gave none
	ttl      uint8
}

var errPacket = errors.New("link: not a packet this understands")

func putEntry(b []byte, key uint32, val []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, key)
	b = binary.BigEndian.AppendUint32(b, uint32(len(val)))
	return append(b, val...)
}

func be64(v ...int64) []byte {
	b := make([]byte, 0, 8*len(v))
	for _, x := range v {
		b = binary.BigEndian.AppendUint64(b, uint64(x))
	}
	return b
}

// entries walks a packet's entries. One that runs past the end is an error;
// keys it is not asked about are stepped over, so newer peers are understood.
func entries(b []byte, each func(key uint32, val []byte)) error {
	for len(b) > 0 {
		if len(b) < 8 {
			return errPacket
		}
		key, n := binary.BigEndian.Uint32(b), binary.BigEndian.Uint32(b[4:])
		b = b[8:]
		if uint64(n) > uint64(len(b)) {
			return errPacket
		}
		each(key, b[:n])
		b = b[n:]
	}
	return nil
}

func i64(b []byte) int64 { return int64(binary.BigEndian.Uint64(b)) }

// encodeDiscovery writes an alive, response or bye-bye packet.
func encodeDiscovery(kind byte, p peerState) []byte {
	b := make([]byte, 0, 128)
	b = append(b, discoveryMagic...)
	b = append(b, kind, p.ttl, 0, 0)
	b = append(b, p.node[:]...)
	if kind == msgByeBye {
		return b
	}
	b = putEntry(b, keyTimeline, be64(p.timeline.microsPerBeat, p.timeline.beatOrigin, p.timeline.timeOrigin))
	b = putEntry(b, keySession, p.session[:])
	playing := byte(0)
	if p.ss.playing {
		playing = 1
	}
	b = putEntry(b, keyStartStop, append([]byte{playing}, be64(p.ss.beats, p.ss.at)...))
	if p.endpoint.IsValid() && p.endpoint.Addr().Is4() {
		a := p.endpoint.Addr().As4()
		b = putEntry(b, keyEndpoint4, binary.BigEndian.AppendUint16(a[:], p.endpoint.Port()))
	}
	return b
}

// decodeDiscovery reads a discovery packet. ok is false for anything else.
func decodeDiscovery(b []byte) (kind byte, p peerState, err error) {
	if len(b) < discoveryHead || len(b) > maxPacket || string(b[:len(discoveryMagic)]) != discoveryMagic {
		return 0, p, errPacket
	}
	b = b[len(discoveryMagic):]
	kind, p.ttl = b[0], b[1]
	copy(p.node[:], b[4:12])
	if kind != msgAlive && kind != msgResponse && kind != msgByeBye {
		return 0, p, errPacket
	}
	if kind == msgByeBye {
		return kind, p, nil
	}
	var bad bool
	var have int
	err = entries(b[12:], func(key uint32, v []byte) {
		switch key {
		case keyTimeline:
			if len(v) != 24 {
				bad = true
				return
			}
			p.timeline = timeline{i64(v), i64(v[8:]), i64(v[16:])}
			have |= 1
		case keySession:
			if len(v) != 8 {
				bad = true
				return
			}
			copy(p.session[:], v)
			have |= 2
		case keyStartStop:
			if len(v) != 17 {
				bad = true
				return
			}
			p.ss = startStop{v[0] != 0, i64(v[1:]), i64(v[9:])}
		case keyEndpoint4:
			if len(v) != 6 {
				bad = true
				return
			}
			p.endpoint = netip.AddrPortFrom(netip.AddrFrom4([4]byte(v[:4])), binary.BigEndian.Uint16(v[4:]))
		}
	})
	// a tempo outside what any peer may hold is a broken packet
	if err != nil || bad || have != 3 || p.timeline.microsPerBeat < tempoMicros(maxTempo) || p.timeline.microsPerBeat > tempoMicros(minTempo) {
		return 0, p, errPacket
	}
	return kind, p, nil
}

// ping is what a measurement packet carries.
type ping struct {
	session   ID    // pong only
	ghost     int64 // pong only: the answerer's ghost time
	host      int64 // the asker's own clock when it sent the ping
	prevGhost int64 // the ghost time of the pong before, sent back
	hasPrev   bool
}

// encodePing writes a ping: the asker's time and, after the first pong,
// the ghost time that pong gave.
func encodePing(host int64, prevGhost int64, hasPrev bool) []byte {
	b := append(make([]byte, 0, 48), measureMagic...)
	b = append(b, msgPing)
	b = putEntry(b, keyHostTime, be64(host))
	if hasPrev {
		b = putEntry(b, keyPrevGhost, be64(prevGhost))
	}
	return b
}

// encodePong answers a ping: this session, its ghost time now, and then
// the ping's own entries, sent back as they came.
func encodePong(session ID, ghost int64, pingBody []byte) []byte {
	b := append(make([]byte, 0, 80), measureMagic...)
	b = append(b, msgPong)
	b = putEntry(b, keySession, session[:])
	b = putEntry(b, keyGhostTime, be64(ghost))
	return append(b, pingBody...)
}

// decodeMeasure reads a ping or pong. body is the entries as they came.
func decodeMeasure(b []byte) (kind byte, p ping, body []byte, err error) {
	if len(b) < measureHead || len(b) > maxPacket || string(b[:len(measureMagic)]) != measureMagic {
		return 0, p, nil, errPacket
	}
	kind, body = b[len(measureMagic)], b[measureHead:]
	if kind != msgPing && kind != msgPong {
		return 0, p, nil, errPacket
	}
	var bad bool
	err = entries(body, func(key uint32, v []byte) {
		switch key {
		case keySession:
			if len(v) != 8 {
				bad = true
				return
			}
			copy(p.session[:], v)
		case keyGhostTime, keyHostTime, keyPrevGhost:
			if len(v) != 8 {
				bad = true
				return
			}
			switch key {
			case keyGhostTime:
				p.ghost = i64(v)
			case keyHostTime:
				p.host = i64(v)
			default:
				p.prevGhost, p.hasPrev = i64(v), true
			}
		}
	})
	if err != nil || bad {
		return 0, p, nil, errPacket
	}
	return kind, p, body, nil
}

// The tempos a session may hold.
const (
	minTempo = 20.0
	maxTempo = 999.0
)

func clampTempo(bpm float64) float64 { return math.Max(minTempo, math.Min(maxTempo, bpm)) }
