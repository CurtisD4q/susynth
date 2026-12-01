// Package plughost is what runs inside susynth-plughost, the helper program
// CLAP and VST3 plug-ins will run in, so a plug-in that crashes ends that
// program and not susynth.
//
// For now it loads nothing. It speaks the pmin-tools helper protocol: it
// greets with its protocol and version, answers "ping" with "pong", says
// "err" to anything else, and ends when its input closes.
package plughost

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/CurtisD4q/pmin-tools/helper"
)

// Protocol and Version are what the host speaks; susynth checks them
// before sending anything.
const (
	Protocol = "susynth-plughost"
	Version  = 1
)

// Serve answers lines from in on out until in closes.
func Serve(in io.Reader, out io.Writer) error {
	w := bufio.NewWriter(out)
	if err := helper.Hello(w, Protocol, Version); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		switch f[0] {
		case "":
		case "ping":
			fmt.Fprintln(w, "pong")
		default:
			fmt.Fprintf(w, "err\t%s\tnot known to this plug-in host\n", f[0])
		}
		if err := w.Flush(); err != nil {
			return err
		}
	}
	return sc.Err()
}
