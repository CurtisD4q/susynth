package rubyvm

import (
	"strings"
	"time"
)

// Protocol is the version of the line protocol between this Go side and
// runtime.rb. Both are built into the same binary, so today they always
// agree; the check at start-up is there for when the two can come apart.
// Raise it with any change to the commands or replies.
const Protocol = 1

// Capabilities are optional things this machine can do, which Ruby asks
// about with __cap?. None is on yet: each later feature turns its own on
// when it works here, so a set can check before using it.
const (
	CapSoundIn = "sound_in" // live audio in
	CapMIDIIn  = "midi_in"  // MIDI from a keyboard or controller
	CapPlugins = "plugins"  // VST3 and CLAP plug-ins
	CapOSC     = "osc"      // sending and receiving OSC from code
	CapLink    = "link"     // following a Link session on the network
)

// SetCapabilities tells Ruby what this machine can do. It is safe to call
// at any time; the list is sent again whenever Ruby restarts.
func (v *VM) SetCapabilities(caps []string) {
	v.mu.Lock()
	v.caps = append([]string(nil), caps...)
	v.mu.Unlock()
	if v.IsReady() {
		v.call.Lock()
		v.mu.Lock()
		c := v.caps
		v.mu.Unlock()
		// a failure here is a Ruby that has stopped answering: the next
		// run finds that out and says so
		_, _ = v.exchange("cap\t"+strings.Join(c, ",")+"\n", 2*time.Second)
		v.call.Unlock()
	}
}
