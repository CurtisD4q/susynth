// Command tapsmod is the tests' language, taps, as a module's reader, with
// the abilities TapsShown has: what the tests of internal/modhost build
// and run.
package main

import (
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
	"github.com/CurtisD4q/susynth/kit/modguest"
)

func init() { modguest.Serve(langtest.TapsShown) }

func main() {}
