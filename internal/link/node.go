package link

import (
	"crypto/rand"
	"math"
	"net/netip"
	"sort"
)

// The protocol's timings, as other peers expect them.
const (
	ttlSeconds     = 5           // how long what a peer said stays true
	aliveEvery     = 250_000     // microseconds between saying "alive"
	pingWait       = 50_000      // how long a ping waits for its pong
	pingTries      = 5           // pings unanswered before giving up
	measurePoints  = 100         // clock readings one measurement gathers
	remeasureEvery = 30_000_000  // how often the session's clock is checked again
	sessionEps     = 500_000     // sessions this close in age count as the same age
	gatewayEvery   = 5_000_000   // how often the network interfaces are looked at
	expiryGrace    = 1_000_000   // extra time before a silent peer is dropped
	maxPingBody    = 2 * (8 + 8) // a ping carries at most two timed entries
	maxOthers      = 64          // sessions remembered besides the current one
	maxPeers       = 1024        // peers remembered
	tick           = 10_000      // how often timers are looked at
)

// Gateway is one network this machine is on: the address its packets leave
// from, which is also where peers answer and ping.
type Gateway struct {
	Name string // the interface, for messages
	Addr netip.AddrPort
}

// Packet is one datagram that arrived.
type Packet struct {
	Gateway netip.Addr // the local address it arrived for
	From    netip.AddrPort
	Data    []byte
}

// Transport is the network as the protocol needs it. The real one is UDP
// (udp.go); tests use one made of channels.
type Transport interface {
	// Gateways looks at the machine's networks again and lists them.
	Gateways() []Gateway
	// Multicast sends to every peer on a gateway's network; Send to one.
	Multicast(gw netip.Addr, b []byte) error
	Send(gw netip.Addr, to netip.AddrPort, b []byte) error
	Packets() <-chan Packet
	Close() error
}

type peerKey struct {
	node ID
	gw   netip.Addr
}

type peer struct {
	state peerState
	from  netip.AddrPort
	until int64 // host time it is dropped at unless heard from
}

type session struct {
	id        ID
	timeline  timeline
	intercept int64 // ghost time = host time + intercept
	measured  bool
}

// measurement is one run of pings against a peer, to learn how a session's
// ghost time differs from this machine's clock.
type measurement struct {
	session ID
	gw      netip.Addr
	to      netip.AddrPort
	data    []float64
	tries   int
	due     int64
}

// node is one peer's whole state. Only its own goroutine touches it (run,
// in link.go), so nothing here locks.
type node struct {
	now func() int64 // this machine's clock, microseconds
	tr  Transport

	id      ID
	cur     session
	ss      startStop
	others  map[ID]*session
	peers   map[peerKey]*peer
	measure map[ID]*measurement
	gws     []Gateway

	nextAlive, nextGateways, nextRemeasure int64
	changed                                bool // something a reader would see is different
	log                                    func(string)
}

func randomID() ID {
	var id ID
	rand.Read(id[:])
	for i := range id { // printable, as other peers' are; not required, but kind to logs
		id[i] = 33 + id[i]%94
	}
	return id
}

func newNode(tr Transport, now func() int64, bpm float64) *node {
	n := &node{now: now, tr: tr, others: map[ID]*session{}, peers: map[peerKey]*peer{}, measure: map[ID]*measurement{}}
	n.startOwn(timeline{microsPerBeat: tempoMicros(clampTempo(bpm))}, 0)
	return n
}

// startOwn begins a session of this peer's own, in which ghost time starts
// at zero now. The beat carries on from where tl had got to at oldGhost.
func (n *node) startOwn(tl timeline, oldGhost int64) {
	h := n.now()
	n.id = randomID()
	beat := int64(math.Round(tl.beats(oldGhost) * 1e6))
	n.cur = session{id: n.id, timeline: timeline{tl.microsPerBeat, beat, 0}, intercept: -h, measured: true}
	n.ss = startStop{}
	n.others = map[ID]*session{}
	n.peers = map[peerKey]*peer{}
	n.measure = map[ID]*measurement{}
	n.changed = true
}

func (n *node) ghost(host int64) int64 { return host + n.cur.intercept }

// sessionPeers counts the distinct peers in the current session.
func (n *node) sessionPeers() int {
	seen := map[ID]bool{}
	for k, p := range n.peers {
		if p.state.session == n.cur.id {
			seen[k.node] = true
		}
	}
	return len(seen)
}

func (n *node) state(gw Gateway) peerState {
	return peerState{node: n.id, session: n.cur.id, timeline: n.cur.timeline, ss: n.ss, endpoint: gw.Addr, ttl: ttlSeconds}
}

