// Command tapsmod is the tests' language, taps, as a module's reader: what
// the tests of internal/modhost build and run.
package main

import (
	"github.com/CurtisD4q/susynth/internal/lang/langtest"
	"github.com/CurtisD4q/susynth/internal/modguest"
)

func init() { modguest.Serve(langtest.Taps.Reader) }

func main() {}
