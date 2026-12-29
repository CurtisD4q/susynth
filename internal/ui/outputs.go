package ui

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/audio"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/link"
	"github.com/CurtisD4q/susynth/internal/midi"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/osc"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
)

type engineOutput = engine.Output

func openOSC(addr string) (engine.Output, error) {
	if err := validAddr(addr); err != nil {
		return nil, err
	}
	o, err := osc.Open(addr)
	if err != nil {
		return nil, err
	}
	return o, nil
}

// setsAddr is an address that sets may send OSC to: a number, as no name is looked up for a set.
func setsAddr(s string) (netip.Addr, error) {
	at, err := netip.ParseAddr(s)
	if err != nil || at.IsUnspecified() || at.IsMulticast() {
		return netip.Addr{}, fmt.Errorf("%q is no address of a computer: use its number, e.g. 192.168.1.20", s)
	}
	return at, nil
}

// Where the OSC of sets may go (config.OSCSets); "" is nowhere.
const oscHere, oscAddress = "here", "address"

// openSets is the output for what sets send themselves: it sends their OSC, and says what
// of it, or of their MIDI, goes nowhere.
func (a *App) openSets() engine.Output {
	allowed := netip.Addr{}
	if a.cfg.OSCSets == oscAddress {
		allowed, _ = setsAddr(a.cfg.OSCSetsTo)
	}
	seq := a.seq
	return osc.OpenSets(osc.Rules{On: a.cfg.OSCSets == oscHere || a.cfg.OSCSets == oscAddress, Allowed: allowed, Ports: []int{a.cfg.OSCInPort}, MIDI: a.cfg.MidiDev != "", Say: func(line int, text string) {
		if seq != nil {
			seq.SayAt(line, text, true)
		}
	}})
}

// applyOSCIn starts, moves or stops the OSC listener to match the
// settings. It listens on this computer only. Each message goes to the
// set: /glicol sets numbers in the code (live.Seq.OSCIn).
func (a *App) applyOSCIn() error {
	want := a.cfg.OSCIn
	if a.oscIn != nil && (!want || a.oscInPort != a.cfg.OSCInPort) {
		a.oscIn.Close()
		a.oscIn = nil
	}
	if !want || a.oscIn != nil {
		return nil
	}
	if a.cfg.OSCInPort < 1 || a.cfg.OSCInPort > 65535 {
		return fmt.Errorf("port %d is not a port number", a.cfg.OSCInPort)
	}
	seq := a.seq
	srv, err := osc.Listen(fmt.Sprintf("127.0.0.1:%d", a.cfg.OSCInPort), func(from string, m osc.Msg) {
		if seq == nil {
			return
		}
		args := make([]string, len(m.Args))
		for i, x := range m.Args {
			args[i] = osc.Text(x)
		}
		if a.deviceOSC(m.Addr, args) || a.panelOSC(m.Addr, args) {
			return // for the MIDI device
		}
		seq.OSCIn(m.Addr, args)
	})
	if err != nil {
		return err
	}
	a.oscIn, a.oscInPort = srv, a.cfg.OSCInPort
	return nil
}

// applyInput connects or disconnects live audio input to match the
// settings: ~input in the code, and // record, take it.
func (a *App) applyInput() {
	if a.feed != nil && !a.cfg.Input {
		a.eng.SetInput(nil)
		a.feed.Close()
		a.feed = nil
	}
	if a.cfg.Input && a.feed == nil {
		src, err := audio.OpenInput("auto")
		if err != nil {
			a.cfg.Input = false
			a.say("audio input: "+err.Error(), true)
		} else {
			a.feed = audio.NewFeed(src)
			a.eng.SetInput(a.feed)
		}
	}
	a.setCaps()
}

// applyPlugins starts (or starts afresh) the plug-ins the chains play,
// looking in the usual folders and any added in Settings. Where they cannot
// run, plugWhy says why and sets that name one play a built-in synth.
func (a *App) applyPlugins() {
	if a.plugs != nil {
		a.eng.SetPlugins(nil)
		a.plugs.Close()
		a.plugs = nil
	}
	env := os.Environ()
	if a.cfg.PluginDirs != "" {
		dirs := filepath.SplitList(os.Getenv("CLAP_PATH"))
		for _, d := range filepath.SplitList(a.cfg.PluginDirs) {
			dirs = append(dirs, paths.Expand(d))
		}
		env = append(env, "CLAP_PATH="+strings.Join(dirs, string(os.PathListSeparator)))
		dirs = filepath.SplitList(os.Getenv("VST3_PATH"))
		for _, d := range filepath.SplitList(a.cfg.PluginDirs) {
			dirs = append(dirs, paths.Expand(d))
		}
		env = append(env, "VST3_PATH="+strings.Join(dirs, string(os.PathListSeparator)))
	}
	seq := a.seq
	s, err := plughost.Open(plughost.SessionConfig{Env: env, Rate: engine.SampleRate, MaxFrames: 4096, Words: a.w,
		Held:    a.plugIsHeld,
		Effects: func() []string { return modules.EffectNames(engine.EffectNames()) },
		Buses:   func() plughost.Buses { return plughost.Ask(a.language(), engine.EffectNames()) },
		Log: func(text string, warn bool) {
			if seq != nil {
				seq.Say(text, warn)
			}
		}})
	if err != nil {
		a.plugWhy = err.Error()
		a.setCaps()
		return
	}
	a.plugs, a.plugWhy = s, ""
	a.eng.SetPlugins(s)
	a.keepPlugSounds() // the sounds saved with the set that is open
	go s.Scan()        // the Sounds page and Settings show what it finds
	a.setCaps()
	if a.seq != nil {
		a.seq.Replug() // what the chains playing ask for, from the new host
	}
}

