package mint

import "github.com/CurtisD4q/min-kit/term"

// The screens' side of the terminal hooks (see hooks.go).
func init() {
	term.SetHooks(term.Hooks{
		Enter: func() {
			C = term.QuantizePalette(basePalette)
			syncPage() // before the terminal is taken over: it is asked as it is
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
