package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// A recording is written beside the sound (engine.EndRecording): one that is stopped may be on its way to a
// slow disk for a while, and is said to be saved once it is.

// savedAtOnce is how long the screen waits for a recording that was stopped to be on the disk, which
// is far longer than one that is not held up takes.
const savedAtOnce = 150 * time.Millisecond

// noAnswer is how long a disk may do nothing until it is said, or, as susynth ends, waited for no longer.
const noAnswer = 5 * time.Second

// savingRecording is a recording that was stopped and is not on the disk yet.
type savingRecording struct {
	d     *engine.Ending
	file  string
	left  time.Duration // how much was not written when it was last looked at,
	since time.Time     // and since when that is so
	told  bool          // that the disk does not answer
}

func (a *App) toggleRecord() {
	if a.eng.Snapshot().Recording {
		if d := a.eng.EndRecording(); d != nil {
			x := &savingRecording{d: d, file: a.recFile, left: -1}
			if d.Within(savedAtOnce) {
				a.recordingSaved(x)
				return
			}
			a.saving = append(a.saving, x)
			a.say("the disk is slow: "+filepath.Base(x.file)+" is still being written, and it is said when it is saved", false)
		}
		return
	}
	if _, err := paths.Ensure(paths.RecordingsDir()); err != nil {
		a.say("cannot make the recordings folder: "+withoutPath(err), true)
		return
	}
	file, err := a.eng.StartNewRecording(filepath.Join(paths.RecordingsDir(), "set-"+time.Now().Format("20060102-150405")+".wav"))
	if err != nil {
		a.say("cannot record: "+withoutPath(err), true)
		return
	}
	a.recFile = file
	a.say("recording → "+shortPath(a.recFile), false)
}

// recordingSaved says of a recording that is done how it went.
func (a *App) recordingSaved(x *savingRecording) {
	a.sayGaps(x.d.Gaps())
	d, err := x.d.Result()
	if err != nil {
		a.say(recordingStopped(x.file, err), true)
		return
	}
	a.say(fmt.Sprintf("saved %s (%.0fs)", shortPath(x.file), d.Seconds()), false)
}

// sayGaps says each stretch that a recording is silent for.
func (a *App) sayGaps(gaps []engine.Gap) {
	for _, g := range gaps {
		a.say(gapSays(g), true)
	}
}

func gapSays(g engine.Gap) string {
	at := int(g.Place().Seconds())
	return fmt.Sprintf("the disk was too slow: the recording is silent for %.1f s from %d:%02d", g.Long().Seconds(), at/60, at%60)
}

// pollRecording says what has become of the recordings since it was last asked.
func (a *App) pollRecording() {
	if err := a.eng.RecordingFailed(); err != nil {
		a.say(recordingStopped(a.recFile, err), true)
	}
	a.sayGaps(a.eng.RecordingGaps())
	still := a.saving[:0]
	for _, x := range a.saving {
		if x.d.Within(0) {
			a.recordingSaved(x)
			continue
		}
		if left := x.d.Left(); left != x.left {
			x.left, x.since = left, time.Now()
		} else if !x.told && time.Since(x.since) > noAnswer {
			x.told = true
			a.say(filepath.Base(x.file)+" is not saved yet: the disk does not answer", true)
		}
		still = append(still, x)
	}
	clear(a.saving[len(still):])
	a.saving = still
}

// finishRecordings waits until these recordings are on the disk (nil: none), as susynth ends, and says to out what the
// screen, which is gone, cannot: that it takes long, and what could not be kept.
func finishRecordings(all []*engine.Ending, out io.Writer) {
	for i, d := range all {
		if d == nil || slices.Contains(all[:i], d) {
			continue
		}
		if !d.Within(time.Second) {
			fmt.Fprintln(out, "susynth: a recording is still being written, as the disk is slow…")
			if !d.Wait(noAnswer) {
				fmt.Fprintf(out, "susynth: the disk does not answer: the last %.0f s of a recording are not in its file\n", d.Left().Seconds())
				continue
			}
		}
		for _, g := range d.Gaps() {
			fmt.Fprintln(out, "susynth: "+gapSays(g))
		}
		if _, err := d.Result(); err != nil {
			fmt.Fprintln(out, "susynth: a recording was not kept whole: "+withoutPath(err))
		}
	}
}

// recordingStopped says why a recording ended before it was asked to, and
// the name of the file with what it kept, if it kept any: short enough to
// show whole on an 80-column message row. The Recordings page lists the file.
func recordingStopped(file string, err error) string {
	why := "recording stopped: " + withoutPath(err)
	if _, gone := os.Stat(file); gone != nil {
		return why + "; nothing was recorded"
	}
	return why + "; kept in " + filepath.Base(file)
}
