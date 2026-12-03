package mint

import "github.com/CurtisD4q/pmin-kit/term"

// The screens' side of the terminal hooks (see hooks.go).
func init() {
	term.SetHooks(term.Hooks{
		Enter: func() {
			C = term.QuantizePalette(basePalette)
			if paletteWarn != "" {
				ToastWarn(paletteWarn)
				paletteWarn = ""
			}
		},
		Idle: func() {
			recoveryTick()
			taskTick()
		},
		Focus: func(focused bool) {
			if !focused {
				forgetPointer()
			}
		},
		PointerMove:    movePointer,
		PointerPress:   pressPointer,
		PointerRelease: releasePointer,
	})
}
