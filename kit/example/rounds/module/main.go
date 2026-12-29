// Command module is the example language rounds as a module's reader:
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm github.com/CurtisD4q/susynth/kit/example/rounds/module
//
// The same file reads sets for the editor and plays them: susynth opens it
// once for each.
package main

import (
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/modguest"
)

// A reactor's main is never run: the language is served as the module
// starts.
func init() { modguest.Serve(rounds.New()) }

func main() {}
