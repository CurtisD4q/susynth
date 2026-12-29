package ui

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/CurtisD4q/min-base/clean"
	txt "github.com/CurtisD4q/min-base/text"

	"github.com/CurtisD4q/susynth/internal/audio"
	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/midi"
	"github.com/CurtisD4q/susynth/internal/osc"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/synth"
)

const (
	setTheme = iota
	setAudio
	setOutDelay
	setLowBuffer
	setRealtime
	setInput
	setTempo
	setLink
	setLinkStart
	setLinkQuantum
	setLinkOffset
	setChangeOn
	setInternal
	setOSC
	setOSCAddr
	setOSCIn
	setOSCSets
	setMidiDev
	setMidiClock
	setMidiIn
	setMidiLearn
	setPlugins
	setPluginScan
	setSamples
	setFetch
	setCores
	setAutoLoad
	setRefresh
	setRollMotion
	setPlayPage
	setMouse
	setViewTerm
	numSettings
)

type settingRow struct{ label, hint string }

// hiddenSettings are settings the page does not show. Their values are
// kept in the config file.
var hiddenSettings = map[int]bool{}

// shownSettings are the settings on the page, in order.
func shownSettings() []int {
	var out []int
	for i := range int(numSettings) {
		if !hiddenSettings[i] {
			out = append(out, i)
		}
	}
	return out
}

