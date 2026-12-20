package midi

import "strconv"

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

// ControlName is what a control (cc) or note is called on the controller
// at port: "fader 3", "pad 1". "" when the controller's layout is not
// known, as for every controller but the built-in device today.
func ControlName(port string, cc bool, number int) string {
	if port != DevicePort {
		return ""
	}
	switch {
	case cc && number >= DeviceFaderCC && number < DeviceFaderCC+DeviceFaders:
		return "fader " + strconv.Itoa(number-DeviceFaderCC+1)
	case !cc && number >= DevicePadNote && number < DevicePadNote+DevicePads:
		return "pad " + strconv.Itoa(number-DevicePadNote+1)
	}
	return ""
}

// Tag says where a control or note is, for a line that binds it: the
// control's name where the layout is known, and the controller ("fader 3,
// MIDI device"; "Launchkey Mini" alone for a controller whose layout is
// not known). "" for a port with no name.
func Tag(port string, cc bool, number int) string {
	who := port
	if port == DevicePort {
		who = "MIDI device"
	}
	if name := ControlName(port, cc, number); name != "" {
		return name + ", " + who
	}
	return who
}
