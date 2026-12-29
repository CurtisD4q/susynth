// Package config persists the few settings susynth keeps between runs.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/internal/dirlock"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// Config is saved as config.json in the config dir.
type Config struct {
	Theme string `json:"theme"` // default-dark, large, contrast, or one of Mint's themes (nord, gruvbox, catppuccin…)
	Sink  string `json:"sink"`  // auto | pipewire | pulseaudio | alsa | none
	// OutputDelay is, by output (native, pipewire…), milliseconds added to
	// the delay susynth takes that output to have, so the playhead meets
	// the sound on this machine.
	OutputDelay map[string]int `json:"output_delay_ms,omitempty"`
	// LowBuffer is the lowlatency output's buffer in milliseconds; 0 is
	// the default (audio.DefaultLowLatencyBuffer).
	LowBuffer int     `json:"low_latency_buffer_ms,omitempty"`
	BPM       float64 `json:"bpm"`
	Set       string  `json:"last_set"`

	// Language is the one the last set opened was in, which a new set is in
	// too; "" is the main one.
	Language   string `json:"language,omitempty"`
	AutoLoad   bool   `json:"auto_load_last_set"` // reopen the last set on start
	Hints      bool   `json:"show_key_hints"`     // no longer used: kept so older config files still read
	StartOnBar bool   `json:"start_on_bar"`       // older files: changes waited for the bar
	ChangeOn   string `json:"change_on"`          // a change to what plays is heard: bar | now
	FrameHz    int    `json:"frame_hz"`           // screen redraw rate: 15, 30 or 60
	// RollSteps moves the piano roll a whole cell at a time, not by eighths.
	RollSteps bool `json:"roll_steps"`

	Internal bool   `json:"internal_synth"` // play through the built-in synth
	Input    bool   `json:"audio_input"`    // live audio in, for sound_in and live_audio
	OSC      bool   `json:"osc_enabled"`    // send notes to SuperDirt
	OSCAddr  string `json:"osc_addr"`       // host:port
	OSCIn    bool   `json:"osc_in"`         // take OSC messages in: /glicol sets numbers in the code
	// OSCSets is where the OSC that sets send themselves may go: "" nowhere, "here" to
	// this computer, "address" to that and to OSCSetsTo, which is an address as a number.
	OSCSets    string `json:"osc_from_sets,omitempty"`
	OSCSetsTo  string `json:"osc_from_sets_to,omitempty"`
	PluginDirs string `json:"plugin_dirs"` // extra folders of CLAP plug-ins, as in a PATH
	OSCInPort  int    `json:"osc_in_port"` // the port they come in on
	// Cores is how many cores Glicol may play a set on: a set with more
	// chains than one core plays is shared among them. 0 is as many as the
	// computer has, up to four; 1 is one, as Glicol itself plays.
	Cores int `json:"cores,omitempty"`
	// AskState asks, when a set is opened that has no state file beside
	// it (song.state), whether to load one from elsewhere.
	AskState bool `json:"ask_for_state"`
	// Templates is the templates.Version whose sets the sets folder has
	// been given: they are added once, so one deleted stays deleted.
	Templates int `json:"templates,omitempty"`
	// Renewed is the templates.Renewal the sets folder has had: those of
	// the template sets that are still as an earlier release wrote them are
	// given today's text once.
	Renewed int `json:"templates_renewed,omitempty"`
	// FetchHosts are the sites sets may fetch samples from: a set written
	// for glicol.org can ask for one (addSampleFiles), and is asked about
	// the first time for each site.
	FetchHosts  []string `json:"fetch_hosts,omitempty"`
	MidiDev     string   `json:"midi_device"`    // raw MIDI device path, "" = off
	MidiClock   bool     `json:"midi_clock"`     // send clock/start/stop to the MIDI device
	Link        bool     `json:"link"`           // keep time with other Link programs on the network
	LinkStart   bool     `json:"link_start"`     // start and stop with them too
	LinkQuantum int      `json:"link_quantum"`   // beats in a bar shared with them (0: 4)
	LinkOffset  int      `json:"link_offset_ms"` // milliseconds susynth is moved against them
	MidiIn      string   `json:"midi_input"`     // "all" for every MIDI device, or one raw device's path; "" = off
	// MidiMap is what MIDI learn has tied: a controller's knob to a fader
	// or a plug-in's control.
	MidiMap    []MidiBinding `json:"midi_map,omitempty"`
	SamplesDir string        `json:"samples_dir"` // "" = <data dir>/samples
	// CodeOnly leaves the tool beside the code off the Play page: the
	// editor has the whole width (Alt+r 0; Alt+r 1-6 brings a tool back).
	CodeOnly bool `json:"play_code_only,omitempty"`
	// MouseOff leaves the mouse to the terminal, for its own select and
	// copy: susynth takes no clicks or wheel (Alt+O, Settings).
	MouseOff bool `json:"mouse_off,omitempty"`
	// ViewTerm opens viewer windows (Alt+v): a command with {cmd} where the
	// viewer goes, or {cmdline} for it as one shell line; "" finds one.
	ViewTerm string `json:"viewer_terminal"`

	// was is these settings as they were read or last saved: what differs
	// from it is what was changed here (Save).
	was *Config
	// fault is what was wrong with the file they were read from.
	fault *Fault
}

