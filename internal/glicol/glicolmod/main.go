// Command glicolmod is Glicol's reader as a module: the reader.wasm of the
// Glicol module, which reads a set as the Glicol that is built in does.
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -trimpath -ldflags='-s -w' -o reader.wasm ./internal/glicol/glicolmod
package main

import (
	"github.com/susynth/susynth/internal/glicol"
	"github.com/susynth/susynth/internal/modguest"
)

func init() { modguest.Serve(glicol.Lang) }

func main() {}