var settingRows = [numSettings]settingRow{
	setTheme:       {"Theme", "default-dark, large (projector), contrast (washed-out projectors), pages painted on any terminal (light: silver, sand, cream, peach, meadow, lavender, ice, sky; dark: plum, denim, moss), or another shared theme: nord, gruvbox…"},
	setAudio:       {"Audio output", "auto = PulseAudio/PipeWire's server, which says what has been heard so the bar counter meets the sound; else built-in (native), then the ALSA player; none = silent (recording still works)"},
	setOutDelay:    {"Output delay", "how late this output plays what susynth gives it: raise it if the beat is heard after the bar counter moves, lower it if before · ←→ 5 ms · Enter: tap Space along to clicks and it is worked out"},
	setLowBuffer:   {"Low-latency buffer", "for the lowlatency output: how much sound it keeps in hand · smaller is heard sooner (for playing live input through), larger drops out less · 40 ms was all but clean on the machines it was tried on; 10 ms dropped out every second, and 3 and 5 ms want Real-time priority and a sound server working in small chunks (the MIDI device, Alt+K, says its chunk)"},
	setRealtime:    {"Real-time priority", "whether the sound runs ahead of other programs, so the screen or a browser cannot hold it up · Enter shows the one-line fix (Linux; then start susynth again)"},
	setInput:       {"Audio input", "live input from the system's default input, for ~input in the code (o: ~input >> lpf 800.0 1.0) · it holds as little in hand as this machine allows"},
	setTempo:       {"Tempo (BPM)", "the tempo of a set that does not say one in a {//} bpm comment; {Lang}'s bars, the bar counter and MIDI clock follow it"},
	setLink:        {"Link", "keep time with Ableton Live, Bitwig, Sonic Pi and other Link programs on your network: {Lang} plays at the session's tempo, and the first run starts on its bar line"},
	setLinkStart:   {"Link start/stop", "start and stop with the other Link programs that share theirs"},
	setLinkQuantum: {"Link bar length", "beats in the bar you share with the others: your first run waits for a multiple of it (4 unless the others use another)"},
	setLinkOffset:  {"Link offset", "milliseconds: raise it if you are heard late beside the others, lower it if early (it makes up for delay that cannot be measured, such as wireless speakers)"},
	setChangeOn:    {"Changes heard", "next bar: {Lang}'s way, so [[a new {notes} is||new notes are]] in step with the others; at once: within a few milliseconds"},
	setInternal:    {"Internal synth", "off = {Lang} is not heard here: only the MIDI output and SuperDirt play its notes"},
	setOSC:         {"OSC → SuperDirt", "send every note [[{Lang}'s {notes}s play||the set plays]] to SuperDirt, as /dirt/play bundles over UDP"},
	setOSCAddr:     {"OSC address", "Enter to edit host:port (SuperDirt default 127.0.0.1:57120)"},
	setOSCIn:       {"OSC in", "take OSC messages from this computer: /glicol/amp 0.5 sets the first number of ~amp as it plays · Enter to set the port (8000 unless you change it)"},
	setOSCSets:     {"OSC from sets", "whether the OSC that a set sends itself (osc, osc_send) goes out: off, to programs on this computer, or to one more address too · a set may be somebody else's, and a program that listens may do as it is told, so it is off until you turn it on · Enter gives the address, e.g. 192.168.1.20"},
	setMidiDev:     {"MIDI output", "where the notes [[{Lang}'s {notes}s play||the set plays]], and MIDI clock, go: one channel per track, drums on 10 · ←→ cycle detected devices · Enter to type a device path, e.g. /dev/snd/midiC1D0"},
	setMidiClock:   {"MIDI clock", "send clock, start and stop to the MIDI output, so external gear follows the tempo"},
	setMidiIn:      {"MIDI input", "knobs for MIDI learn, and for {//} midi comments in the set · ←→ all devices, one, or off · Enter to type a path"},
	setMidiLearn:   {"MIDI learn", "knobs tied to faders: press l on a Mixer strip, then move the knob · Enter forgets them all"},
	setPlugins:     {"Plug-ins", "CLAP and VST3 plug-ins, for a {part}'s notes ({//} lead plays NAME) or its sound ({//} lead through NAME) · Enter adds folders to look in, and looks again"},
	setPluginScan:  {"Look for plug-ins", "Enter looks through the plug-in folders again, for ones installed since susynth started (the Plug-ins page: r)"},
	setSamples:     {"Samples", "Enter reloads the samples folder (one sub-folder per bank of .wav files)"},
	setFetch:       {"Fetch samples from", "the sites a set may fetch samples from (a set for glicol.org can ask: addSampleFiles); you are asked the first time for each · Enter forgets them all"},
	setAutoLoad:    {"Reopen last set", "load the set you were editing when susynth starts"},
	setRollMotion:  {"Piano roll motion", "smooth slides the roll by eighths of a character; steps moves it a whole character at a time, for a font that draws part blocks with gaps"},
	setPlayPage:    {"Play page", "code and a tool beside it (Tracks, the piano roll, the Mixer, the log, Sounds, Plug-ins, the arrangement, automation or the MIDI device), or the code alone with the whole width · Alt+r 0 and Alt+r 1-9 do the same from the editor"},
	setMouse:       {"Mouse", "on: click to put the cursor or choose, drag to select code, the wheel scrolls (Alt+wheel turns a number), the right button opens a menu of keys · off: the terminal's own select and copy (or hold Shift while it is on) · Alt+O switches it"},
	setCores:       {"Glicol cores", "Glicol plays on one core; a set with more chains than one core plays easily is shared among this many, chains that use one another kept together · auto: as many as this computer has, up to four · used from the next time a set starts"},
	setRefresh:     {"Screen refresh", "how often the screen redraws: 60 Hz is smoothest; 30 or 15 Hz is lighter on slow terminals"},
	setViewTerm:    {"Viewer terminal", "what Alt+v opens a page's window in: auto finds yours (kitty, WezTerm, foot, Ptyxis, GNOME Terminal, Terminal…) · Enter to give your own, e.g. myterm -e {cmd}"},
}

func (a *App) samplesDir() string {
	if a.cfg.SamplesDir != "" {
		return paths.Expand(a.cfg.SamplesDir)
	}
	return paths.SamplesDir()
}