// announce says "alive" on every gateway.
func (n *node) announce() {
	for _, gw := range n.gws {
		n.tr.Multicast(gw.Addr.Addr(), encodeDiscovery(msgAlive, n.state(gw)))
	}
	n.nextAlive = n.now() + aliveEvery
}

// goodbye tells the peers this one is leaving.
func (n *node) goodbye() {
	for _, gw := range n.gws {
		n.tr.Multicast(gw.Addr.Addr(), encodeDiscovery(msgByeBye, peerState{node: n.id}))
	}
}

func (n *node) gateway(addr netip.Addr) (Gateway, bool) {
	for _, g := range n.gws {
		if g.Addr.Addr() == addr {
			return g, true
		}
	}
	return Gateway{}, false
}

// timers does whatever has come due.
func (n *node) timers() {
	h := n.now()
	if h >= n.nextGateways {
		n.nextGateways = h + gatewayEvery
		before := len(n.gws)
		n.gws = n.tr.Gateways()
		live := map[netip.Addr]bool{}
		for _, g := range n.gws {
			live[g.Addr.Addr()] = true
		}
		for k := range n.peers { // a network that is gone takes its peers with it
			if !live[k.gw] {
				delete(n.peers, k)
				n.changed = true
			}
		}
		if len(n.gws) != before {
			n.nextAlive = 0
		}
		n.afterPeersChanged()
	}
	if h >= n.nextAlive {
		n.announce()
	}
	gone := false
	for k, p := range n.peers {
		if h > p.until {
			delete(n.peers, k)
			gone = true
		}
	}
	if gone {
		n.changed = true
		n.afterPeersChanged()
	}
	for id, m := range n.measure {
		if h < m.due {
			continue
		}
		if m.tries >= pingTries {
			delete(n.measure, id)
			n.measureFailed(id)
			continue
		}
		m.tries++
		m.due = h + pingWait
		n.tr.Send(m.gw, m.to, encodePing(h, 0, false))
	}
	if n.cur.id != n.id && h >= n.nextRemeasure {
		n.nextRemeasure = h + remeasureEvery
		n.startMeasure(n.cur.id)
	}
}

// afterPeersChanged goes back to a session of its own when the last peer of
// the current one has gone, keeping tempo and beat.
func (n *node) afterPeersChanged() {
	if n.cur.id != n.id && n.sessionPeers() == 0 {
		n.say("the last Link peer left; carrying on alone")
		n.startOwn(n.cur.timeline, n.ghost(n.now()))
		n.announce()
	}
}

func (n *node) say(s string) {
	if n.log != nil {
		n.log(s)
	}
}

// handle takes one packet that arrived.
func (n *node) handle(p Packet) {
	gw, ok := n.gateway(p.Gateway)
	if !ok {
		return
	}
	if kind, st, err := decodeDiscovery(p.Data); err == nil {
		if st.node == n.id {
			return // our own multicast, heard back
		}
		n.discovery(gw, kind, st, p.From)
		return
	}
	kind, pg, body, err := decodeMeasure(p.Data)
	if err != nil {
		return
	}
	h := n.now()
	switch kind {
	case msgPing:
		if len(body) <= maxPingBody {
			n.tr.Send(gw.Addr.Addr(), p.From, encodePong(n.cur.id, n.ghost(h), body))
		}
	case msgPong:
		n.pong(pg, p.From, h)
	}
}

func (n *node) discovery(gw Gateway, kind byte, st peerState, from netip.AddrPort) {
	key := peerKey{st.node, gw.Addr.Addr()}
	if kind == msgByeBye {
		if _, ok := n.peers[key]; ok {
			delete(n.peers, key)
			n.changed = true
			n.afterPeersChanged()
		}
		return
	}
	if kind == msgAlive { // tell it about us at once, without waiting for our next turn
		n.tr.Send(gw.Addr.Addr(), from, encodeDiscovery(msgResponse, n.state(gw)))
	}
	if !st.endpoint.IsValid() {
		st.endpoint = from
	}
	old, known := n.peers[key]
	if !known && len(n.peers) >= maxPeers {
		return
	}
	if !known || old.state.session != st.session {
		n.changed = true
	}
	n.peers[key] = &peer{state: st, from: from, until: n.now() + int64(st.ttl)*1_000_000 + expiryGrace}
	if st.session == n.cur.id {
		// within a session the timeline that has got furthest wins: every
		// tempo change starts a new one at the beat the old one had reached
		if st.timeline.beatOrigin > n.cur.timeline.beatOrigin {
			n.cur.timeline = st.timeline
			n.changed = true
		}
		if st.ss.at > n.ss.at {
			n.ss = st.ss
			n.changed = true
		}
		return
	}
	o := n.others[st.session]
	if o == nil {
		if len(n.others) >= maxOthers {
			return
		}
		n.others[st.session] = &session{id: st.session, timeline: st.timeline}
		n.startMeasure(st.session)
		return
	}
	if st.timeline.beatOrigin > o.timeline.beatOrigin {
		o.timeline = st.timeline
	}
}

