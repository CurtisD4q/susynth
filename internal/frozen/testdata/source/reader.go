//go:build !strange && wasip1

package main

import (
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/modguest"
)

func init() { modguest.Serve(language{rounds.New()}) }

func main() {}