func (a *App) settingValue(i int) string {
	switch i {
	case setTheme:
		return a.th.Name
	case setAudio:
		return a.cfg.Sink
	case setOutDelay:
		if a.tap != nil {
			return a.tap.status()
		}
		if a.sink == nil || a.sink.Name() == "none" {
			return "no output"
		}
		miss := a.eng.OutputMiss()
		v := fmt.Sprintf("%d ms", (a.outDelay() + miss).Milliseconds())
		off := a.cfg.OutputDelay[a.sink.Name()]
		switch {
		case a.isHeard() && off != 0:
			v += fmt.Sprintf(" (measured %d %+d)", (a.sink.Latency() + miss).Milliseconds(), off)
		case a.isHeard():
			v += " (measured)"
		case off != 0:
			v += fmt.Sprintf(" (%s's %d %+d)", a.sink.Name(), a.sink.Latency().Milliseconds(), off)
		}
		return v + " · Enter: tap along"
	case setLowBuffer:
		v := fmt.Sprintf("%d ms", audio.LowLatencyBuffer().Milliseconds())
		if a.cfg.LowBuffer == 0 {
			v += " (default)"
		}
		return v
	case setRealtime:
		return a.realtimeValue()
	case setInput:
		if a.feed == nil {
			return "off"
		}
		return fmt.Sprintf("on (%s) · heard about %d ms late", a.feed.Name(), a.inputLatency().Milliseconds())
	case setTempo:
		return fmt.Sprintf("%.0f", a.eng.BPM())
	case setLink:
		if a.lnk == nil {
			return "off"
		}
		st := a.lnk.State()
		return fmt.Sprintf("on · %s · %.1f bpm", txt.Count(st.Peers, "peer"), st.Tempo)
	case setLinkStart:
		return onOff(a.cfg.LinkStart)
	case setLinkQuantum:
		return txt.Count(a.linkQuantum(), "beat")
	case setLinkOffset:
		return fmt.Sprintf("%+d ms", a.cfg.LinkOffset)
	case setPluginScan:
		return "Enter"
	case setChangeOn:
		return map[string]string{"bar": "next bar", "now": "at once"}[a.changeOn()]
	case setInternal:
		return onOff(a.cfg.Internal)
	case setOSC:
		if a.heldOff.OSC && !a.cfg.OSC {
			return "off: host not found"
		}
		return onOff(a.cfg.OSC)
	case setOSCAddr:
		return a.cfg.OSCAddr
	case setOSCIn:
		if !a.cfg.OSCIn {
			short, _ := a.oscInOff()
			return short
		}
		return fmt.Sprintf("on, port %d", a.cfg.OSCInPort)
	case setOSCSets:
		switch a.cfg.OSCSets {
		case oscHere:
			return "this computer"
		case oscAddress:
			return "this computer and " + a.cfg.OSCSetsTo
		}
		return "off"
	case setMidiDev:
		if a.cfg.MidiDev == "" {
			return heldOr(a.heldOff.MidiDev, a.midiDevWhy)
		}
		return a.cfg.MidiDev
	case setMidiClock:
		return onOff(a.cfg.MidiClock)
	case setMidiIn:
		switch {
		case a.cfg.MidiIn == "":
			return heldOr(a.heldOff.MidiIn, a.midiInWhy)
		case a.cfg.MidiIn == midi.AllDevices && a.midiPorts != nil:
			ports := a.midiPorts()
			if len(ports) == 0 {
				return "all devices (none plugged in yet)"
			}
			return "all devices: " + strings.Join(ports, ", ")
		case a.cfg.MidiIn == midi.AllDevices:
			return "all devices"
		}
		return a.cfg.MidiIn
	case setMidiLearn:
		if len(a.cfg.MidiMap) == 0 {
			return "nothing learnt"
		}
		return txt.Count(len(a.cfg.MidiMap), "knob") + " learnt"
	case setPlugins:
		if a.plugs == nil {
			if a.plugWhy == "" {
				return "off"
			}
			return "off: " + a.plugWhy
		}
		return plugCount(a.plugs.Found()) + " found"
	case setFetch:
		if len(a.cfg.FetchHosts) == 0 {
			return "nowhere yet: a set asks"
		}
		return strings.Join(a.cfg.FetchHosts, ", ")
	case setSamples:
		n := 0
		for _, b := range synth.Banks() {
			n += len(b.Samples)
		}
		return fmt.Sprintf("%d banks, %d files", len(synth.Banks()), n)
	case setAutoLoad:
		return onOff(a.cfg.AutoLoad)
	case setCores:
		busy, playing := 0, ""
		if a.seq != nil {
			_, busy = a.seq.Cores()
		}
		if busy > 1 {
			playing = fmt.Sprintf(" · %d playing", busy)
		}
		if a.cfg.Cores <= 0 {
			return "auto" + playing // how many that is differs by computer: the hint says
		}
		return fmt.Sprintf("%d%s", a.cfg.Cores, playing)
	case setRefresh:
		return fmt.Sprintf("%d Hz", a.cfg.FrameHz)
	case setRollMotion:
		if a.cfg.RollSteps {
			return "steps"
		}
		return "smooth"
	case setPlayPage:
		if a.cfg.CodeOnly {
			return "code only"
		}
		return "code and a tool"
	case setMouse:
		if a.cfg.MouseOff {
			return "off (the terminal's)"
		}
		return "on"
	case setViewTerm:
		if a.cfg.ViewTerm != "" {
			return a.cfg.ViewTerm
		}
		if t, ok := a.viewTerm([]string{"susynth"}, ""); ok {
			return "auto: " + t.name
		}
		return "auto: none found"
	}
	return ""
}

