package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/susynth/susynth/internal/audio"
	"github.com/susynth/susynth/internal/engine"
	"github.com/susynth/susynth/internal/midi"
	"github.com/susynth/susynth/internal/osc"
	"github.com/susynth/susynth/internal/paths"
	"github.com/susynth/susynth/internal/plughost"
	"github.com/susynth/susynth/internal/rubyvm"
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

// oscSender is the output that sends what osc and osc_send in code make.
func (a *App) oscSender() engine.Output { return osc.NewSender() }

// applyOSCIn starts, moves or stops the OSC listener to match the
// settings. It listens on this computer only. Each message becomes a cue
// named as in Sonic Pi: "/osc:127.0.0.1:53000/trigger/kick".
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
			args[i] = osc.Code(x)
		}
		seq.ExternalCue("/osc:"+from+m.Addr, args)
	})
	if err != nil {
		return err
	}
	a.oscIn, a.oscInPort = srv, a.cfg.OSCInPort
	return nil
}

// applyInput connects or disconnects live audio input to match the
// settings, and tells Ruby whether sound_in can play.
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

// applyPlugins starts (or starts afresh) the plug-ins use_plugin plays,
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
	}
	seq := a.seq
	s, err := plughost.Open(plughost.SessionConfig{Env: env, Rate: engine.SampleRate, MaxFrames: 4096,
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
	go s.Scan() // the Sounds page and Settings show what it finds
	a.setCaps()
}

// setCaps tells Ruby what this machine can do now.
func (a *App) setCaps() {
	caps := []string{rubyvm.CapOSC}
	if a.plugs != nil {
		caps = append(caps, rubyvm.CapPlugins)
	}
	if a.feed != nil {
		caps = append(caps, rubyvm.CapSoundIn)
	}
	if a.midiIn != nil {
		caps = append(caps, rubyvm.CapMIDIIn)
	}
	if a.vm != nil {
		a.vm.SetCapabilities(caps)
	}
}

// applyMidiIn opens or closes the MIDI input to match the settings. Each
// message becomes a cue named as in Sonic Pi:
// "/midi:midic1d0:1/note_on" with the note and velocity.
func (a *App) applyMidiIn() error {
	want := paths.Expand(a.cfg.MidiIn)
	if a.midiIn != nil && a.midiInPath != want {
		a.midiIn.Close()
		a.midiIn, a.midiInPath = nil, ""
	}
	defer a.setCaps()
	if want == "" || a.midiIn != nil {
		return nil
	}
	seq, port := a.seq, midi.PortName(want)
	in, err := midi.OpenIn(want, func(m midi.Message) {
		if seq == nil || m.Kind == "" {
			return
		}
		seq.ExternalCue(m.Cue(port))
	})
	if err != nil {
		return err
	}
	a.midiIn, a.midiInPath = in, want
	return nil
}
