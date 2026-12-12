package ui

import (
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	txt "github.com/CurtisD4q/min-base/text"

	"github.com/susynth/susynth-sonicpi/internal/audio"
	"github.com/susynth/susynth-sonicpi/internal/midi"
	"github.com/susynth/susynth-sonicpi/internal/paths"
	"github.com/susynth/susynth-sonicpi/internal/synth"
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
	setMidiDev
	setMidiClock
	setMidiIn
	setMidiLearn
	setPlugins
	setPluginScan
	setSamples
	setAutoLoad
	setRefresh
	setRollMotion
	setPlayPage
	setViewTerm
	numSettings
)

type settingRow struct{ label, hint string }

var settingRows = [numSettings]settingRow{
	setTheme:       {"Theme", "default-dark, large (projector), contrast (washed-out projectors), or a shared theme: nord, gruvbox, catppuccin, tokyo-night…"},
	setAudio:       {"Audio output", "auto = PulseAudio/PipeWire's server, which says what has been heard so the piano roll's line meets the sound; else built-in (native), then the ALSA player; none = silent (recording still works)"},
	setOutDelay:    {"Output delay", "how late this output plays what susynth-sonicpi gives it: raise it if notes are heard after the piano roll's line, lower it if before · ←→ 5 ms · Enter: tap Space along to clicks and susynth-sonicpi works it out"},
	setLowBuffer:   {"Low-latency buffer", "for the lowlatency output: how much sound it keeps in hand · smaller is heard sooner (for playing live input through), larger drops out less · 40 ms was all but clean on the machines it was tried on; 10 ms dropped out every second"},
	setRealtime:    {"Real-time priority", "whether the sound runs ahead of other programs, so the screen, Ruby or a browser cannot hold it up · Enter shows the one-line fix (Linux; then start susynth-sonicpi again)"},
	setInput:       {"Audio input", "live input for sound_in, live_audio and record_input, from the system's default input · it holds as little in hand as this machine allows"},
	setTempo:       {"Tempo (BPM)", "bar counter and MIDI clock until your code calls use_bpm (Sonic Pi starts at 60)"},
	setLink:        {"Link", "keep time with Ableton Live, Bitwig, Sonic Pi and other Link programs on your network; code keeps to it with use_bpm :link"},
	setLinkStart:   {"Link start/stop", "start and stop with the other Link programs that share theirs (the first run still waits for the session's bar line)"},
	setLinkQuantum: {"Link bar length", "beats in the bar you share with the others: your first run, and the link command, wait for a multiple of it (4 unless the others use another)"},
	setLinkOffset:  {"Link offset", "milliseconds: raise it if you are heard late beside the others, lower it if early (it makes up for delay susynth-sonicpi cannot measure, such as wireless speakers)"},
	setChangeOn:    {"Changes heard", "next beat or next bar: a changed loop carries on from where it is; next pass: Sonic Pi's way"},
	setInternal:    {"Internal synth", "off = only OSC/MIDI devices make sound (events still flow)"},
	setOSC:         {"OSC → SuperDirt", "send every note to SuperDirt as /dirt/play bundles over UDP"},
	setOSCAddr:     {"OSC address", "Enter to edit host:port (SuperDirt default 127.0.0.1:57120)"},
	setOSCIn:       {"OSC in", "take OSC messages from this computer as cues: sync \"/osc*/trigger\" · Enter to set the port (Sonic Pi's is 4560)"},
	setMidiDev:     {"MIDI output", "←→ cycle detected devices · Enter to type a device path, e.g. /dev/snd/midiC1D0"},
	setMidiClock:   {"MIDI clock", "send clock, start and stop so external gear follows susynth-sonicpi's tempo"},
	setMidiIn:      {"MIDI input", "keys and knobs as cues: sync \"/midi*/note_on\", get \"/midi*/control_change\" · ←→ all devices, one, or off · Enter to type a path"},
	setMidiLearn:   {"MIDI learn", "knobs tied to faders and plug-in controls: press l on a Mixer strip or a plug-in's control, then move the knob · Enter forgets them all"},
	setPlugins:     {"Plug-ins", "CLAP and VST3 instruments for use_plugin \"name\" (the Sounds page lists them) · Enter adds folders to look in, and looks again"},
	setPluginScan:  {"Look for plug-ins", "Enter looks through the plug-in folders again, for ones installed since susynth-sonicpi started (the Plug-ins page: r)"},
	setSamples:     {"Samples", "Enter reloads the samples folder (one sub-folder per bank of .wav files)"},
	setAutoLoad:    {"Reopen last set", "load the set you were editing when susynth-sonicpi starts"},
	setRollMotion:  {"Piano roll motion", "smooth slides the roll by eighths of a character; steps moves it a whole character at a time, for a font that draws part blocks with gaps"},
	setPlayPage:    {"Play page", "code and a tool beside it (Tracks, the piano roll, the Mixer, the log…), or the code alone with the whole width · Alt+r 0 and Alt+r 1-6 do the same from the editor"},
	setRefresh:     {"Screen refresh", "how often the screen redraws: 60 Hz is smoothest; 30 or 15 Hz is lighter on slow terminals"},
	setViewTerm:    {"Viewer terminal", "what Alt+v opens a page's window in: auto finds yours (kitty, WezTerm, GNOME Terminal, Terminal…) · Enter to give your own, e.g. myterm -e {cmd}"},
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
		return map[string]string{"beat": "next beat", "bar": "next bar", "pass": "next pass"}[a.changeOn()]
	case setInternal:
		return onOff(a.cfg.Internal)
	case setOSC:
		return onOff(a.cfg.OSC)
	case setOSCAddr:
		return a.cfg.OSCAddr
	case setOSCIn:
		if !a.cfg.OSCIn {
			return "off"
		}
		return fmt.Sprintf("on, port %d", a.cfg.OSCInPort)
	case setMidiDev:
		if a.cfg.MidiDev == "" {
			return "off"
		}
		return a.cfg.MidiDev
	case setMidiClock:
		return onOff(a.cfg.MidiClock)
	case setMidiIn:
		switch {
		case a.cfg.MidiIn == "":
			return "off"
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
	case setSamples:
		n := 0
		for _, b := range synth.Banks() {
			n += len(b.Samples)
		}
		return fmt.Sprintf("%d banks, %d files", len(synth.Banks()), n)
	case setAutoLoad:
		return onOff(a.cfg.AutoLoad)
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
	case setViewTerm:
		if a.cfg.ViewTerm != "" {
			return a.cfg.ViewTerm
		}
		if t, ok := a.viewTerm([]string{"susynth-sonicpi"}, ""); ok {
			return "auto: " + t.name
		}
		return "auto: none found"
	}
	return ""
}