// changesItself says when a change is heard of a language that has that itself.
const changesItself = "when a change is heard is {Lang}'s own to say: for its sets this makes no difference"

// changeOn is when changes are heard: bar (the default, Glicol's way) or
// now.
func (a *App) changeOn() string {
	if a.cfg.ChangeOn != "now" {
		return "bar"
	}
	return a.cfg.ChangeOn
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (a *App) changeSetting(i, d int, enter bool) {
	switch i {
	case setTheme:
		n := len(themes)
		for k, t := range themes {
			if t == a.th {
				a.th = themes[((k+d)%n+n)%n]
				a.usePalette()
				break
			}
		}
		a.cfg.Theme = a.th.Name
	case setAudio:
		a.stepAudio(d)
	case setOutDelay:
		if a.sink == nil || a.sink.Name() == "none" {
			return
		}
		if enter {
			a.startTap()
			return
		}
		a.setOutOffset(a.cfg.OutputDelay[a.sink.Name()] + 5*d)
	case setLowBuffer:
		a.stepLowBuffer(d)
	case setRealtime:
		if enter {
			if on, _, _ := a.eng.Realtime(); on {
				a.say("real-time priority is on: nothing to fix", false)
			} else {
				a.say("to allow it: "+realtimeFix()+" — then start susynth again", false)
			}
		}
		return
	case setTempo:
		if a.lnk != nil { // the tempo is the session's: change it for everyone
			bpm := math.Round(a.lnk.State().Tempo) + float64(d)
			a.lnk.SetTempo(bpm, time.Now())
			a.cfg.BPM = bpm
			break
		}
		a.eng.SetBPM(a.eng.BPM() + float64(d))
		a.cfg.BPM = a.eng.BPM()
	case setLink:
		a.cfg.Link = !a.cfg.Link
		a.applyLink()
	case setLinkStart:
		a.cfg.LinkStart = !a.cfg.LinkStart
	case setLinkQuantum:
		a.cfg.LinkQuantum = max(1, min(16, a.linkQuantum()+d))
		a.applyLinkTiming()
	case setLinkOffset:
		a.cfg.LinkOffset = max(-250, min(250, a.cfg.LinkOffset+d))
		a.applyLinkTiming()
	case setPluginScan:
		if enter {
			a.rescanPlugins()
		}
		return
	case setChangeOn:
		if a.changeOn() == "bar" {
			a.cfg.ChangeOn = "now"
		} else {
			a.cfg.ChangeOn = "bar"
		}
		a.cfg.StartOnBar = a.cfg.ChangeOn == "bar"
		if a.seq != nil {
			a.seq.SetChangeOn(a.cfg.ChangeOn)
		}
	case setInput:
		a.cfg.Input = !a.cfg.Input
		a.applyInput()
	case setInternal:
		a.cfg.Internal = !a.cfg.Internal
		a.applyOutputs()
	case setOSC:
		a.cfg.OSC = !a.cfg.OSC
		if a.heldOff.OSC && d < 0 { // it is on, and its host was not found: ← takes it off
			a.cfg.OSC, a.heldOff.OSC = false, false
		}
		a.applyOutputs()
	case setOSCAddr:
		if enter {
			a.startPrompt("oscaddr", "OSC host:port: ", a.cfg.OSCAddr)
		}
		return
	case setViewTerm:
		if enter {
			a.startPrompt("viewterm", "viewer terminal ({cmd} is the viewer; empty: find one): ", a.cfg.ViewTerm)
		}
		return
	case setPlugins:
		if enter {
			a.startPrompt("plugindirs", "more plug-in folders (a:b): ", a.cfg.PluginDirs)
		}
		return
	case setOSCIn:
		if enter {
			a.startPrompt("oscinport", "OSC in port: ", fmt.Sprint(a.cfg.OSCInPort))
			return
		}
		a.cfg.OSCIn = !a.cfg.OSCIn
		a.applyOutputs()
	case setOSCSets:
		if enter {
			a.startPrompt("oscsets", "sets may send OSC to this computer and to (an address such as 192.168.1.20): ", a.cfg.OSCSetsTo)
			return
		}
		ways := []string{"", oscHere}
		if a.cfg.OSCSetsTo != "" {
			ways = append(ways, oscAddress)
		}
		i := max(0, slices.Index(ways, a.cfg.OSCSets))
		a.cfg.OSCSets = ways[((i+d)%len(ways)+len(ways))%len(ways)]
		a.applyOutputs()
	case setMidiDev:
		if enter {
			a.startPrompt("mididev", "MIDI device path (empty = off): ", a.cfg.MidiDev)
			return
		}
		opts := append([]string{""}, midi.Devices()...)
		idx := 0
		for k, o := range opts {
			if o == a.cfg.MidiDev {
				idx = k
			}
		}
		a.cfg.MidiDev = opts[((idx+d)%len(opts)+len(opts))%len(opts)]
		if len(opts) == 1 {
			a.say("no MIDI devices found — press Enter to type a device path", true)
		}
		a.applyOutputs()
	case setMidiClock:
		a.cfg.MidiClock = !a.cfg.MidiClock
		a.applyOutputs()
	case setMidiIn:
		if enter {
			a.startPrompt("midiin", "MIDI input device path (empty = off): ", a.cfg.MidiIn)
			return
		}
		opts := append([]string{"", midi.AllDevices}, midi.Devices()...)
		idx := 0
		for k, o := range opts {
			if o == a.cfg.MidiIn {
				idx = k
			}
		}
		a.cfg.MidiIn = opts[((idx+d)%len(opts)+len(opts))%len(opts)]
		a.applyOutputs()
	case setMidiLearn:
		if enter && len(a.cfg.MidiMap) > 0 {
			a.cfg.MidiMap = nil
			a.say("every learnt knob is forgotten", false)
		} else {
			a.say("on the Mixer or a plug-in's controls, l then a move of a knob ties it · L forgets one", false)
		}
	case setSamples:
		if enter {
			a.reloadSamples(true)
		}
		return
	case setFetch:
		if enter && len(a.cfg.FetchHosts) > 0 {
			a.cfg.FetchHosts = nil
			live.AllowHosts(nil)
			a.say("sets may fetch samples from nowhere, until you say so again", false)
		} else {
			a.say("a set that asks for a sample from the web asks you first, once for each site", false)
			return
		}
	case setAutoLoad:
		a.cfg.AutoLoad = !a.cfg.AutoLoad
	case setRollMotion:
		a.cfg.RollSteps = !a.cfg.RollSteps
	case setPlayPage:
		a.cfg.CodeOnly = !a.cfg.CodeOnly
		a.tp.focus = false
	case setMouse:
		a.setMouse(a.cfg.MouseOff, false)
	case setCores:
		// auto, then 1 up to what this computer has
		n := min(runtime.NumCPU(), live.MaxEngines) + 1
		a.cfg.Cores = ((max(a.cfg.Cores, 0)+d)%n + n) % n
		if a.seq != nil {
			a.seq.SetCores(a.cfg.Cores)
		}
	case setRefresh:
		opts := []int{15, 30, 60}
		for k, o := range opts {
			if o == a.cfg.FrameHz {
				a.cfg.FrameHz = opts[((k+d)%3+3)%3]
				break
			}
		}
	}
	a.saveConfig()
}

// heldByAnother reports whether a port or a device was not opened because
// another program has it.
func heldByAnother(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.EBUSY)
}

