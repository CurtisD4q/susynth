package ui

import (
	"context"
	"errors"
	"time"

	"github.com/CurtisD4q/susynth/internal/audio"
)

// A sound server (PulseAudio, PipeWire) can stop under the music: it is
// restarted by an update, or crashes. The music goes on with no sound, which is
// said, and is heard again by itself once the server is back.

// rejoinEvery is how often the server is looked for, and rejoinSound opens the
// output that was lost (variables for the tests).
var (
	rejoinEvery = time.Second
	rejoinSound = audio.Rejoin
)

// pollAudio sees to an output that has stopped by itself.
func (a *App) pollAudio() {
	select {
	case err := <-a.audioFail:
		if errors.Is(err, audio.ErrServerGone) && a.sink != nil {
			a.soundServerGone()
			break
		}
		a.say("audio output stopped ("+err.Error()+") — switched to silent; Alt+a picks another", true)
		a.startAudio("none")
	default:
	}
}

// soundServerGone plays on silently, and waits for the server beside the
// playing. Choosing another output meanwhile ends the wait (stopAudio).
func (a *App) soundServerGone() {
	name := a.sink.Name()
	a.startAudio("none")
	a.say("the sound server has stopped, so nothing is heard: susynth plays on, and joins it again when it is back (Alt+a picks another output)", true)
	ctx, cancel := context.WithCancel(context.Background())
	a.rejoin = cancel
	every, open := rejoinEvery, rejoinSound
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(every):
			}
			s, err := open(name)
			if err != nil {
				continue
			}
			select {
			case a.uiDo <- func() { a.soundServerBack(ctx, s) }:
			case <-ctx.Done():
				s.Close()
			}
			return
		}
	}()
}

// soundServerBack plays into s, the output opened again, unless another was chosen
// since (ctx is done).
func (a *App) soundServerBack(ctx context.Context, s audio.Sink) {
	if ctx.Err() != nil {
		s.Close()
		return
	}
	a.stopAudio()
	a.runAudio(s)
	if a.feed != nil { // the input came from the same server
		a.eng.SetInput(nil)
		a.feed.Close()
		a.feed = nil
		a.applyInput()
	}
	a.say("the sound server is back, and so is the sound: "+s.Name(), false)
}
