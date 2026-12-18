package plugin

// StandIn is the built-in synth that plays in place of a plug-in that will
// not load: a plain, playable sound for an instrument, nothing for an
// effect.
func StandIn(info Info) string {
	if info.Kind == Instrument {
		return "prophet"
	}
	return ""
}
