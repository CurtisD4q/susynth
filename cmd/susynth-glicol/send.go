package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/osc"
)

// oscArgs are the words of a command line as an OSC message's arguments:
// a whole number, another number, or the word itself.
func oscArgs(words []string) []any {
	out := make([]any, len(words))
	for i, w := range words {
		if n, err := strconv.ParseInt(w, 10, 32); err == nil {
			out[i] = int32(n)
		} else if f, err := strconv.ParseFloat(w, 32); err == nil {
			out[i] = float32(f)
		} else {
			out[i] = w
		}
	}
	return out
}

// sendOSC sends one OSC message to the susynth-glicol running on this
// computer, on the port its OSC in listens on: a script's way to its MIDI
// device and to the numbers in its code.
func sendOSC(args []string, port int) int {
	if len(args) >= 2 && args[0] == "-port" {
		p, err := strconv.Atoi(args[1])
		if err != nil || p < 1 || p > 65535 {
			fmt.Fprintln(os.Stderr, "susynth-glicol send: -port wants a port number")
			return 2
		}
		port, args = p, args[2:]
	}
	if len(args) == 0 || !strings.HasPrefix(args[0], "/") {
		fmt.Fprintln(os.Stderr, "usage: susynth-glicol send [-port N] /address [arguments]\n  susynth-glicol send /midi/note 64 100\n  susynth-glicol send /midi/fader 2 80\n  susynth-glicol send /glicol/amp 0.2\n  susynth-glicol send /chain/bass/gain 4\n  susynth-glicol send /song/bpm 122")
		return 2
	}
	conn, err := net.Dial("udp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol send:", err)
		return 1
	}
	defer conn.Close()
	if _, err := conn.Write(osc.Message(args[0], oscArgs(args[1:])...)); err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol send:", err)
		return 1
	}
	return 0
}
