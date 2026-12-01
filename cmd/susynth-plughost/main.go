// Command susynth-plughost is the helper program susynth will run CLAP and
// VST3 plug-ins in, so a plug-in that crashes ends this program and not
// susynth, which starts it again and puts it back as it was.
//
// For now it loads nothing. It speaks the helper protocol of pmin-tools
// (package helper): it greets with its protocol and version, answers
// "ping" with "pong", and ends when its input closes. People do not run it
// themselves.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Protocol and Version are what this helper speaks; susynth checks them
// before sending anything.
const (
	Protocol = "susynth-plughost"
	Version  = 1
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-h" || os.Args[1] == "--help") {
		fmt.Println("susynth-plughost: the helper susynth runs plug-ins in. It is started by susynth; there is nothing to run by hand.")
		return
	}
	os.Exit(serve(os.Stdin, os.Stdout))
}

// serve answers lines from in on out until in closes.
func serve(in *os.File, out *os.File) int {
	w := bufio.NewWriter(out)
	fmt.Fprintf(w, "hello %s %d\n", Protocol, Version)
	w.Flush()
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
		w.Flush()
	}
	return 0
}
