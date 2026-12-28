package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/export"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// maxExportSeconds is the longest sound exported at once: an hour.
const maxExportSeconds = 3600

// askExport (Alt+X) asks what file to write the song's sound to; its
// ending is its format.
func (a *App) askExport() {
	name := a.setName
	if name == "" {
		name = "set-" + time.Now().Format("20060102-150405")
	}
	a.startPrompt("sound", "export the sound as (.flac, .mp3 or .wav): ", shortPath(filepath.Join(paths.RecordingsDir(), name+export.Formats[0])))
}

// exportSeconds is how long the song in the editor is, to offer: a song
// of sections that does not go round is as long as its sections, and a
// little more for what rings on; anything else is half a minute.
func (a *App) exportSeconds() int {
	code, _, _ := live.WithJS(a.tongue().run, a.ed.Text()) // it may write the sections, or say the tempo
	set := a.songOf(code)
	if len(set.Song.Sections) == 0 || set.Song.Repeat {
		return 30
	}
	bpm := set.Tempo
	if bpm == 0 {
		if bpm = a.eng.BPM(); a.seq != nil {
			bpm = a.seq.Base()
		}
	}
	return max(1, min(maxExportSeconds, int(math.Ceil(set.Song.Seconds(bpm)))+4))
}

// exportTo takes the file typed for the sound, and asks how long.
func (a *App) exportTo(typed string) {
	file, err := filepath.Abs(paths.Expand(typed))
	if err == nil {
		if st, serr := os.Stat(file); serr == nil && st.IsDir() {
			err = fmt.Errorf("%s is a folder: name a file in it, ending .flac, .mp3 or .wav", shortPath(file))
		}
	}
	if err == nil {
		_, err = export.FormatOf(file)
	}
	if err == nil && strings.EqualFold(filepath.Ext(file), ".mp3") {
		if _, _, ok := export.MP3Tool(); !ok {
			err = export.ErrNoMP3
		}
	}
	if err != nil {
		a.say("export: "+withoutPath(err), true)
		return
	}
	a.exportFile = file
	a.startPrompt("soundsecs", fmt.Sprintf("seconds of sound to export (1-%d): ", maxExportSeconds), strconv.Itoa(a.exportSeconds()))
}

// exportSound renders the song in the editor to a.exportFile, in the
// format its ending asks for, as it would play from its first bar: the
// mix as it is now, and the plug-ins with the sounds they have now. It
// plays silently in a second Glicol, while the music goes on.
func (a *App) exportSound(typed string) {
	seconds, err := strconv.Atoi(strings.TrimSpace(typed))
	if err != nil || seconds < 1 || seconds > maxExportSeconds {
		a.say(fmt.Sprintf("seconds must be a number from 1 to %d", maxExportSeconds), true)
		return
	}
	file := a.exportFile
	if file == "" {
		return
	}
	if a.unplayed() {
		return
	}
	code := a.ed.Text()
	in := a.tongue()
	if ns := a.checked(in, code); len(ns) > 0 {
		a.errs = nil
		for _, n := range ns {
			a.errs = append(a.errs, codeErr{Line: n.Line - 1, Text: n.Text})
		}
		a.say(a.w("cannot export: {Lang} refuses the code (see the line marked)"), true)
		return
	}
	base := a.seq.Base()      // the tempo it is heard at, where it names none
	state := a.stateNow(file) // the mix and the plug-ins' sounds, as they are now
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(file)), ".")
	a.say(fmt.Sprintf("exporting %d seconds of sound as %s…", seconds, strings.ToUpper(format)), false)
	ctx, done := a.exports.begin()
	go func() {
		defer done()
		msg, isErr := func() (string, bool) {
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				return "export failed: " + err.Error(), true
			}
			e := engine.New()
			state.Mix.Apply(e)
			e.SetSnapshots(state.Snapshots) // for the set's // move … snapshot lines
			var warned []string
			if a.songOf(code).UsesPlugins() {
				done, err := export.Plugins(e, in.run.Reader(), state.Plugins, a.w, func(text string) { warned = append(warned, text) })
				if err != nil {
					warned = append(warned, a.w("plug-ins cannot run for an export here, so {Lang}'s own sound plays for them: ")+err.Error())
				}
				defer done()
			}
			var target *export.Target // the loudness the set asks to be exported at
			if m := a.songOf(code).Master; m != nil {
				target = &export.Target{LUFS: m.LUFS, PeakDB: m.Peak}
			}
			var ns []live.Note
			var tags export.Tags // what the set says it is
			tags.Title, tags.Artist, tags.Album = a.songOf(code).Tags()
			rep, err := export.WriteTagged(ctx, file, target, tags, func(write func([]float32) error) error {
				var rerr error
				ns, rerr = live.RenderAt(in.run, e, paths.CacheDir(), base, code, float64(seconds), write)
				if rerr == nil && slices.ContainsFunc(ns, func(n live.Note) bool { return n.Kind == "err" || n.Kind == "ask" }) {
					rerr = errors.New("the set does not play") // nothing is written, and a file already there stays
				}
				return rerr
			})
			stopped := ""
			for _, n := range ns {
				switch n.Kind {
				case "err":
					stopped = n.Text
				case "ask":
					stopped = "the set asks to fetch a sample: run it once (Alt+Enter) and answer, then export"
				}
			}
			switch {
			case stopped == "" && err != nil:
				return "export failed: " + err.Error(), true
			case stopped != "":
				return "export stopped: " + stopped, true
			}
			msg := fmt.Sprintf("sound → %s (%s, %ds, %.0f bpm", shortPath(file), strings.ToUpper(format), seconds, e.BPM())
			if st, err := os.Stat(file); err == nil {
				msg += ", " + size(st.Size())
			}
			msg += ") · " + rep.String()
			if target == nil {
				msg += a.w(" · {//} master -14 lufs in the set masters it to a loudness")
			}
			if len(warned) > 0 {
				msg += " · " + warned[0]
			}
			without := absentFrom(ns)
			return msg + without, without != "" || len(warned) > 0 || (rep.Mastered && !rep.Reached)
		}()
		a.later(msg, isErr)
	}()
}

// exports are the exports of sound that are being written. One that is
// still written when susynth closes is stopped, and waited for: stopped, it
// takes away what it has written, and ended without that it would leave a
// hidden file as large as the sound beside the one it was to write.
type exports struct {
	mu   sync.Mutex
	ctx  context.Context
	stop context.CancelFunc
	busy int
}

// begin is called when an export begins: ctx is done when it is to stop,
// and done is called when it has ended. One begun after end is stopped
// from the first.
func (x *exports) begin() (ctx context.Context, done func()) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.ctx == nil {
		x.ctx, x.stop = context.WithCancel(context.Background())
	}
	x.busy++
	return x.ctx, func() {
		x.mu.Lock()
		x.busy--
		x.mu.Unlock()
	}
}

// writing says whether an export is being written.
func (x *exports) writing() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.busy > 0
}

// end stops the exports that are being written, and waits until they have
// cleared up: a moment, and no longer than most.
func (x *exports) end(most time.Duration) {
	x.mu.Lock()
	stop := x.stop
	x.mu.Unlock()
	if stop == nil {
		return
	}
	stop()
	for until := time.Now().Add(most); x.writing() && time.Now().Before(until); {
		time.Sleep(5 * time.Millisecond)
	}
}