// startMeasure begins timing a session's clock against one of its peers:
// the one that started it if it is in sight, else any.
func (n *node) startMeasure(id ID) {
	if n.measure[id] != nil {
		return
	}
	var keys []peerKey
	for k, p := range n.peers {
		if p.state.session == id {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return
	}
	sort.Slice(keys, func(i, j int) bool {
		if (keys[i].node == id) != (keys[j].node == id) {
			return keys[i].node == id
		}
		if keys[i].node != keys[j].node {
			return keys[i].node.less(keys[j].node)
		}
		return keys[i].gw.Less(keys[j].gw)
	})
	k := keys[0]
	h := n.now()
	m := &measurement{session: id, gw: k.gw, to: n.peers[k].state.endpoint, due: h + pingWait}
	n.measure[id] = m
	n.tr.Send(m.gw, m.to, encodePing(h, 0, false))
}

// pong takes an answer to a ping. Each gives up to two readings of how far
// the session's ghost time is ahead of this clock, each taken at the middle
// of a round trip so the trip's length cancels out.
func (n *node) pong(pg ping, from netip.AddrPort, h int64) {
	m := n.measure[pg.session]
	if m == nil || m.to != from {
		return
	}
	n.tr.Send(m.gw, m.to, encodePing(h, pg.ghost, true))
	if pg.ghost != 0 && pg.host != 0 {
		m.data = append(m.data, float64(pg.ghost)-float64(h+pg.host)/2)
		if pg.hasPrev && pg.prevGhost != 0 {
			m.data = append(m.data, float64(pg.ghost+pg.prevGhost)/2-float64(pg.host))
		}
	}
	m.tries, m.due = 0, h+pingWait
	if len(m.data) > measurePoints {
		delete(n.measure, pg.session)
		sort.Float64s(m.data)
		mid := len(m.data) / 2
		med := m.data[mid]
		if len(m.data)%2 == 0 {
			med = (m.data[mid-1] + m.data[mid]) / 2
		}
		n.measured(pg.session, int64(math.Round(med)))
	}
}

func (n *node) measured(id ID, intercept int64) {
	h := n.now()
	if id == n.cur.id {
		if n.cur.intercept != intercept {
			n.cur.intercept = intercept
			n.changed = true
		}
		return
	}
	o := n.others[id]
	if o == nil {
		return
	}
	o.intercept, o.measured = intercept, true
	// the session that has been going longer wins; two of the same age are
	// settled by their names, so every peer picks the same one
	diff := (h + intercept) - n.ghost(h)
	if diff > sessionEps || (diff > -sessionEps && id.less(n.cur.id)) {
		old := n.cur
		n.cur = *o
		delete(n.others, id)
		n.others[old.id] = &old
		n.ss = startStop{}
		n.nextRemeasure = h + remeasureEvery
		n.changed = true
		n.say("joined a Link session")
		n.announce()
	}
}

func (n *node) measureFailed(id ID) {
	if id == n.cur.id {
		return // tried again at the next check
	}
	delete(n.others, id)
	for k, p := range n.peers { // forget them, so hearing one again starts afresh
		if p.state.session == id {
			delete(n.peers, k)
		}
	}
	n.changed = true
}

// setTempo starts a new timeline at host time at: the new tempo, from the
// beat the old timeline reaches then.
func (n *node) setTempo(bpm float64, at int64) {
	mpb := tempoMicros(clampTempo(bpm))
	if mpb == n.cur.timeline.microsPerBeat {
		return
	}
	g := n.ghost(at)
	beat := int64(math.Round(n.cur.timeline.beats(g) * 1e6))
	if beat <= n.cur.timeline.beatOrigin {
		beat = n.cur.timeline.beatOrigin + 1 // it must win over the one it replaces
	}
	n.cur.timeline = timeline{mpb, beat, g}
	n.changed = true
	n.announce()
}

// setPlaying starts or stops the session's transport at host time at.
func (n *node) setPlaying(on bool, at int64) {
	g := n.ghost(at)
	if g <= n.ss.at {
		g = n.ss.at + 1
	}
	n.ss = startStop{playing: on, beats: int64(math.Round(n.cur.timeline.beats(g) * 1e6)), at: g}
	n.changed = true
	n.announce()
}
