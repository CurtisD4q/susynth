package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// grooveNum writes a number as a set has it: 58, 66.7.
func grooveNum(v float64) string { return strconv.FormatFloat(v, 'g', 4, 64) }

// askGroove (Alt+q) asks for the set's swing and humanise.
func (a *App) askGroove() {
	g := a.song().Grooves.Of("")
	now := grooveNum(g.Swing)
	if g.Unit == 16 {
		now += "/16"
	}
	now += " " + grooveNum(g.Human)
	if g.HumanLevel > 0 {
		now += " " + grooveNum(g.HumanLevel)
	}
	a.startPrompt("groove", a.w("swing 50-75 (58/16 for sixteenths), then humanise in ms, then % quieter · a {part}'s name first for one {part}: "), now)
}

// writeGroove writes the swing and humanise typed into the set, as its
// // swing and // humanise comments: "58 8", "62/16", "hat 66 0", and
// "50 0" for none, which takes the comments out.
func (a *App) writeGroove(typed string) {
	f := strings.Fields(typed)
	r := a.rewriting()
	set := r.Before()
	chain := ""
	if len(f) > 0 {
		if _, ok := set.Part(f[0]); ok {
			chain, f = f[0], f[1:]
		}
	}
	if len(f) < 1 || len(f) > 3 {
		a.say(a.w("swing, then humanise: 58 8 (and 58/16 for sixteenths, hat 62 0 for one {part}, 50 0 for none)"), true)
		return
	}
	sw, unit, _ := strings.Cut(f[0], "/")
	swing, err := songmodel.Number(sw)
	if err != nil || swing < songmodel.MinSwing || swing > songmodel.MaxSwing || (unit != "" && unit != "8" && unit != "16") {
		a.say(fmt.Sprintf("swing is from %d (straight) to %d, as 58, or 58/16 for sixteenths", songmodel.MinSwing, songmodel.MaxSwing), true)
		return
	}
	human, level := 0.0, 0.0
	if len(f) > 1 {
		if human, err = songmodel.Number(f[1]); err != nil || human < 0 || human > songmodel.MaxHumanise {
			a.say(fmt.Sprintf("humanise is from 0 to %d ms", songmodel.MaxHumanise), true)
			return
		}
	}
	if len(f) > 2 {
		if level, err = songmodel.Number(f[2]); err != nil || level < 0 || level > songmodel.MaxHumaniseLevel {
			a.say(fmt.Sprintf("a humanised note is up to 0 to %d%% quieter", songmodel.MaxHumaniseLevel), true)
			return
		}
	}
	of := ""
	if chain != "" {
		of = chain + " "
	}
	// a chain says 50 to be straight in a set that swings; the set says nothing
	swingText, humanText := "", ""
	if swing > songmodel.MinSwing || chain != "" {
		swingText = of + "swing " + grooveNum(swing)
		if unit == "16" {
			swingText += " 16"
		}
	}
	if human > 0 || level > 0 || (chain != "" && len(f) > 1) {
		humanText = of + "humanise " + grooveNum(human)
		if level > 0 {
			humanText += " level " + grooveNum(level)
		}
	}
	r.Comment(songmodel.KindSwing, chain, swingText)
	if len(f) > 1 || chain == "" {
		r.Comment(songmodel.KindHumanise, chain, humanText)
	}
	a.rewrite("", r)
	what := "the set"
	if chain != "" {
		what = chain
	}
	msg := what + ": straight, as written"
	if swingText != "" || humanText != "" {
		msg = what + ": " + strings.TrimSpace(strings.TrimPrefix(swingText, of)+" · "+strings.TrimPrefix(humanText, of))
		msg = strings.Trim(msg, " ·")
	}
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		msg += " · " + a.heardWhen()
	}
	a.say(msg, false)
}

