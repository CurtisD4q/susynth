package clap

import "sync/atomic"

// The OS threads plug-ins are told are their main and their audio thread
// (ThreadID's numbers; 0 is any thread).
var mainThread, audioThread atomic.Int64

// SetThreads says which threads are the plug-ins' main and audio threads
// from now on: one thread for both while the helper drives plug-ins from
// one, two while a preset loads on a thread of its own beside the sound.
// A plug-in that asks (clap.thread-check) is told the truth, and one that
// does its work differently on each, as CLAP plug-ins may, can.
func SetThreads(main, audio int64) {
	mainThread.Store(main)
	audioThread.Store(audio)
}

func is(t *atomic.Int64) uintptr {
	if want := t.Load(); want == 0 || want == ThreadID() {
		return 1
	}
	return 0
}
