package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// The tools menu (Alt+T) is what was only a command in a shell, from
// inside the editor: a MIDI file made into a set, a song split into
// stems, the set written for glicol.org, and its levels balanced. Each
// runs the same command the shell does, beside the music, and says what
// it made. It also lists the panels, for whoever forgets their keys.

// selfCommand is the program itself, for a tool to run; a test gives
// its own.
var selfCommand = os.Executable

// chooseTool is Alt+T.
func (a *App) chooseTool() {
	typed := func() {
		a.say(a.w("tools: Alt+C {part} · Alt+N song · Alt+E samples · Alt+A arrangement · Alt+W automation · Alt+X export · Alt+P pack"), false)
	}
	a.openPick("Tools", "↑↓ and Enter · Esc cancels", []keyChoice{
		{label: "Make a set from a MIDI file…", do: a.askImport},
		{label: "Split a song into drums, bass, vocals and the rest…", do: a.askStems},
		{label: "Write this set for glicol.org", do: a.writeWeb},
		{label: a.w("Balance the {parts}' levels"), do: a.balanceSet},
		{label: "Export the sound (FLAC, MP3, WAV)   Alt+X", bare: true, do: a.askExport},
		{label: "Pack the song into one file         Alt+P", bare: true, do: a.askPack},
		{label: a.w("The {part} panel                     Alt+C"), bare: true, do: a.showChain},
		{label: "The song panel                      Alt+N", bare: true, do: a.showSong},
		{label: "The sample panel                    Alt+E", bare: true, do: a.showSamples},
		{label: "The arrangement                     Alt+A", bare: true, do: a.showArrange},
	}, typed)
}

// runTool runs the program itself with args, beside the music, and says
// how it went: said(out) on success, else the last line of what it wrote.
func (a *App) runTool(what string, args []string, said func(out string) string) {
	self, err := selfCommand()
	if err != nil {
		a.say(what+": the program cannot find itself to run: "+err.Error(), true)
		return
	}
	a.say(what+"…", false)
	go func() {
		out, err := exec.Command(self, args...).CombinedOutput()
		text := strings.TrimSpace(string(out))
		if err != nil {
			last := text
			if i := strings.LastIndexAny(text, "\r\n"); i >= 0 {
				last = strings.TrimSpace(text[i+1:])
			}
			if last == "" {
				last = err.Error()
			}
			a.later(what+" failed: "+last, true)
			return
		}
		a.later(said(text), false)
	}()
}

func (a *App) askImport() {
	a.cp.ask = func(typed string) {
		in, err := filepath.Abs(paths.Expand(strings.TrimSpace(typed)))
		if err != nil {
			a.say(err.Error(), true)
			return
		}
		dir, err := paths.Ensure(paths.SetsDir())
		if err != nil {
			a.say(err.Error(), true)
			return
		}
		name := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		out := filepath.Join(dir, name+chosen.Ending)
		a.runTool("making a set of "+filepath.Base(in), []string{"import", "-o", out, in}, func(string) string {
			return "the set " + name + " is in your sets folder: ^O " + name + " opens it"
		})
	}
	a.startPrompt("chainpanel", "the MIDI file to make a set of (.mid): ", "")
}

func (a *App) askStems() {
	a.cp.ask = func(typed string) {
		in, err := filepath.Abs(paths.Expand(strings.TrimSpace(typed)))
		if err != nil {
			a.say(err.Error(), true)
			return
		}
		a.runTool("splitting "+filepath.Base(in)+" (a minute or two)", []string{"stems", in}, func(out string) string {
			a.reloadLater.Store(true)
			var names []string
			for _, l := range strings.Split(out, "\n") {
				if n, ok := strings.CutPrefix(strings.TrimSpace(l), `sp \`); ok {
					names = append(names, `\`+n)
				}
			}
			return "split: " + strings.Join(names, " ") + " are in your samples folder"
		})
	}
	a.startPrompt("chainpanel", "the song to split (.wav .mp3 .flac .ogg): ", "")
}

// writeWeb writes the set as glicol.org plays it, beside the recordings.
func (a *App) writeWeb() {
	site, ok := lang.As[lang.SiteWriter](a.language())
	if !ok {
		a.cannot("write a set for a site of its own")
		return
	}
	text, notes := site.ForSite(a.ed.Text())
	dir, err := paths.Ensure(paths.RecordingsDir())
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	name := a.setName
	if name == "" {
		name = "untitled"
	}
	file := filepath.Join(dir, name+".web"+a.ending())
	if err := safefile.WriteString(file, text, 0o644); err != nil {
		a.say("not written: "+withoutPath(err), true)
		return
	}
	said := "written for glicol.org: " + shortPath(file)
	if n := len(notes); n > 0 {
		said += fmt.Sprintf(" · %d things are heard only here (line %d: %s)", n, notes[0].Line, notes[0].Text)
	}
	a.say(said, false)
}

// balanceSet sets each chain's level for its job, in the set's file: the
// change is taken in from the disk, as a script's is.
func (a *App) balanceSet() {
	if a.setFile == "" || a.dirty {
		a.say("save the set first (^S): its levels are balanced in its file, and taken in from there", true)
		return
	}
	a.runTool("balancing "+a.setName, []string{"balance", "-w", a.setFile}, func(string) string {
		return a.setName + " is balanced: its new levels are taken in (^Z takes them back)"
	})
}