// notThere reports whether a device was not opened because it is not there:
// unplugged, or not yet plugged in.
func notThere(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENXIO) || errors.Is(err, syscall.ENODEV) || errors.Is(err, midi.ErrNoDevices)
}

// whyHeld says in a word why a device that is chosen is off, for its row.
func whyHeld(err error) string {
	if heldByAnother(err) {
		return "in use"
	}
	return "not there"
}

// heldOr is what the row of a device that is off says: why, where one is
// chosen (held).
func heldOr(held, why string) string {
	if held == "" {
		return "off"
	}
	return "off: " + why
}

// plainWhy is an error without what was being done: "permission denied".
func plainWhy(err error) string {
	for e := errors.Unwrap(err); e != nil; e = errors.Unwrap(e) {
		err = e
	}
	return err.Error()
}

// oscInOff is what Settings says of OSC in while it is off: why, where it
// could not be switched on. What another program has is looked at again
// each second it is on the screen, since that one may have ended. short is
// for the row, which has some twenty columns, and why for the line below.
func (a *App) oscInOff() (short, why string) {
	switch {
	case a.heldOff.OSCIn:
		if now := time.Now(); now.Sub(a.oscInLook) > time.Second {
			a.oscInLook = now
			srv, err := osc.Listen(fmt.Sprintf("127.0.0.1:%d", a.cfg.OSCInPort), func(string, osc.Msg) {})
			if a.oscInTaken = err != nil; err == nil {
				srv.Close()
			}
		}
		if a.oscInTaken {
			return fmt.Sprintf("off: port %d in use", a.cfg.OSCInPort), fmt.Sprintf("port %d is in use by another program (a second susynth, say): close that one, or Enter sets another port", a.cfg.OSCInPort)
		}
		return fmt.Sprintf("off: port %d free", a.cfg.OSCInPort), fmt.Sprintf("another program had port %d, and it is free again: → turns this on", a.cfg.OSCInPort)
	case a.oscInWhy != "":
		return "off: " + a.oscInWhy, a.oscInWhy
	}
	return "off", ""
}

