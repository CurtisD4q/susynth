package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/plugin"
)

// shortPlugins is what is installed in as few words as say it: names,
// those that have match in what is known of them.
func shortPlugins(found []plugin.Info, match string) string {
	var play, change []string
	for _, i := range found {
		if match != "" && !strings.Contains(strings.ToLower(i.Name+" "+i.Vendor+" "+strings.Join(i.Features, " ")), match) {
			continue
		}
		to := &play
		if i.Kind == plugin.Effect {
			to = &change
		}
		if !slices.Contains(*to, i.Name) { // one is often there as CLAP and as VST3
			*to = append(*to, i.Name)
		}
	}
	if len(play)+len(change) == 0 {
		return "none\n"
	}
	play, change = kinds(play), kinds(change)
	return fmt.Sprintf("instruments (%d): %s\neffects (%d): %s\n", len(play), strings.Join(play, ", "), len(change), strings.Join(change, ", "))
}

// sides are what one plug-in made for different sides ends in.
var sides = regexp.MustCompile(` (Mono|Stereo|LeftRight|MidSide|DirectOut)$`)

// kinds has plug-ins that are one for different sides said once.
func kinds(names []string) []string {
	var out []string
	of := map[string][]string{}
	for _, n := range names {
		base := sides.ReplaceAllString(n, "")
		if base == n {
			out = append(out, n)
			continue
		}
		if of[base] == nil {
			out = append(out, base)
		}
		of[base] = append(of[base], strings.TrimSpace(strings.TrimPrefix(n, base)))
	}
	for i, n := range out {
		if w := of[n]; len(w) == 1 {
			out[i] = n + " " + w[0]
		} else if len(w) > 1 {
			out[i] = n + " (" + strings.Join(w, "/") + ")"
		}
	}
	return out
}

// mostShown is how many controls or presets are said at once.
const mostShown = 40

// shortPlugin is one plug-in's presets and controls, by name.
func shortPlugin(i plugin.Info, ps []plugin.Param, presets []plugin.Preset, match string) string {
	var b strings.Builder
	how := inWords("{//} NAME plays ") + i.Name
	if i.Kind == plugin.Effect {
		how = inWords("{//} NAME through ") + i.Name
	}
	fmt.Fprintf(&b, "%s, %s: %s\n", i.Name, i.Kind, how)
	list := func(what string, all []string) {
		n := len(all)
		if match != "" {
			all = slices.DeleteFunc(all, func(s string) bool { return !strings.Contains(strings.ToLower(s), match) })
		}
		fmt.Fprintf(&b, "%s (%d", what, n)
		if match != "" {
			fmt.Fprintf(&b, ", %d with %q", len(all), match)
		}
		fmt.Fprintf(&b, "): %s", strings.Join(all[:min(len(all), mostShown)], "; "))
		if len(all) > mostShown {
			fmt.Fprintf(&b, "; and %d more: match finds one", len(all)-mostShown)
		}
		b.WriteString("\n")
	}
	var names []string
	for _, p := range presets {
		names = append(names, p.Name)
	}
	list("presets", names)
	names = nil
	for _, p := range ps {
		names = append(names, fmt.Sprintf("%s %.4g to %.4g (%.4g)", p.Name, p.Min, p.Max, p.Default))
	}
	list("controls, from, to and as it comes", names)
	return b.String()
}
