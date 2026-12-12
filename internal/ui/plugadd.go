package ui

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// Enter on an installed plug-in adds it to the music: it asks which
// live_loop should play it, and writes it into that loop. An instrument
// gets use_plugin at the top of the loop (in place of one already there);
// an effect wraps what the loop plays in with_plugin_fx. Or it starts a
// loop of its own. The Play page then has the cursor on that loop, so ^E
// runs it.

const newLoopChoice = "a new loop of its own"

var usePluginRe = regexp.MustCompile(`^\s*use_plugin\b`)

// loopNames is the live_loops in the code, in order.
func (a *App) loopNames() []string {
	var out []string
	for i := range a.ed.lines {
		if m := loopRe.FindStringSubmatch(a.ed.Line(i)); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

// addToLoop asks which loop plays plug-in p, and writes it in.
func (a *App) addToLoop(p plugin.Info) {
	choices := []string{}
	for _, n := range a.loopNames() {
		choices = append(choices, ":"+n)
	}
	choices = append(choices, newLoopChoice)
	what := "plays it"
	if p.Kind == plugin.Effect {
		what = "goes through it"
	}
	got := newLoopChoice
	if a.ctx != nil && len(choices) > 1 {
		var ok bool
		got, ok = a.ctx.Choose("Which loop "+what+"?", choices, p.Name+": the loop's code gets it, and ^E on Play runs it")
		if !ok {
			return
		}
	}
	a.ed.Checkpoint("plugin")
	var loop string
	if got == newLoopChoice {
		loop = a.newPlugLoop(p)
	} else {
		loop = strings.TrimPrefix(got, ":")
		if !a.putInLoop(loop, p) {
			a.say("could not find the end of :"+loop+" in the code", true)
			return
		}
	}
	a.edited()
	a.gotoLoop(loop)
	a.say(fmt.Sprintf("%s is in :%s — ^E runs it", p.Name, loop), false)
	a.gotoPage(pagePlay)
}

// putInLoop writes plug-in p into the live_loop called loop.
func (a *App) putInLoop(loop string, p plugin.Info) bool {
	lines := a.ed.Lines()
	head := -1
	for i, l := range lines {
		if m := loopRe.FindStringSubmatch(l); m != nil && m[1] == loop {
			head = i
			break
		}
	}
	if head < 0 {
		return false
	}
	first, last, ok := a.ed.Block(head)
	if !ok || first != head || last <= head {
		return false
	}
	ind := lines[head][:len(lines[head])-len(strings.TrimLeft(lines[head], " \t"))] + "  "
	var out []string
	out = append(out, lines[:head+1]...)
	if p.Kind == plugin.Effect {
		out = append(out, fmt.Sprintf("%swith_plugin_fx %q do", ind, p.Name))
		for _, l := range lines[head+1 : last] {
			if strings.TrimSpace(l) == "" {
				out = append(out, l)
				continue
			}
			out = append(out, "  "+l)
		}
		out = append(out, ind+"end")
	} else {
		use := fmt.Sprintf("%suse_plugin %q", ind, p.Name)
		replaced := false
		var body []string
		for _, l := range lines[head+1 : last] {
			if !replaced && usePluginRe.MatchString(l) && strings.HasPrefix(l, ind) && !strings.HasPrefix(l, ind+" ") {
				body = append(body, use)
				replaced = true
				continue
			}
			body = append(body, l)
		}
		if !replaced {
			out = append(out, use)
		}
		out = append(out, body...)
	}
	out = append(out, lines[last:]...)
	a.ed.SetText(strings.Join(out, "\n"))
	return true
}

// newPlugLoop adds a live_loop of its own for plug-in p at the end of the
// set, and is its name.
func (a *App) newPlugLoop(p plugin.Info) string {
	base := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(p.Name), "_"), "_")
	if base == "" || base[0] >= '0' && base[0] <= '9' {
		base = "plug_" + base
	}
	name, taken := base, map[string]bool{}
	for _, n := range a.loopNames() {
		taken[n] = true
	}
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	body := fmt.Sprintf("live_loop :%s do\n  use_plugin %q\n  play :e3, sustain: 1\n  sleep 2\nend", name, p.Name)
	if p.Kind == plugin.Effect {
		body = fmt.Sprintf("live_loop :%s do\n  with_plugin_fx %q, mix: 0.5 do\n    sample :drum_snare_hard\n  end\n  sleep 1\nend", name, p.Name)
	}
	text := strings.TrimRight(a.ed.Text(), "\n")
	if strings.TrimSpace(text) != "" {
		text += "\n\n"
	}
	a.ed.SetText(text + body)
	return name
}
