// Command susynth-sonicpi-plughost is the helper program susynth-sonicpi will run CLAP and
// VST3 plug-ins in, so a plug-in that crashes ends this program and not
// susynth-sonicpi, which starts it again and puts it back as it was. susynth-sonicpi
// starts it; people do not run it themselves. See internal/plughost.
package main

import (
	"fmt"
	"os"

	"github.com/susynth/susynth-sonicpi/internal/plughost"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-h" || os.Args[1] == "--help") {
		fmt.Println("susynth-sonicpi-plughost: the helper susynth-sonicpi runs plug-ins in. It is started by susynth-sonicpi; there is nothing to run by hand.")
		return
	}
	out, err := plughost.OwnStdout() // before any plug-in can print to it
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi-plughost:", err)
		os.Exit(1)
	}
	if err := plughost.Serve(os.Stdin, out); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-sonicpi-plughost:", err)
		os.Exit(1)
	}
}