// settingHint is the line below the settings, about the row i.
func (a *App) settingHint(i int) string {
	hint := a.w(settingRows[i].hint)
	if i == setChangeOn && a.changesItself() {
		return a.w(changesItself)
	}
	if i == setOSCIn && !a.cfg.OSCIn {
		if _, why := a.oscInOff(); why != "" {
			return why + " · " + hint
		}
	}
	return hint
}

// saveCfg saves the settings: as they are here, but for what is off only
// because another program has it (applyOutputs).
//
// Where the file has a mistake in it, somebody edited it while susynth was
// open. It is kept beside the new one, and that is said once the message of
// what saved the settings has been.
func (a *App) saveCfg() error {
	c := a.cfg
	c.OSCIn = c.OSCIn || a.heldOff.OSCIn
	c.OSC = c.OSC || a.heldOff.OSC
	c.MidiIn = cmp.Or(c.MidiIn, a.heldOff.MidiIn)
	c.MidiDev = cmp.Or(c.MidiDev, a.heldOff.MidiDev)
	kept, err := c.Save()
	if kept != "" && kept != a.cfgKept {
		a.cfgKept = kept
		a.later("config.json had a mistake in it: it is kept as "+kept+", and the settings as they are here were saved", true)
	}
	return err
}

// settingsRead says what was wrong with the settings file, if anything was,
// and keeps the file as it is before anything is saved over it.
func (a *App) settingsRead() {
	fault := a.cfg.Fault()
	if fault == nil {
		return
	}
	said := "config.json could not be read (" + clean.Line(fault.Error()) + "): the settings are the defaults"
	if !fault.All() {
		said = "config.json has a mistake in it (" + clean.Line(fault.Error()) + "): " + map[bool]string{true: "that setting is", false: "those settings are"}[len(fault.Settings) == 1] + " at the default"
	}
	kept, err := config.Keep()
	if err != nil {
		a.say(said+", and nothing will be saved over it: "+withoutPath(err), true)
		return
	}
	a.cfgKept = kept
	a.say(said+", and the file is kept as "+kept, true)
}

