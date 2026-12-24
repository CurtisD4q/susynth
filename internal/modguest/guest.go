// Package modguest is what a language's reader is built with to be a
// module: its main package calls Serve with the reader, and, built for
// WebAssembly as a WASI reactor, exports what susynth calls
// (internal/modwire says what those are).
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm ./the/main/package
package modguest

import "github.com/CurtisD4q/susynth/internal/lang"

// served is the reader this module answers with.
var served lang.Reader

// Serve has this module answer as r. A main package calls it as it
// starts, from an init function: a reactor's main is never run.
func Serve(r lang.Reader) { served = r }

// Served is the reader Serve was given; nil: none yet.
func Served() lang.Reader { return served }
