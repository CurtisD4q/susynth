// Command glicolexpand is what runs a Glicol set's JavaScript (between ##
// and #), as a file of the Glicol module: its expander.wasm. It is apart
// from the module's reader so that the JavaScript engine, which is most
// of its size, is loaded only for a set that has any.
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -trimpath -ldflags='-s -w' -o expander.wasm ./internal/glicoljs/glicolexpand
package main

import (
	"github.com/CurtisD4q/susynth/internal/glicoljs"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modguest"
)

// expander reads nothing: it only answers lang.Expander.
type expander struct{ lang.Expander }

func (expander) Describe() lang.Description { return lang.Description{Name: "glicol"} }
func (expander) Read(string) lang.Reading   { return lang.Reading{} }

func init() { modguest.Serve(expander{glicoljs.Expander}) }

func main() {}