func (a *App) saveConfig() {
	if err := a.saveCfg(); err != nil {
		a.say("could not save settings: "+withoutPath(err), true)
	}
}

func (a *App) stepAudio(d int) {
	opts := append([]string{"auto"}, audio.Available()...)
	opts = append(opts, "none")
	idx := 0
	for i, o := range opts {
		if o == a.cfg.Sink {
			idx = i
		}
	}
	a.cfg.Sink = opts[((idx+d)%len(opts)+len(opts))%len(opts)]
	a.startAudio(a.cfg.Sink)
	if !a.statusErr {
		a.say("audio: "+a.sink.Name()+" (setting: "+a.cfg.Sink+")", false)
	}
}

// ---- outputs, samples ----------------------------------------------------------------

// applyOutputs (re)creates the OSC and MIDI outputs from the config.
func (a *App) applyOutputs() {
	var next []engineOutput
	var problems []string
	// one that is off here only since another program (a second susynth) has
	// it stays on in the settings: closing this one must not turn it off
	// for the other. So does one that is not there now, a device that is
	// unplugged or a host that is not found: it is tried again at the next start
	const stays = " (your setting stays, for when it is there)"
	if a.cfg.OSCIn { // tried again
		a.heldOff.OSCIn, a.oscInWhy = false, ""
	}
	if err := a.applyOSCIn(); err != nil {
		problems = append(problems, "OSC in: "+err.Error())
		a.heldOff.OSCIn = heldByAnother(err)
		a.oscInWhy = plainWhy(err)
		if !strings.Contains(a.oscInWhy, "port") {
			a.oscInWhy = fmt.Sprintf("port %d: %s", a.cfg.OSCInPort, a.oscInWhy)
		}
		a.cfg.OSCIn = false
	}
	if a.cfg.MidiIn != "" {
		a.heldOff.MidiIn = ""
	}
	if err := a.applyMidiIn(); err != nil {
		said := "MIDI in: " + err.Error()
		if heldByAnother(err) || notThere(err) {
			a.heldOff.MidiIn, a.midiInWhy = a.cfg.MidiIn, whyHeld(err)
			said += stays
		}
		problems = append(problems, said)
		a.cfg.MidiIn = ""
	}
	if a.cfg.OSC {
		a.heldOff.OSC = false
		if o, err := openOSC(a.cfg.OSCAddr); err != nil {
			problems = append(problems, "OSC: "+err.Error()+stays)
			a.heldOff.OSC, a.cfg.OSC = true, false
		} else {
			next = append(next, o)
		}
	}
	if a.cfg.MidiDev != "" {
		a.heldOff.MidiDev = ""
		if o, err := midi.Open(paths.Expand(a.cfg.MidiDev), a.cfg.MidiClock); err != nil {
			said := "MIDI: " + err.Error()
			if heldByAnother(err) || notThere(err) {
				a.heldOff.MidiDev, a.midiDevWhy = a.cfg.MidiDev, whyHeld(err)
				said += stays
			}
			problems = append(problems, said)
			a.cfg.MidiDev = ""
		} else {
			next = append(next, o)
		}
	}
	next = append(next, a.openSets())
	old := a.outs
	a.outs = next
	a.eng.SetOutputs(next)
	a.eng.SetInternal(a.cfg.Internal)
	var delay time.Duration
	if a.cfg.Internal && a.sink != nil {
		delay = a.outDelay() // line external gear up with the delayed audio
	}
	a.eng.SetOutputDelay(delay)
	for _, o := range old {
		o.Close()
	}
	if len(problems) > 0 {
		a.say(strings.Join(problems, " · ")+" — switched off", true)
	}
}

