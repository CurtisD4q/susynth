package ui

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/audio"
)

// serverSink is an output through a server that goes when gone is set.
type serverSink struct {
	gone, closed atomic.Bool
	wrote        atomic.Int32
}

func (s *serverSink) Name() string           { return "pulseaudio" }
func (s *serverSink) Latency() time.Duration { return 0 }
func (s *serverSink) Close() error           { s.closed.Store(true); return nil }
func (s *serverSink) Write([]float32) error {
	if s.gone.Load() {
		return fmt.Errorf("%w (EOF)", audio.ErrServerGone)
	}
	s.wrote.Add(1)
	time.Sleep(time.Millisecond)
	return nil
}

// A sound server that stops is said to have, and is joined again by itself when
// it is back; not where another output was chosen meanwhile.
func TestTheSoundServerComesBack(t *testing.T) {
	every, open := rejoinEvery, rejoinSound
	t.Cleanup(func() { rejoinEvery, rejoinSound = every, open })
	rejoinEvery = 5 * time.Millisecond
	until := func(a *App, what string, is func() bool) {
		t.Helper()
		for range 1000 {
			a.pollAudio()
			a.pollDo()
			if is() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%s: %q", what, lastSaid(a))
	}
	for _, chosen := range []bool{false, true} {
		var there atomic.Bool
		var tries atomic.Int32
		back := &serverSink{}
		rejoinSound = func(name string) (audio.Sink, error) {
			tries.Add(1)
			if name != "pulseaudio" || !there.Load() {
				return nil, errors.New("connection refused")
			}
			return back, nil
		}
		a := stateApp(t)
		a.audioFail, a.uiDo = make(chan error, 1), make(chan func(), 4)
		first := &serverSink{}
		a.runAudio(first)
		until(a, "it does not play", func() bool { return first.wrote.Load() > 3 })
		first.gone.Store(true)
		until(a, "nothing is said", func() bool { return a.statusErr && strings.Contains(a.status, "the sound server has stopped") })
		if a.sink == nil || a.sink.Name() == "pulseaudio" || !first.closed.Load() {
			t.Error("the output that is gone is still played into")
		}
		until(a, "it is not looked for", func() bool { return tries.Load() > 2 })
		if chosen {
			a.startAudio("none")
			there.Store(true)
			time.Sleep(50 * time.Millisecond)
			a.pollDo()
			if a.sink == audio.Sink(back) || back.wrote.Load() > 0 {
				t.Error("the output that was chosen gave way")
			}
		} else {
			there.Store(true)
			until(a, "it is not joined again", func() bool { return back.wrote.Load() > 3 })
			if !said(a, "the sound server is back") {
				t.Errorf("it says %q", lastSaid(a))
			}
		}
		a.stopAudio()
	}
}