// changeOn is when changes are heard: beat (the default), bar or pass.
func (a *App) changeOn() string {
	if a.cfg.ChangeOn == "" {
		return "beat"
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
				a.say("to allow it: "+realtimeFix()+" — then start susynth-sonicpi again", false)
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
		opts := []string{"beat", "bar", "pass"}
		k := 0
		for i, o := range opts {
			if o == a.changeOn() {
				k = i
			}
		}
		a.cfg.ChangeOn = opts[((k+d)%3+3)%3]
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
	case setAutoLoad:
		a.cfg.AutoLoad = !a.cfg.AutoLoad
	case setRollMotion:
		a.cfg.RollSteps = !a.cfg.RollSteps
	case setPlayPage:
		a.cfg.CodeOnly = !a.cfg.CodeOnly
		a.tp.focus = false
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

func (a *App) saveConfig() {
	if err := a.cfg.Save(); err != nil {
		a.say("could not save settings: "+err.Error(), true)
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
	next := []engineOutput{a.oscSender()}
	var problems []string
	if err := a.applyOSCIn(); err != nil {
		problems = append(problems, "OSC in: "+err.Error())
		a.cfg.OSCIn = false
	}
	if err := a.applyMidiIn(); err != nil {
		problems = append(problems, "MIDI in: "+err.Error())
		a.cfg.MidiIn = ""
	}
	if a.cfg.OSC {
		if o, err := openOSC(a.cfg.OSCAddr); err != nil {
			problems = append(problems, "OSC: "+err.Error())
			a.cfg.OSC = false
		} else {
			next = append(next, o)
		}
	}
	if a.cfg.MidiDev != "" {
		if o, err := midi.Open(paths.Expand(a.cfg.MidiDev), a.cfg.MidiClock); err != nil {
			problems = append(problems, "MIDI: "+err.Error())
			a.cfg.MidiDev = ""
		} else {
			next = append(next, o)
		}
	}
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
	if a.seq != nil {
		a.seq.RefreshTables()
	}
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
var lowBuffers = []int{10, 15, 20, 30, 40, 60, 80}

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

// realtimeFix is the command that lets this susynth-sonicpi ask for real-time
// priority: the README's "Real-time priority".
func realtimeFix() string {
	path := `"$(command -v susynth-sonicpi)"`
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