// applyLink joins or leaves the Link session to match the settings. While
// joined, susynth's tempo and bar lines are the session's (see
// live.Seq.SetLink), and a set that says // bpm link plays in time with
// the other programs in it.
func (a *App) applyLink() {
	if a.lnk != nil && !a.cfg.Link {
		a.seq.SetLink(nil, 0)
		a.lnk.Stop()
		a.lnk = nil
	}
	if a.lnk == nil && a.cfg.Link {
		l, err := link.Start(link.Config{Tempo: a.eng.BPM(), Log: func(s string) { a.later(s, false) }})
		if err != nil {
			a.cfg.Link = false
			a.say("Link: "+err.Error(), true)
		} else {
			a.lnk, a.lnkPlaying = l, false
			a.applyLinkTiming()
		}
	}
	a.setCaps()
}

// linkQuantum is the bar length shared with the Link session, in beats.
func (a *App) linkQuantum() int {
	if a.cfg.LinkQuantum < 1 || a.cfg.LinkQuantum > 16 {
		return engine.BeatsPerCycle
	}
	return a.cfg.LinkQuantum
}

// applyLinkTiming gives the sequencer the bar length and offset from the
// settings.
func (a *App) applyLinkTiming() {
	if a.seq == nil {
		return
	}
	a.seq.SetLinkOffset(time.Duration(a.cfg.LinkOffset) * time.Millisecond)
	if a.lnk != nil {
		a.seq.SetLink(a.lnk, float64(a.linkQuantum()))
	}
}

// linkTransport tells the Link session that susynth has started or
// stopped, when start and stop are shared.
func (a *App) linkTransport(playing bool) {
	if a.lnk == nil || !a.cfg.LinkStart || a.lnkPlaying == playing {
		return
	}
	a.lnkPlaying = playing
	a.lnk.SetPlaying(playing, time.Now())
}

// pollLink starts or stops the set when another program in the session has
// pressed play or stop, when start and stop are shared.
func (a *App) pollLink() {
	if a.lnk == nil || !a.cfg.LinkStart {
		return
	}
	playing := a.lnk.State().Playing
	if playing == a.lnkPlaying {
		return
	}
	a.lnkPlaying = playing
	switch {
	case playing && !a.seq.Running():
		a.eval(true)
		a.say("started by the Link session", false)
	case !playing && a.seq.Running():
		a.seq.Stop(false)
		a.marks = map[int]bool{}
		a.say("stopped by the Link session", false)
	}
}

// setCaps notes what this machine can do now. Glicol is told none of it:
// only how late input reaches a recording is kept, for // record to line
// its takes up with the beat.
func (a *App) setCaps() {
	if a.feed != nil {
		a.inLate = a.inputLatency()
	}
	if a.seq != nil {
		a.seq.SetInputLatency(a.inLate)
	}
}

// applyMidiIn opens or closes the MIDI input to match the settings. Each
// message goes to the set (its // midi lines) and to what has been learnt.
func (a *App) applyMidiIn() error {
	want := paths.Expand(a.cfg.MidiIn)
	if a.midiIn != nil && a.midiInPath != want {
		a.midiIn.Close()
		a.midiIn, a.midiInPath, a.midiPorts = nil, "", nil
	}
	defer a.setCaps()
	if want == "" || a.midiIn != nil {
		return nil
	}
	if a.midiCC == nil {
		a.midiCC = make(chan midi.Message, 256)
	}
	if want == midi.AllDevices {
		all, err := midi.OpenAll(a.midiGot)
		if err != nil {
			return err
		}
		a.midiIn, a.midiInPath, a.midiPorts = all, want, all.Ports
		return nil
	}
	port := midi.PortName(want)
	in, err := midi.OpenIn(want, func(m midi.Message) { a.midiGot(port, m) })
	if err != nil {
		return err
	}
	a.midiPorts = func() []string { return []string{port} }
	a.midiIn, a.midiInPath = in, want
	return nil
}

// inputLatency is how late live input is against the beat when it is
// recorded: the input's own delay, and the output's, since the player
// keeps time with what they hear.
func (a *App) inputLatency() time.Duration {
	if a.feed == nil {
		return 0
	}
	d := a.feed.Latency() + a.eng.RunAhead()
	if a.sink != nil {
		d += a.outDelay() + a.eng.OutputMiss()
	}
	return d
}

// pollInput notes when the input's delay has changed (the feed holds
// more once it has run short), so // record keeps lining up.
func (a *App) pollInput() {
	if a.feed == nil || time.Since(a.inLateAt) < time.Second {
		return
	}
	a.inLateAt = time.Now()
	if d := a.inputLatency() - a.inLate; d > time.Millisecond || d < -time.Millisecond {
		a.setCaps()
	}
}
