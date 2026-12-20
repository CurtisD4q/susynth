package midi

// The MIDI device susynth-glicol has built in (the keyboard, pads and
// faders on screen) sends what a controller would: these are its numbers,
// so a line that binds one can say which pad or fader it is.
const (
	DevicePort    = "susynth-glicol" // the port its messages are said to come from
	DevicePads    = 8
	DeviceFaders  = 8
	DevicePadNote = 36 // pad 1's note; the pads are on the drum channel (10)
	DeviceFaderCC = 20 // fader 1's control; the faders are on DeviceChannel
	DeviceChannel = 1
)

// ControlName is what a control (cc) or note on channel ch (0: any) is
// called on the controller at port: "fader 3", "knob 1". "" when the
// controller, or that control of it, is not known (Controllers).
func ControlName(port string, cc bool, number, ch int) string {
	c, ok := ControllerOf(port)
	if !ok {
		return ""
	}
	return c.Named(cc, number, ch)
}

// Tag says where a control or note is, for a line that binds it: the
// control's name where it is known, and the controller ("fader 3, MIDI
// device"; "knob 1, Korg nanoKONTROL2"; the port's own name alone for a
// controller not known). "" for a port with no name.
func Tag(port string, cc bool, number, ch int) string {
	who := port
	if c, ok := ControllerOf(port); ok {
		who = c.Name
		if name := c.Named(cc, number, ch); name != "" {
			return name + ", " + who
		}
	}
	return who
}