// Default returns first-run settings.
func Default() Config {
	return Config{Theme: "default-dark", Sink: "auto", BPM: 120, AutoLoad: true, Hints: true, FrameHz: 60, ChangeOn: "bar",
		Internal: true, OSCAddr: "127.0.0.1:57120", OSCInPort: 8000, MidiClock: true, AskState: true}
}

func file() string { return filepath.Join(paths.ConfigDir(), "config.json") }

// Load returns the saved config and whether this is the first launch. What
// was wrong with the file, if anything was, is its Fault.
func Load() (Config, bool) {
	c, err := read()
	errors.As(err, &c.fault)
	c.was = c.copied()
	return c, errors.Is(err, os.ErrNotExist)
}

// Fault is what is wrong with the settings file these were read from, nil
// where nothing is.
func (c Config) Fault() *Fault { return c.fault }

// read is the settings in the file, or the first run's where it has none
// that can be read. The error is os.ErrNotExist or a *Fault.
func read() (Config, error) {
	b, err := os.ReadFile(file())
	if errors.Is(err, os.ErrNotExist) {
		return Default(), os.ErrNotExist
	}
	if err != nil {
		return Default(), &Fault{Why: withoutPath(err)}
	}
	c, fault := parse(b)
	if fault != nil {
		return c, fault
	}
	return c, nil
}

// Save writes the settings. Another susynth may be open and have saved its
// own since these were read: what was not changed here stays as the file
// has it now, so that closing one does not undo what was set in the other.
//
// A file with a mistake in it is not written over before it is kept: kept
// is the name it has then (Keep), "" where the file had none.
func (c Config) Save() (kept string, err error) {
	if _, err := paths.Ensure(paths.ConfigDir()); err != nil {
		return "", err
	}
	defer dirlock.Brief(paths.ConfigDir())()
	there, err := read()
	readable := err == nil
	if fault := (*Fault)(nil); errors.As(err, &fault) {
		if kept, err = Keep(); err != nil {
			return "", err
		}
		readable = !fault.All()
		there = there.with(c, fault.Settings) // what the file does not say is as it is here
	}
	out := c
	if readable && c.was != nil {
		out = merged(*c.was, c, there)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	if err := safefile.Write(file(), b, 0o644); err != nil {
		return kept, err
	}
	if c.was != nil {
		*c.was = *c.copied()
	}
	return kept, nil
}

// MidiBinding ties a MIDI control (a knob or fader on a controller) to
// something it moves; see the ui package's MIDI learn for the targets.
type MidiBinding struct {
	Channel int    `json:"channel"` // 1 to 16
	Control int    `json:"control"` // the controller number, 0 to 127
	Target  string `json:"target"`
}

// TargetLine is what a MIDI learn target (master, track:CHAIN,
// plugin:NAME\x1fCONTROL) is after the control in a midi line: master,
// level CHAIN, or plugin "NAME" "CONTROL". "" for none of these.
func TargetLine(target string) string {
	switch kind, rest, _ := strings.Cut(target, ":"); kind {
	case "master":
		return "master"
	case "track":
		return "level " + rest
	case "plugin":
		name, control, _ := strings.Cut(rest, "\x1f")
		return fmt.Sprintf("plugin %q %q", name, control)
	}
	return ""
}
