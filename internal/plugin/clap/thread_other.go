//go:build !linux

package clap

// ThreadID is 0 here: threads cannot be told apart, so every thread is a
// plug-in's main and audio thread, and presets load between blocks.
func ThreadID() int64 { return 0 }
