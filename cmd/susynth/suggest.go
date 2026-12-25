package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/plughost"
)

// suggestion is a free plug-in (or a set of them) that plays in
// susynth, with the packages that install it. Tried is whether it
// was played with susynth before it was listed; the others are
// packaged and named here, and plugins check says how they do.
type suggestion struct {
	Name   string // as the Plug-ins page and a set name it
	Kind   string // instrument or effects
	About  string
	Pacman string // Arch's package ("" for none)
	Apt    string // Debian's and Ubuntu's ("" for none)
	Get    string // where it is had otherwise
	Tried  bool
	Match  string // what its plug-ins' names contain, lowered, to see it is installed
}

var suggestions = []suggestion{
	{"Surge XT", "instrument", "a big hybrid synth: pads, leads, basses, 3000 presets by name", "surge-xt-clap", "", "the .deb from github.com/surge-synthesizer/releases-xt", true, "surge xt"},
	{"Dexed", "instrument", "a Yamaha DX7 (FM): electric pianos, bells, basses; its 32 cartridge sounds are presets in its VST3 build: {//} keys plays vst3:Dexed preset LAURIE", "dexed-vst3 dexed-clap", "", "dexed-VERSION-lnx.zip from github.com/asb2m10/dexed/releases", true, "dexed"},
	{"Nekobi and Kars", "instrument", "a TB-303 bass and a plucked string, in the DISTRHO set", "dpf-plugins-clap", "dpf-plugins-clap", "", true, "nekobi"},
	{"Odin 2", "instrument", "a 24-voice synth with modulation and effects", "odin2-synthesizer-clap", "", "thewavewarden.com/odin2", false, "odin"},
	{"OB-Xf", "instrument", "an Oberheim OB-X style analog polysynth", "ob-xf-clap", "", "github.com/surge-synthesizer/OB-Xf (its .deb)", false, "ob-xf"},
	{"JC303", "instrument", "a TB-303 clone, an alternative to Nekobi", "jc303-clap", "", "github.com/midilab/jc303/releases", false, "jc303"},
	{"KR-106", "instrument", "a Roland Juno style polysynth", "ultramaster-kr106-clap", "", "", false, "kr-106"},
	{"Vaporizer2", "instrument", "a wavetable and sample workstation synth", "vaporizer2-clap", "", "", false, "vaporizer"},
	{"OT synths", "instrument", "Keys (a lo-fi piano), Chonk (a modelled electric bass), and the drum synths Cryptid, Simian, Urchin and Bboi", "ot-keys-clap ot-chonk-clap ot-cryptid-clap ot-simian-clap ot-urchin-clap ot-bboi-clap", "", "", false, "chonk"},
	{"Dragonfly reverbs", "effects", "hall, room, plate and early reflections reverbs; on a bus, set its Dry Level to 0", "dragonfly-reverb-clap", "dragonfly-reverb-clap", "", true, "dragonfly"},
	{"DISTRHO effects", "effects", "MVerb, Ping Pong Pan, Soul Force, MaBitcrush, Cycle Shifter, 3 Band EQ and more", "dpf-plugins-clap", "dpf-plugins-clap", "", true, "mverb"},
	{"LSP", "effects", "compressors, limiters, delays, filters, EQs; most change nothing until a control is set", "lsp-plugins-clap", "lsp-plugins-clap", "", true, "sidechain compressor"},
	{"Zam", "effects", "ZamTube, ZamDelay, ZamComp and more; ZamEQ2 is broken and ZamVerb and ZamHeadX2 do nothing at 48 kHz", "zam-plugins-clap", "zam-plugins", "", true, "zamtube"},
	{"SG-323", "effects", "a Stargate 323 digital reverb", "sg-323-clap", "", "", false, "sg-323"},
	{"Room Reverb", "effects", "an algorithmic room reverb", "elephantdsp-roomreverb-clap", "", "", false, "elephantdsp"},
}

// osFamily is "arch", "debian" or "" from /etc/os-release.
func osFamily() string {
	b, _ := os.ReadFile("/etc/os-release")
	s := strings.ToLower(string(b))
	switch {
	case strings.Contains(s, "id=arch") || strings.Contains(s, "id_like=arch") || strings.Contains(s, "manjaro") || strings.Contains(s, "endeavouros"):
		return "arch"
	case strings.Contains(s, "id=debian") || strings.Contains(s, "id=ubuntu") || strings.Contains(s, "debian"):
		return "debian"
	}
	return ""
}

// suggestPlugins lists free plug-ins that play in susynth, which of
// them are installed, and the command that installs the rest. It installs
// nothing itself.
func suggestPlugins() int {
	var found []string
	if s, err := plughost.Open(plughost.SessionConfig{Rate: engine.SampleRate, MaxFrames: 4096, Wait: true, Log: func(string, bool) {}}); err == nil {
		infos, _ := s.Scan()
		for _, i := range infos {
			found = append(found, strings.ToLower(i.Name))
		}
		s.Close()
	}
	has := func(match string) bool {
		for _, f := range found {
			if strings.Contains(f, match) {
				return true
			}
		}
		return false
	}
	fam := osFamily()
	var missing []string
	for _, kind := range []string{"instrument", "effects"} {
		if kind == "instrument" {
			fmt.Fprintln(stdout, "Free instruments that play in susynth:")
		} else {
			fmt.Fprintln(stdout, "\nFree effects:")
		}
		for _, sg := range suggestions {
			if sg.Kind != kind {
				continue
			}
			mark := " "
			if has(sg.Match) {
				mark = "✓"
			}
			tried := "tried with susynth"
			if !sg.Tried {
				tried = "not yet tried here: plugins check says how it does"
			}
			fmt.Fprintf(stdout, "%s %-24s %s (%s)\n", mark, sg.Name, inWords(sg.About), tried)
			var where []string
			if sg.Pacman != "" {
				where = append(where, "Arch: "+sg.Pacman)
			}
			if sg.Apt != "" {
				where = append(where, "Debian/Ubuntu: "+sg.Apt)
			}
			if sg.Get != "" {
				where = append(where, "or "+sg.Get)
			}
			fmt.Fprintf(stdout, "  %-24s %s\n", "", strings.Join(where, " · "))
			if mark == " " {
				switch {
				case fam == "arch" && sg.Pacman != "":
					missing = append(missing, strings.Fields(sg.Pacman)...)
				case fam == "debian" && sg.Apt != "":
					missing = append(missing, sg.Apt)
				}
			}
		}
	}
	fmt.Fprintln(stdout, inWords("\n✓ is installed. Each name is a copy of its own: two {parts} can play Surge XT and Surge XT#2."))
	if len(missing) > 0 {
		cmd := "sudo pacman -S --needed "
		if fam == "debian" {
			cmd = "sudo apt install "
		}
		fmt.Fprintf(stdout, "\nTo install the rest that this system packages:\n  %s%s\n", cmd, strings.Join(dedupe(missing), " "))
	}
	fmt.Fprintln(stdout, "Then susynth plugins check tries each one.")
	return 0
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
