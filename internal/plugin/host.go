package plugin

// Status is what the engine needs to know of a plug-in a set asks for.
type Status int

const (
	// Pending: loading, or being put back after a crash. Its notes are
	// skipped until it is ready.
	Pending Status = iota
	// Ready: it plays.
	Ready
	// Failed: it is not installed or would not load. Its notes go to the
	// stand-in synth (StandIn), so the set keeps playing.
	Failed
)

// Host is what the engine plays plug-ins through; the helper programs they
// run in are behind it (plughost.Session). Plug-ins are known by the name
// a set uses for them.
//
// For each block of sound the engine calls Note and Set for what lands in
// the block, each with its frame, then Tick once, then Out for each
// plug-in's sound. None of them may wait on a plug-in for long: one that
// is late is silent for that block.
type Host interface {
	// Want says a set uses the plug-in, and starts loading it if it is not
	// loaded. It is safe to call often.
	Want(name string)
	// Preset has the plug-in load a preset file, now or once it is ready.
	Preset(name, path string)
	Status(name string) Status
	// Note starts (on) or ends a note at frame at of the next Tick.
	Note(name string, on bool, key int, velocity float64, at int)
	// Set changes a parameter, by its name, at frame at of the next Tick.
	Set(name, param string, value float64, at int)
	// Quiet ends every note that is held (Stop).
	Quiet()
	// Tick makes frames of sound from every ready plug-in.
	Tick(frames int)
	// Out is the plug-in's sound from the last Tick, interleaved stereo,
	// or nil when it made none. It is only good until the next Tick.
	Out(name string) []float32
}

// Bender is a Host whose plug-ins can bend a note that sounds.
type Bender interface {
	// Bend has the note key be so many semitones off its pitch, from frame
	// at of the next Tick.
	Bend(name string, key int, semitones float64, at int)
}

// FXHost is a Host that also runs effect plug-ins: sound goes in and comes
// out changed, a block at a time.
type FXHost interface {
	// WantFX asks for a plug-in by name as an effect. Like Want, it does
	// not wait.
	WantFX(name string)
	// Process puts a block of interleaved stereo through the effect, in
	// place. It reports false, with buf untouched, when the effect is not
	// ready or did not answer in time: the sound then goes by unchanged.
	// key, when not nil, is a sidechain: sound the effect listens to (a
	// compressor ducking to a kick) if it has an input for one.
	Process(name string, buf, key []float32) bool
	// Latency is how many frames late the effect's sound comes out.
	Latency(name string) int
}

// ParamKey is how a parameter's name is matched: letters and digits only,
// in lower case, so "Filter Cutoff", "filter_cutoff" and "FilterCutoff"
// are one.
func ParamKey(name string) string {
	b := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'A' && c <= 'Z':
			b = append(b, c+32)
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b = append(b, c)
		}
	}
	return string(b)
}