// askNote (Alt+d) asks how hard the note under the cursor is played, and
// how long it is held.
func (a *App) askNote() {
	notes, has := a.noteWriter()
	if !has {
		a.cannot("find the note under the cursor")
		return
	}
	set := a.songOf(strings.Join(a.ed.Lines(), "\n"))
	chains, i, note, ok := notes.NoteAt(set.Text(), a.ed.row+1, a.ed.col)
	switch {
	case !ok:
		a.say(a.w("put the cursor on [[a note of a {notes}||a note]] to say how hard it is played and how long it is held"), true)
		return
	case len(chains) > 1:
		a.say("that note is played by "+strings.Join(chains, " and ")+a.w(": say each one's levels in a comment, {//} ")+chains[0]+" vel 127 80", true)
		return
	}
	level, length := "-", "-"
	if v := set.Vels[chains[0]]; len(v) > 0 && v[i%len(v)] > 0 {
		level = strconv.Itoa(int(math.Round(v[i%len(v)] * songmodel.MaxVel)))
	}
	if l := set.Lens[chains[0]]; len(l) > 0 && l[i%len(l)] > 0 {
		length = grooveNum(l[i%len(l)])
	}
	a.noteChain, a.noteIndex = chains[0], i
	a.startPrompt("note", fmt.Sprintf("%s, note %d of %s: its level (1-127) and its length in beats (- for as it is): ", note, i+1, chains[0]), level+" "+length)
}

// writeNote writes the level and length typed for the note Alt+d was
// pressed on into the chain's // vel and // len comments: one number for
// each of the chain's notes, the others as they were.
func (a *App) writeNote(typed string) {
	f := strings.Fields(typed)
	chain, i := a.noteChain, a.noteIndex
	r := a.rewriting()
	set := r.Before()
	n := 0
	if notes, ok := a.noteWriter(); ok {
		n = notes.NoteCount(set.Text(), chain)
	}
	if chain == "" || i >= n {
		a.say("the note is no longer there", true)
		return
	}
	if len(f) < 1 || len(f) > 2 {
		a.say("a level, then a length: 90 0.5 (or 90 alone, or - 0.5 for the length alone)", true)
		return
	}
	pattern := func(have []float64, word string, lo, hi float64, scale float64, what string) (string, bool) {
		v := 0.0
		if word != "-" {
			var err error
			if v, err = songmodel.Number(word); err != nil || v < lo || v > hi {
				a.say(what, true)
				return "", false
			}
		}
		all := make([]float64, n)
		for k := range all {
			if len(have) > 0 {
				all[k] = have[k%len(have)] * scale
			}
		}
		all[i] = v
		words, any := make([]string, n), false
		for k, x := range all {
			words[k] = "-"
			if x > 0 {
				words[k], any = grooveNum(math.Round(x*1000)/1000), true
			}
		}
		if !any {
			return "", true // nothing is said of any note: the comment goes
		}
		return strings.Join(words, " "), true
	}
	vel, ok := pattern(set.Vels[chain], f[0], 1, songmodel.MaxVel, songmodel.MaxVel, fmt.Sprintf("a level is from 1 to %d, or - for as it is", songmodel.MaxVel))
	if !ok {
		return
	}
	if vel != "" {
		vel = chain + " vel " + vel
	}
	r.Comment(songmodel.KindVel, chain, vel)
	if len(f) == 2 {
		length, ok := pattern(set.Lens[chain], f[1], songmodel.MinLen, songmodel.MaxLen, 1, fmt.Sprintf("a length is from 1/64 of a beat to %d beats, or - for as it is", songmodel.MaxLen))
		if !ok {
			return
		}
		if length != "" {
			length = chain + " len " + length
		}
		r.Comment(songmodel.KindLen, chain, length)
	}
	a.rewrite("", r)
	msg := fmt.Sprintf("note %d of %s: level %s", i+1, chain, f[0])
	if len(f) == 2 {
		msg += ", length " + f[1]
	}
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		msg += " · " + a.heardWhen()
	}
	a.say(msg, false)
}