func validAddr(s string) error {
	h, p, err := net.SplitHostPort(s)
	if err != nil || h == "" || p == "" {
		return fmt.Errorf("use host:port, e.g. 127.0.0.1:57120")
	}
	return nil
}

func (a *App) reloadSamples(report bool) {
	banks, files, err := synth.LoadSamples(a.samplesDir())
	switch {
	case err != nil:
		a.say(fmt.Sprintf("samples: %d banks, %d files loaded — %v", banks, files, err), true)
	case a.statusErr && !report:
		// keep an earlier error (e.g. no audio player) on screen
	case report || banks > 0:
		if banks == 0 {
			a.say("no samples found in "+a.samplesDir()+" (make a sub-folder per bank with .wav files)", false)
		} else {
			a.say(fmt.Sprintf("samples: %d banks, %d files from %s", banks, files, a.samplesDir()), false)
		}
	}
}

// lowBuffers are the lowlatency output's buffers to choose from (ms).
var lowBuffers = []int{3, 5, 10, 15, 20, 30, 40, 60, 80}

// stepLowBuffer moves the lowlatency output's buffer d steps, and opens
// that output again if it is the one playing.
func (a *App) stepLowBuffer(d int) {
	cur := int(audio.LowLatencyBuffer().Milliseconds())
	k := 0
	for i, b := range lowBuffers {
		if b <= cur {
			k = i
		}
	}
	k = max(0, min(len(lowBuffers)-1, k+d))
	a.cfg.LowBuffer = lowBuffers[k]
	if time.Duration(a.cfg.LowBuffer)*time.Millisecond == audio.DefaultLowLatencyBuffer {
		a.cfg.LowBuffer = 0
	}
	a.applyLowBuffer()
	if audio.LowLatency(a.sink) {
		a.startAudio(a.cfg.Sink)
	}
}

// applyLowBuffer gives the lowlatency output's buffer to the output and
// the engine (from the next time the output opens).
func (a *App) applyLowBuffer() {
	audio.SetLowLatencyBuffer(time.Duration(a.cfg.LowBuffer) * time.Millisecond)
	a.eng.SetLowLatencyBuffer(audio.LowLatencyBuffer())
}

// realtimeValue is the Real-time priority row: on, or off and why.
func (a *App) realtimeValue() string {
	on, why, live := a.eng.Realtime()
	switch {
	case !live:
		return "not playing yet"
	case on:
		return "on"
	case strings.Contains(why, "not permitted") || strings.Contains(why, "permission"):
		return "off: not allowed (Enter)"
	case why != "":
		return "off: " + why
	}
	return "off"
}

// realtimeFix is the command that lets this susynth ask for real-time
// priority: the README's "Real-time priority".
func realtimeFix() string {
	path := `"$(command -v susynth)"`
	if p, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		path = p
		if strings.ContainsAny(p, " '\"$") {
			path = "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
		}
	}
	return "sudo setcap cap_sys_nice+ep " + path
}
