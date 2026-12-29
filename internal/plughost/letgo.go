package plughost

import (
	"slices"
	"time"

	"github.com/CurtisD4q/susynth/internal/plugin"
)

// A plug-in that the code no longer names is kept for a while, so that it
// goes on as it was if it is named again: its helper is a program of its
// own, with memory and threads, and it makes a block of sound whenever the
// others do. So only the last ones that went are kept.

// keepGone is how many plug-ins that are gone are kept. The fullest set
// there is here (docs/design/whole-night) names five.
const keepGone = 8

// Use says which plug-ins the code names now, by the names it gives them.
// The others are gone, the last to go being kept the longest, and those
// that keepGone others have gone after are let go: their helpers end. One
// that Held speaks for is not, nor one that is still being loaded.
func (s *Session) Use(names []string) {
	used := map[string]bool{}
	for _, n := range names {
		used[key(n)] = true
	}
	s.mu.Lock()
	s.gone = slices.DeleteFunc(s.gone, func(p *plug) bool { return used[key(p.name)] || s.plugs[key(p.name)] != p })
	for _, p := range s.order {
		if !used[key(p.name)] && !slices.Contains(s.gone, p) {
			s.gone = append(s.gone, p)
		}
	}
	s.mu.Unlock()
	s.letGo()
}

// letGo ends the plug-ins that went longest ago, but for the last keepGone.
// It is asked again when one has loaded: until then it cannot be ended.
func (s *Session) letGo() {
	s.mu.Lock()
	var let []*plug
	kept := 0
	for _, p := range slices.Backward(s.gone) {
		if s.cfg.Held != nil && s.cfg.Held(p.name) {
			continue
		}
		if kept < keepGone {
			kept++
			continue
		}
		if st := p.life.State(); st.Sounding() || st == plugin.Closed {
			let = append(let, p)
		}
	}
	mine := func(p *plug) bool { return slices.Contains(let, p) }
	for _, p := range let {
		delete(s.plugs, key(p.name))
		if s.went == nil {
			s.went = map[string]string{}
		}
		s.went[key(p.name)] = p.name
	}
	s.gone = slices.DeleteFunc(s.gone, mine)
	s.order = slices.DeleteFunc(slices.Clone(s.order), mine) // others may be going through the old one
	s.mu.Unlock()
	for _, p := range let {
		if s.cfg.Wait {
			p.end()
		} else {
			go p.end() // it may have a question to answer first: nothing waits for it
		}
	}
}

// end stops p's helper and gives its memory back. Nothing finds p by its
// name any more; whoever still holds it finds it closed.
func (p *plug) end() {
	p.life.To(plugin.Closed) // first, so that no block of sound is asked of it while it ends
	p.lock <- struct{}{}
	defer func() { <-p.lock }()
	if p.h != nil {
		p.h.Stop(time.Second)
	}
	p.owed, p.fastOwed = 0, false
	p.done, p.status, p.lateWord = nil, nil, nil // they are in the memory given back
	p.mem.Close()
	p.mem = nil
}

// Serial is a number for the plug-in that goes by name now, or 0 for none:
// another one when it has been started afresh, so that who gave it its
// controls and its preset can tell that this one has not had them.
func (s *Session) Serial(name string) int64 {
	if p := s.plug(name); p != nil {
		return p.serial
	}
	return 0
}

// Kept says which sounds are saved with the set now: each is given to its
// plug-in when that is next loaded. One that is loaded has it already.
func (s *Session) Kept(saved map[string]Saved) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept = map[string]Saved{}
	for name, v := range saved {
		s.kept[key(name)] = v
	}
}

// Away is the sounds saved with the set of the plug-ins that Save has nothing of:
// those let go, and those that do not play at the moment. A set that is saved
// again keeps them, for when they come back.
func (s *Session) Away() map[string]Saved {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Saved{}
	for k, name := range s.went {
		if v, ok := s.kept[k]; ok && s.plugs[k] == nil {
			out[name] = v
		}
	}
	for _, p := range s.order {
		if v, ok := s.kept[key(p.name)]; ok && !p.life.State().Sounding() {
			out[p.name] = v
		}
	}
	return out
}
